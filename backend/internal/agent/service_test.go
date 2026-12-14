package agent

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

func newAgentFixture(t *testing.T) (*Service, *store.Store, int64) {
	t.Helper()
	return newAgentFixtureWithClient(t, NewMockClient())
}

func newAgentFixtureWithClient(t *testing.T, client LLMClient) (*Service, *store.Store, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	conv, err := st.CreateConversation(context.Background(), 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	return NewService(st, client), st, conv.ID
}

func handle(t *testing.T, svc *Service, convID int64, text string) (string, int) {
	t.Helper()
	chunks := 0
	reply, err := svc.Handle(context.Background(), convID, text, func(string) error {
		chunks++
		return nil
	})
	if err != nil {
		t.Fatalf("handle %q: %v", text, err)
	}
	return reply, chunks
}

func TestHandleQueryOrder(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	reply, chunks := handle(t, svc, convID, "我的订单 ORD-1001 到哪了")
	for _, want := range []string{"ORD-1001", "已支付", "纯棉基础T恤", "¥99.00"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("reply missing %q: %s", want, reply)
		}
	}
	if chunks < 2 {
		t.Fatalf("expected streamed chunks, got %d", chunks)
	}

	msgs, err := st.ListMessages(context.Background(), convID)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("expected persisted user+agent messages, got %d err=%v", len(msgs), err)
	}
	if msgs[0].Role != store.RoleCustomer || msgs[1].Role != store.RoleAgent {
		t.Fatalf("unexpected message roles: %+v", msgs)
	}
}

func TestHandleListOrders(t *testing.T) {
	svc, _, convID := newAgentFixture(t)
	reply, _ := handle(t, svc, convID, "我有哪些订单")
	if !strings.Contains(reply, "ORD-1002") || !strings.Contains(reply, "已发货") {
		t.Fatalf("unexpected list reply: %s", reply)
	}
}

func TestHandleProductQuery(t *testing.T) {
	svc, _, convID := newAgentFixture(t)
	reply, _ := handle(t, svc, convID, "这个跑鞋多少钱")
	if !strings.Contains(reply, "透气跑鞋") || !strings.Contains(reply, "¥459.00") {
		t.Fatalf("unexpected product reply: %s", reply)
	}
}

func TestHandleRefundPolicy(t *testing.T) {
	svc, _, convID := newAgentFixture(t)
	reply, _ := handle(t, svc, convID, "你们的退款政策是什么")
	if !strings.Contains(reply, "全额仅退款") {
		t.Fatalf("unexpected policy reply: %s", reply)
	}
}

func TestHandleRefundFlowIsIdempotent(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	ctx := context.Background()

	first, _ := handle(t, svc, convID, "我要退款 ORD-1001")
	if !strings.Contains(first, "退款理由") {
		t.Fatalf("expected request for reason, got: %s", first)
	}
	second, _ := handle(t, svc, convID, "不想要")
	if !strings.Contains(second, "待审批") || !strings.Contains(second, "退款单") {
		t.Fatalf("expected refund created, got: %s", second)
	}

	refunds, err := st.ListRefunds(ctx)
	if err != nil || len(refunds) != 1 {
		t.Fatalf("expected 1 refund, got %d err=%v", len(refunds), err)
	}
	if refunds[0].Refund.Status != domain.RefundPendingApproval {
		t.Fatalf("expected pending_approval, got %q", refunds[0].Refund.Status)
	}

	third, _ := handle(t, svc, convID, "我要退款 ORD-1001 不想要")
	if !strings.Contains(third, "无需重复提交") {
		t.Fatalf("expected idempotent reply, got: %s", third)
	}
	refunds, _ = st.ListRefunds(ctx)
	if len(refunds) != 1 {
		t.Fatalf("idempotency broken: %d refunds", len(refunds))
	}
}

func TestHandleFreeTextRefundReason(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	handle(t, svc, convID, "我要退款 ORD-1001")
	reply, _ := handle(t, svc, convID, "质量太差了")
	if !strings.Contains(reply, "待审批") {
		t.Fatalf("expected refund created, got: %s", reply)
	}
	refunds, err := st.ListRefunds(context.Background())
	if err != nil || len(refunds) != 1 {
		t.Fatalf("expected 1 refund, got %d err=%v", len(refunds), err)
	}
	if string(refunds[0].Refund.Reason) != "质量太差了" {
		t.Fatalf("expected free-text reason, got %q", refunds[0].Refund.Reason)
	}
}

func TestHandleRejectsNonPaidRefund(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	reply, _ := handle(t, svc, convID, "我要退款 ORD-1002 不想要")
	if !strings.Contains(reply, "已发货") {
		t.Fatalf("expected non-refundable reason, got: %s", reply)
	}
	refunds, _ := st.ListRefunds(context.Background())
	if len(refunds) != 0 {
		t.Fatalf("expected no refund created, got %d", len(refunds))
	}
}

func TestHandlePersistsPartialReplyOnEmitError(t *testing.T) {
	svc, st, convID := newAgentFixture(t)
	chunks := 0
	_, err := svc.Handle(context.Background(), convID, "我的订单 ORD-1001 到哪了", func(string) error {
		chunks++
		return errors.New("client disconnected")
	})
	if err == nil {
		t.Fatal("expected emit error to be returned")
	}
	if chunks != 1 {
		t.Fatalf("expected the first emitted chunk to fail, got %d chunks", chunks)
	}
	msgs, listErr := st.ListMessages(context.Background(), convID)
	if listErr != nil {
		t.Fatalf("list messages: %v", listErr)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected customer message + partial agent reply, got %d", len(msgs))
	}
	if msgs[1].Role != store.RoleAgent || !strings.Contains(msgs[1].Content, "订单") {
		t.Fatalf("unexpected partial reply: %+v", msgs[1])
	}
}

func TestHandleEmptyMessage(t *testing.T) {
	svc, _, convID := newAgentFixture(t)
	if _, err := svc.Handle(context.Background(), convID, "   ", nil); !errors.Is(err, ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage, got %v", err)
	}
}

func TestHandleUnknownConversation(t *testing.T) {
	svc, _, _ := newAgentFixture(t)
	if _, err := svc.Handle(context.Background(), 99999, "你好", nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
