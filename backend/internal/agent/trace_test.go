package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ecommerce-cs-agent/backend/internal/store"
)

// errClient 是总会失败的 LLMClient，用于验证错误路径留痕。
type errClient struct{ err error }

func (c errClient) Chat(context.Context, []Message, []Tool) (Stream, error) {
	return nil, c.err
}

// errRecvStream 在第一次 Recv 时即返回错误，模拟流式输出中途断开。
type errRecvStream struct{ err error }

func (s errRecvStream) Recv() (Chunk, error) { return Chunk{}, s.err }
func (s errRecvStream) Close() error         { return nil }

// errRecvClient 建立流后立刻让 Recv 失败。
type errRecvClient struct{ err error }

func (c errRecvClient) Chat(context.Context, []Message, []Tool) (Stream, error) {
	return errRecvStream{err: c.err}, nil
}

func TestPromptFingerprintStableAndSensitive(t *testing.T) {
	base := promptFingerprint(systemPromptTemplate, toolDefinitions())
	if len(base) != 16 {
		t.Fatalf("expected 16 hex chars, got %q", base)
	}
	if again := promptFingerprint(systemPromptTemplate, toolDefinitions()); again != base {
		t.Fatalf("fingerprint unstable: %s != %s", base, again)
	}

	// 工具描述变更 → 指纹变化。
	renamed := toolDefinitions()
	renamed[0].Description += "（已变更）"
	if got := promptFingerprint(systemPromptTemplate, renamed); got == base {
		t.Fatal("expected fingerprint to change when tool description changes")
	}

	// 工具参数 schema 变更 → 指纹变化。
	reparameterized := toolDefinitions()
	reparameterized[2].Parameters = json.RawMessage(`{"type":"object"}`)
	if got := promptFingerprint(systemPromptTemplate, reparameterized); got == base {
		t.Fatal("expected fingerprint to change when tool parameters change")
	}

	// 工具顺序/数量变更 → 指纹变化。
	truncated := toolDefinitions()[:len(toolDefinitions())-1]
	if got := promptFingerprint(systemPromptTemplate, truncated); got == base {
		t.Fatal("expected fingerprint to change when tool set changes")
	}

	// 模板变更 → 指纹变化。
	if got := promptFingerprint(systemPromptTemplate+"\n", toolDefinitions()); got == base {
		t.Fatal("expected fingerprint to change when template changes")
	}
}

func TestHandleWritesTracePerTurn(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	ctx := context.Background()

	handle(t, svc, convID, "我要退款 ORD-1001")
	handle(t, svc, convID, "不想要")

	traces, err := st.ListTracesByConversation(ctx, convID)
	if err != nil {
		t.Fatalf("list traces: %v", err)
	}
	if len(traces) != 2 {
		t.Fatalf("expected 1 trace per turn (2 turns), got %d", len(traces))
	}

	msgs, err := st.ListMessages(ctx, convID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	customerIDs := map[int64]bool{}
	agentIDs := map[int64]bool{}
	for _, m := range msgs {
		if m.Role == store.RoleCustomer {
			customerIDs[m.ID] = true
		} else if m.Role == store.RoleAgent {
			agentIDs[m.ID] = true
		}
	}

	for _, tr := range traces {
		if tr.Model != "mock" {
			t.Fatalf("expected mock model, got %q", tr.Model)
		}
		if len(tr.PromptFingerprint) != 16 {
			t.Fatalf("expected fingerprint recorded, got %q", tr.PromptFingerprint)
		}
		if tr.Error != "" {
			t.Fatalf("expected no error on success path, got %q", tr.Error)
		}
		if tr.DurationMS < 0 {
			t.Fatalf("expected duration >= 0, got %d", tr.DurationMS)
		}
		if !customerIDs[tr.CustomerMessageID] {
			t.Fatalf("trace customer_message_id %d is not a customer message", tr.CustomerMessageID)
		}
		if !tr.ReplyMessageID.Valid || !agentIDs[tr.ReplyMessageID.Int64] {
			t.Fatalf("trace reply_message_id %+v is not an agent message", tr.ReplyMessageID)
		}
	}

	// 同一模板跨轮/跨订单，指纹稳定。
	if traces[0].PromptFingerprint != traces[1].PromptFingerprint {
		t.Fatalf("fingerprint should be stable across turns: %s vs %s",
			traces[0].PromptFingerprint, traces[1].PromptFingerprint)
	}

	steps, err := st.ListTraceSteps(ctx, traces[1].ID)
	if err != nil {
		t.Fatalf("list trace steps: %v", err)
	}
	if len(steps) == 0 {
		t.Fatal("expected tool steps for the refund turn")
	}
	var sawRefund bool
	for i, step := range steps {
		if step.StepNo != i+1 {
			t.Fatalf("expected sequential step_no, got %d at index %d", step.StepNo, i)
		}
		if step.ToolName == "" || step.ToolResult == "" {
			t.Fatalf("step %d missing tool name/result: %+v", i, step)
		}
		if step.DurationMS < 0 {
			t.Fatalf("step %d has negative duration", i)
		}
		if step.ToolName == "create_refund" {
			sawRefund = true
			if !strings.Contains(step.ToolArgs, "ORD-1001") {
				t.Fatalf("expected refund args to reference ORD-1001, got %q", step.ToolArgs)
			}
			if !strings.Contains(step.ToolResult, "pending_approval") {
				t.Fatalf("expected refund result to record status, got %q", step.ToolResult)
			}
		}
	}
	if !sawRefund {
		t.Fatalf("expected a create_refund step, got %+v", steps)
	}
}

func TestHandleWritesTraceOnLLMError(t *testing.T) {
	svc, st, convID := newAgentFixtureWithClient(t, errClient{err: errors.New("llm boom")})
	ctx := context.Background()

	if _, err := svc.Handle(ctx, convID, "我的订单到哪了", nil); err == nil {
		t.Fatal("expected LLM error to be returned")
	}

	traces, err := st.ListTracesByConversation(ctx, convID)
	if err != nil {
		t.Fatalf("list traces: %v", err)
	}
	if len(traces) != 1 {
		t.Fatalf("expected 1 trace on error path, got %d", len(traces))
	}
	if !strings.Contains(traces[0].Error, "llm boom") {
		t.Fatalf("expected trace error to record failure, got %q", traces[0].Error)
	}
	if traces[0].DurationMS < 0 {
		t.Fatalf("expected duration >= 0, got %d", traces[0].DurationMS)
	}
	if traces[0].ReplyMessageID.Valid {
		t.Fatalf("expected no reply message on failure, got %+v", traces[0].ReplyMessageID)
	}
	if traces[0].Model != "" {
		t.Fatalf("expected empty model for unknown client, got %q", traces[0].Model)
	}
}

func TestHandleWritesTraceOnEmitError(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	ctx := context.Background()

	_, err := svc.Handle(ctx, convID, "我的订单 ORD-1001 到哪了", func(string) error {
		return errors.New("client disconnected")
	})
	if err == nil {
		t.Fatal("expected emit error")
	}

	traces, err := st.ListTracesByConversation(ctx, convID)
	if err != nil || len(traces) != 1 {
		t.Fatalf("expected 1 trace, got %+v err=%v", traces, err)
	}
	if !strings.Contains(traces[0].Error, "client disconnected") {
		t.Fatalf("expected trace error to record disconnect, got %q", traces[0].Error)
	}
	if !traces[0].ReplyMessageID.Valid {
		t.Fatal("expected partial reply to be recorded as reply_message_id")
	}
}

func TestHandleWritesTraceOnStreamError(t *testing.T) {
	svc, st, convID := newAgentFixtureWithClient(t, errRecvClient{err: errors.New("stream broken")})
	ctx := context.Background()

	if _, err := svc.Handle(ctx, convID, "我的订单到哪了", nil); err == nil {
		t.Fatal("expected stream error to be returned")
	}

	traces, err := st.ListTracesByConversation(ctx, convID)
	if err != nil || len(traces) != 1 {
		t.Fatalf("expected 1 trace on stream error, got %+v err=%v", traces, err)
	}
	if !strings.Contains(traces[0].Error, "stream broken") {
		t.Fatalf("expected trace error to record stream failure, got %q", traces[0].Error)
	}
	if traces[0].ReplyMessageID.Valid {
		t.Fatalf("expected no reply message when stream fails before content, got %+v", traces[0].ReplyMessageID)
	}
}

func TestTraceFlushIsBestEffort(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	trace := newTraceRecorder(convID, 1, svc.tools, "mock")
	trace.addStep("query_order", `{"order_no":"ORD-1001"}`, `{}`, 0)

	// 关闭数据库模拟留痕写库失败：flush 只告警、不 panic、不向调用方传播错误。
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	trace.flush(st, store.Message{}, errors.New("boom"))
}

func TestPersistPartialReturnsMessage(t *testing.T) {
	svc, _, convID := newAgentFixture(t)

	msg, err := svc.persistPartial(convID, "部分回复")
	if err != nil {
		t.Fatalf("persist partial: %v", err)
	}
	if msg.ID == 0 || msg.Role != store.RoleAgent || msg.Content != "部分回复" {
		t.Fatalf("unexpected persisted message: %+v", msg)
	}

	empty, err := svc.persistPartial(convID, "")
	if err != nil {
		t.Fatalf("persist empty partial: %v", err)
	}
	if empty.ID != 0 {
		t.Fatalf("expected empty text not to persist, got %+v", empty)
	}
}
