package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"log"
	"time"

	"ecommerce-cs-agent/backend/internal/store"
)

// traceFlushTimeout 是留痕落库的超时；留痕是旁路，不能拖住已结束的对话轮次。
const traceFlushTimeout = 3 * time.Second

// newTraceID 生成 32 位十六进制留痕 ID。
func newTraceID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand 失败极罕见：退回纳秒时间戳，保证同一进程内不重号。
		return fmt.Sprintf("%016x%016x", time.Now().UnixNano(), time.Now().Unix())
	}
	return hex.EncodeToString(buf[:])
}

// promptFingerprint 对静态 system prompt 模板与工具定义求 FNV-1a 64 指纹（16 位 hex）。
// 只覆盖模板与工具定义，不含每轮动态值（顾客名、聚焦订单），因此同一模板跨轮稳定；
// 模板或任一工具的 名称/描述/参数 schema 变更都会改变指纹。
func promptFingerprint(template string, tools []Tool) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(template))
	for _, tool := range tools {
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(tool.Name))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(tool.Description))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(tool.Parameters)
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

// clientModel 返回客户端对应的模型标识，用于留痕；未知实现返回空串。
func clientModel(client LLMClient) string {
	switch c := client.(type) {
	case *DeepSeekClient:
		return c.model
	case *MockClient:
		return "mock"
	default:
		return ""
	}
}

// traceRecorder 在内存中缓存一轮处理的过程数据，轮末一次性落库。
type traceRecorder struct {
	traceID           string
	conversationID    int64
	customerMessageID int64
	fingerprint       string
	model             string
	startedAt         time.Time
	steps             []store.AgentTraceStep
}

// newTraceRecorder 开启一轮留痕；tools/model 显式传入，记录器不依赖整个 Service。
func newTraceRecorder(conversationID, customerMessageID int64, tools []Tool, model string) *traceRecorder {
	return &traceRecorder{
		traceID:           newTraceID(),
		conversationID:    conversationID,
		customerMessageID: customerMessageID,
		fingerprint:       promptFingerprint(systemPromptTemplate, tools),
		model:             model,
		startedAt:         time.Now().UTC(),
	}
}

// addStep 记录一次工具调用；step_no 按执行顺序自增。
func (tr *traceRecorder) addStep(toolName, args, toolResult string, elapsed time.Duration) {
	if tr == nil {
		return
	}
	tr.steps = append(tr.steps, store.AgentTraceStep{
		StepNo:     len(tr.steps) + 1,
		ToolName:   toolName,
		ToolArgs:   args,
		ToolResult: toolResult,
		DurationMS: elapsed.Milliseconds(),
	})
}

// flush 把本轮留痕写入 SQLite。best-effort：写失败只告警，不改变 Handle 的返回值。
// 同步写入：本地 SQLite 端口微秒级，且保证 Handle 返回后留痕立即可查（评估/测试依赖）。
func (tr *traceRecorder) flush(repo *store.Store, replyMessage store.Message, handleErr error) {
	if tr == nil {
		return
	}
	// Handle 的 ctx 可能已被取消（客户端断开），留痕必须用独立超时上下文。
	ctx, cancel := context.WithTimeout(context.Background(), traceFlushTimeout)
	defer cancel()

	endedAt := time.Now().UTC()
	trace := store.AgentTrace{
		TraceID:           tr.traceID,
		ConversationID:    tr.conversationID,
		CustomerMessageID: tr.customerMessageID,
		PromptFingerprint: tr.fingerprint,
		Model:             tr.model,
		StartedAt:         tr.startedAt,
		EndedAt:           endedAt,
		DurationMS:        endedAt.Sub(tr.startedAt).Milliseconds(),
	}
	if replyMessage.ID != 0 {
		trace.ReplyMessageID.Valid = true
		trace.ReplyMessageID.Int64 = replyMessage.ID
	}
	if handleErr != nil {
		trace.Error = handleErr.Error()
	}

	id, err := repo.CreateTrace(ctx, trace)
	if err != nil {
		log.Printf("agent trace: create trace %s (conversation %d): %v", tr.traceID, tr.conversationID, err)
		return
	}
	for _, step := range tr.steps {
		step.TraceID = id
		if err := repo.AddTraceStep(ctx, step); err != nil {
			log.Printf("agent trace: add step %d of trace %s: %v", step.StepNo, tr.traceID, err)
			return
		}
	}
}
