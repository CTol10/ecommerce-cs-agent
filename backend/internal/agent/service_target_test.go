package agent

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"ecommerce-cs-agent/backend/internal/store"
)

// scriptedClient 按预置顺序返回分片，用于模拟真实 LLM 的工具调用序列。
type scriptedClient struct {
	steps     [][]Chunk
	calls     int
	snapshots [][]Message
}

func newScriptedClient(steps ...[]Chunk) *scriptedClient {
	return &scriptedClient{steps: steps}
}

func (c *scriptedClient) Chat(_ context.Context, messages []Message, _ []Tool) (Stream, error) {
	c.snapshots = append(c.snapshots, append([]Message(nil), messages...))
	if c.calls >= len(c.steps) {
		return newSliceStream(nil), nil
	}
	chunks := c.steps[c.calls]
	c.calls++
	return newSliceStream(chunks), nil
}

func (c *scriptedClient) hasToolResult(substr string) bool {
	for _, messages := range c.snapshots {
		for _, m := range messages {
			if m.Role == RoleTool && strings.Contains(m.Content, substr) {
				return true
			}
		}
	}
	return false
}

func toolCallChunk(id, name, args string) []Chunk {
	return []Chunk{{ToolCalls: []ToolCall{{ID: id, Name: name, Arguments: args}}}}
}

func textChunk(text string) []Chunk {
	return []Chunk{{Content: text}}
}

func mustTarget(t *testing.T, st *store.Store, convID int64) store.ConversationTarget {
	t.Helper()
	target, err := st.GetConversationTarget(context.Background(), convID)
	if err != nil {
		t.Fatalf("get conversation target: %v", err)
	}
	return target
}

func mustRefunds(t *testing.T, st *store.Store) []store.RefundView {
	t.Helper()
	refunds, err := st.ListRefunds(context.Background())
	if err != nil {
		t.Fatalf("list refunds: %v", err)
	}
	return refunds
}

func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	fn()
	log.SetOutput(prev)
	return buf.String()
}

// TestRefundTargetBlocksImplicitSwitch 复现事故：顾客只说「退最贵的」，模型引导到
// 另一笔订单，顾客泛化地回「那你帮我进行退款申请吧」——不得切换、不得建单。
func TestRefundTargetBlocksImplicitSwitch(t *testing.T) {
	client := newScriptedClient(
		toolCallChunk("c1", "set_refund_target", `{"order_no":"ORD-1002"}`),
		toolCallChunk("c2", "create_refund", `{"order_no":"ORD-1002","reason":"不想要"}`),
		textChunk("当前聚焦 ORD-1002 已发货，不能仅退款。是否改退 ORD-1001？"),
		toolCallChunk("c3", "set_refund_target", `{"order_no":"ORD-1001"}`),
		toolCallChunk("c4", "create_refund", `{"order_no":"ORD-1001","reason":"不想要"}`),
		textChunk("请回复「可以」确认切换聚焦订单。"),
		toolCallChunk("c5", "create_refund", `{"order_no":"ORD-1001","reason":"不想要"}`),
		textChunk("已提交退款申请，待审批。"),
	)
	svc, st, convID := newAgentFixtureWithClient(t, client)

	reply, _ := handle(t, svc, convID, "帮我查下订单，把最贵的那个退了")
	if !strings.Contains(reply, "ORD-1002") {
		t.Fatalf("expected reply to mention ORD-1002, got %q", reply)
	}
	if refunds := mustRefunds(t, st); len(refunds) != 0 {
		t.Fatalf("non-refundable order must not create refund, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "" || target.PendingOrderNo != "ORD-1002" {
		t.Fatalf("unexpected target after turn 1: %+v", target)
	}

	var logs string
	logs = captureLog(t, func() {
		handle(t, svc, convID, "那你帮我进行退款申请吧")
	})
	if refunds := mustRefunds(t, st); len(refunds) != 0 {
		t.Fatalf("generic go-ahead must not create refund, got %+v", refunds)
	}
	target := mustTarget(t, st, convID)
	if target.OrderNo != "" {
		t.Fatalf("implicit switch must not set target, got %+v", target)
	}
	if target.PendingOrderNo != "ORD-1001" {
		t.Fatalf("expected pending ORD-1001, got %+v", target)
	}
	if !client.hasToolResult("尚未确定聚焦订单") {
		t.Fatalf("expected create_refund to be rejected by target guard")
	}
	if !strings.Contains(logs, "allowed=false") || !strings.Contains(logs, "target pending") {
		t.Fatalf("expected audit logs for rejected attempt, got %q", logs)
	}

	// 顾客明确肯定后才允许切换并建单。
	handle(t, svc, convID, "可以")
	refunds := mustRefunds(t, st)
	if len(refunds) != 1 || refunds[0].OrderNo != "ORD-1001" {
		t.Fatalf("expected one ORD-1001 refund after confirmation, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "ORD-1001" || target.PendingOrderNo != "" {
		t.Fatalf("expected target ORD-1001 after confirmation, got %+v", target)
	}
}

// TestRefundTargetCustomerDirectedSwitch：顾客直接点名另一订单时无需二次确认。
func TestRefundTargetCustomerDirectedSwitch(t *testing.T) {
	client := newScriptedClient(
		toolCallChunk("c1", "set_refund_target", `{"order_no":"ORD-1002"}`),
		textChunk("已聚焦 ORD-1002。"),
		toolCallChunk("c2", "set_refund_target", `{"order_no":"ORD-1001"}`),
		toolCallChunk("c3", "create_refund", `{"order_no":"ORD-1001","reason":"不想要"}`),
		textChunk("已提交退款申请，待审批。"),
	)
	svc, st, convID := newAgentFixtureWithClient(t, client)

	handle(t, svc, convID, "把最贵的退了")
	if target := mustTarget(t, st, convID); target.OrderNo != "" || target.PendingOrderNo != "ORD-1002" {
		t.Fatalf("expected pending ORD-1002, got %+v", target)
	}

	handle(t, svc, convID, "那退 ORD-1001 吧")
	refunds := mustRefunds(t, st)
	if len(refunds) != 1 || refunds[0].OrderNo != "ORD-1001" {
		t.Fatalf("customer-directed switch should create refund, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "ORD-1001" || target.PendingOrderNo != "" {
		t.Fatalf("expected target ORD-1001, got %+v", target)
	}
}

// TestRefundTargetInitialImplicitRequiresConfirmation：顾客未点名订单号时，
// 初始聚焦订单也只是候选，必须经顾客确认后才能建单。
func TestRefundTargetInitialImplicitRequiresConfirmation(t *testing.T) {
	client := newScriptedClient(
		toolCallChunk("c1", "set_refund_target", `{"order_no":"ORD-1001"}`),
		toolCallChunk("c2", "create_refund", `{"order_no":"ORD-1001","reason":"不想要"}`),
		textChunk("是否确认退 ORD-1001（¥99.00）？"),
		toolCallChunk("c3", "create_refund", `{"order_no":"ORD-1001","reason":"不想要"}`),
		textChunk("已提交退款申请，待审批。"),
	)
	svc, st, convID := newAgentFixtureWithClient(t, client)

	handle(t, svc, convID, "把那个 T 恤退了")
	if refunds := mustRefunds(t, st); len(refunds) != 0 {
		t.Fatalf("implicit target must not create refund before confirmation, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "" || target.PendingOrderNo != "ORD-1001" {
		t.Fatalf("expected pending ORD-1001, got %+v", target)
	}

	handle(t, svc, convID, "可以")
	refunds := mustRefunds(t, st)
	if len(refunds) != 1 || refunds[0].OrderNo != "ORD-1001" {
		t.Fatalf("expected refund after confirmation, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "ORD-1001" || target.PendingOrderNo != "" {
		t.Fatalf("expected confirmed target ORD-1001, got %+v", target)
	}
}

// TestRefundTargetOnlyUsesCurrentTurnMention：历史询单中出现过的订单号不能作为退款授权。
func TestRefundTargetOnlyUsesCurrentTurnMention(t *testing.T) {
	_, st, convID := newAgentFixtureWithClient(t, NewMockClient())
	ctx := context.Background()
	tc := toolContext{
		CustomerID:       1,
		ConversationID:   convID,
		CustomerMessages: []string{"我的订单 ORD-1001 到哪了", "把最贵的退了"},
	}
	if err := checkRefundTarget(ctx, st, tc, "ORD-1001"); err == nil {
		t.Fatal("historical mention must not authorize a refund")
	}

	tc.CustomerMessages = []string{"我要退 ORD-1001"}
	if err := checkRefundTarget(ctx, st, tc, "ORD-1001"); err != nil {
		t.Fatalf("current-turn mention should authorize: %v", err)
	}
}

// TestSetRefundTargetIgnoresQuestions：顾客只是询问订单时，不能立即切换聚焦订单。
func TestSetRefundTargetIgnoresQuestions(t *testing.T) {
	svc, st, convID := newAgentFixtureWithClient(t, NewMockClient())
	ctx := context.Background()
	conv, err := st.GetConversation(ctx, convID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	call := ToolCall{Name: "set_refund_target", Arguments: `{"order_no":"ORD-1001"}`}

	result := svc.runTool(ctx, conv, []string{"ORD-1001 是什么状态"}, call)
	if !strings.Contains(result, `"pending":"ORD-1001"`) {
		t.Fatalf("question should register a pending target, got %s", result)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "" || target.PendingOrderNo != "ORD-1001" {
		t.Fatalf("question must not switch target, got %+v", target)
	}

	svc.runTool(ctx, conv, []string{"那退 ORD-1001 吧"}, call)
	if target := mustTarget(t, st, convID); target.OrderNo != "ORD-1001" || target.PendingOrderNo != "" {
		t.Fatalf("directive should switch target, got %+v", target)
	}
}

// TestRefundWithoutTargetUsesCustomerMentionedOrder：Mock 既有流程不受影响。
func TestRefundWithoutTargetUsesCustomerMentionedOrder(t *testing.T) {
	svc, st, convID := newAgentFixture(t)

	handle(t, svc, convID, "我要退款 ORD-1001")
	handle(t, svc, convID, "不想要")

	refunds := mustRefunds(t, st)
	if len(refunds) != 1 || refunds[0].OrderNo != "ORD-1001" {
		t.Fatalf("expected one ORD-1001 refund, got %+v", refunds)
	}
	if target := mustTarget(t, st, convID); target.OrderNo != "ORD-1001" {
		t.Fatalf("expected target to be auto-set to ORD-1001, got %+v", target)
	}
}
