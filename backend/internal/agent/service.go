package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"ecommerce-cs-agent/backend/internal/store"
)

var (
	// ErrEmptyMessage 表示顾客消息为空。
	ErrEmptyMessage = errors.New("agent: empty message")
	// ErrNoReply 表示模型在步数上限内没有产出任何文本。
	ErrNoReply = errors.New("agent: no reply produced")
)

// Service 编排一次对话：持久化消息、调用 LLM、执行工具并流式输出。
type Service struct {
	repo     *store.Store
	client   LLMClient
	tools    []Tool
	exec     map[string]toolFunc
	maxSteps int
}

// NewService 创建 Agent 服务。
func NewService(repo *store.Store, client LLMClient) *Service {
	return &Service{
		repo:     repo,
		client:   client,
		tools:    toolDefinitions(),
		exec:     newToolset(repo),
		maxSteps: 5,
	}
}

// Handle 处理一条顾客消息，通过 emit 逐片输出回复，返回完整回复文本。
// 顾客消息与 Agent 回复均会持久化到会话，每轮处理另落一条结构化留痕（best-effort）。
func (s *Service) Handle(ctx context.Context, conversationID int64, userText string, emit func(string) error) (replyText string, retErr error) {
	if strings.TrimSpace(userText) == "" {
		return "", ErrEmptyMessage
	}
	conv, err := s.repo.GetConversation(ctx, conversationID)
	if err != nil {
		return "", err
	}
	customerMessage, err := s.repo.AddMessage(ctx, conversationID, store.RoleCustomer, userText)
	if err != nil {
		return "", err
	}
	history, err := s.repo.ListMessages(ctx, conversationID)
	if err != nil {
		return "", err
	}
	// 聚焦订单守卫用全量历史：资金安全不能依赖被窗口截断的文本。
	customerMessages := customerTexts(history)

	target, err := s.repo.GetConversationTarget(ctx, conversationID)
	if err != nil {
		return "", err
	}
	if target, err = applyPendingTarget(ctx, s.repo, conversationID, userText, target); err != nil {
		return "", err
	}

	// 留痕覆盖本轮所有后续早退路径（LLM 失败、流中断、emit 断开、落库失败）。
	trace := newTraceRecorder(conversationID, customerMessage.ID, s.tools, clientModel(s.client))
	var replyMessage store.Message
	defer func() { trace.flush(s.repo, replyMessage, retErr) }()

	window, truncated := buildContext(history, target)
	var facts *contextFacts
	if truncated > 0 {
		extracted := extractFacts(history, truncated)
		facts = &extracted
	}
	messages := make([]Message, 0, len(window)+1)
	messages = append(messages, Message{Role: RoleSystem, Content: systemPrompt(conv, target.OrderNo, facts)})
	for _, m := range window {
		messages = append(messages, Message{Role: chatRole(m.Role), Content: m.Content})
	}

	var reply strings.Builder
	executedTools := false
	lastToolResult := ""
	for step := 0; step < s.maxSteps; step++ {
		stream, err := s.client.Chat(ctx, messages, s.tools)
		if err != nil {
			replyMessage, _ = s.persistPartial(conversationID, reply.String())
			return reply.String(), err
		}

		var content strings.Builder
		var calls []ToolCall
		for {
			chunk, recvErr := stream.Recv()
			if errors.Is(recvErr, io.EOF) {
				break
			}
			if recvErr != nil {
				_ = stream.Close()
				replyMessage, _ = s.persistPartial(conversationID, reply.String())
				return reply.String(), recvErr
			}
			if chunk.Content != "" {
				content.WriteString(chunk.Content)
				reply.WriteString(chunk.Content)
				if emit != nil {
					if err := emit(chunk.Content); err != nil {
						_ = stream.Close()
						replyMessage, _ = s.persistPartial(conversationID, reply.String())
						return reply.String(), err
					}
				}
			}
			calls = append(calls, chunk.ToolCalls...)
		}
		_ = stream.Close()

		if len(calls) == 0 {
			break
		}
		executedTools = true
		messages = append(messages, Message{Role: RoleAssistant, Content: content.String(), ToolCalls: calls})
		for _, call := range calls {
			started := time.Now()
			result := s.runTool(ctx, conv, customerMessages, call)
			trace.addStep(call.Name, toolArgs(call.Arguments), result, time.Since(started))
			lastToolResult = result
			messages = append(messages, Message{
				Role:       RoleTool,
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    result,
			})
		}
	}

	if reply.Len() == 0 {
		// 工具可能已执行（例如退款单已创建）；不能对顾客谎报失败。
		if !executedTools {
			return "", ErrNoReply
		}
		fallback := "已为您处理，请稍候查看结果。"
		if toolResultFailed(lastToolResult) {
			fallback = "抱歉，暂时无法完成您的请求，请稍后再试。"
		}
		reply.WriteString(fallback)
		if emit != nil {
			if err := emit(fallback); err != nil {
				return reply.String(), err
			}
		}
	}
	replyMessage, err = s.repo.AddMessage(ctx, conversationID, store.RoleAgent, reply.String())
	if err != nil {
		return reply.String(), err
	}
	return reply.String(), nil
}

// toolResultFailed 判断工具输出是否表示失败（工具统一用 {"error": "..."} 表示错误）。
func toolResultFailed(result string) bool {
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		return true
	}
	return payload.Error != ""
}

// persistPartial 在流式输出中断（客户端断开/超时）时落库已生成的部分回复，
// 避免会话里只有顾客消息而没有回答。空文本不落库，返回零值消息。
func (s *Service) persistPartial(conversationID int64, text string) (store.Message, error) {
	if text == "" {
		return store.Message{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.repo.AddMessage(ctx, conversationID, store.RoleAgent, text)
}

func (s *Service) runTool(ctx context.Context, conv store.Conversation, customerMessages []string, call ToolCall) string {
	fn, ok := s.exec[call.Name]
	if !ok {
		return errorJSON("未知工具：" + call.Name)
	}
	return fn(ctx, toolContext{
		CustomerID:       conv.CustomerID,
		ConversationID:   conv.ID,
		CustomerMessages: customerMessages,
	}, json.RawMessage(toolArgs(call.Arguments)))
}

// toolArgs 返回传给工具的参数串：空参数统一为 "{}"，使留痕与实际执行入参一致。
func toolArgs(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	return raw
}

func chatRole(role store.MessageRole) string {
	switch role {
	case store.RoleCustomer:
		return RoleUser
	case store.RoleAgent:
		return RoleAssistant
	default:
		return RoleSystem
	}
}

// systemPromptTemplate 是静态 system prompt 模板；prompt 指纹对它求值，
// 因此这里只允许放模板文本，动态值一律通过 systemPrompt 渲染，不得内联。
const systemPromptTemplate = `你是电商店铺的客服 Agent，只处理询单与仅退款：
- 询单：订单状态与明细、商品价格/库存/规格、退款政策。
- 退款：仅「已支付且未发货」订单可全额退款；不支持部分退款与退货退款。
- 退款必须经人工审批，不得承诺即时到账。
- 不索取或输出支付凭证、银行卡等敏感信息。
- 用简洁、友好的中文回答。
当前顾客：%s（ID %d）。
当前聚焦订单：%s。
- 退款只能针对当前聚焦订单。顾客点名订单号时，可直接通过 set_refund_target 设定聚焦订单；顾客只说「最贵的/那个」时，通过 set_refund_target 提出候选聚焦订单（顾客确认后才生效），并在回复中写出订单号、金额与状态。
- 聚焦订单变更：若当前聚焦订单不可退、需要改退其它订单，必须先调用 set_refund_target 发起切换，并等待顾客明确确认；不得在同一轮直接退其它订单，也不得替顾客假设确认。
- 如果你在回复中建议顾客改退另一笔订单，必须先在本轮调用 set_refund_target 登记该订单；回复中请顾客确认的订单，必须与登记的候选订单一致。
- 退款提交前，回复中必须明确写出当前聚焦订单号与金额。`

// systemPrompt 渲染本轮 system prompt（模板 + 顾客与聚焦订单等动态值）。
// facts 仅在历史被截断时注入，且不进模板常量，因此不影响 prompt 指纹。
func systemPrompt(conv store.Conversation, targetOrderNo string, facts *contextFacts) string {
	target := "未设定"
	if targetOrderNo != "" {
		target = targetOrderNo
	}
	prompt := fmt.Sprintf(systemPromptTemplate, conv.CustomerName, conv.CustomerID, target)
	if facts != nil {
		prompt += "\n" + facts.promptBlock()
	}
	return prompt
}

// promptBlock 渲染事实块与缺口声明，由 systemPrompt 追加到模板之后。
func (f contextFacts) promptBlock() string {
	var b strings.Builder
	fmt.Fprintf(&b, "更早历史已截断 %d 条，需要信息时请引导顾客重申。", f.Truncated)
	if len(f.Orders) > 0 {
		fmt.Fprintf(&b, "\n历史出现过的订单号：%s。", strings.Join(f.Orders, "、"))
	}
	fmt.Fprintf(&b, "\n顾客最近意图：%s。", f.LastIntent)
	return b.String()
}
