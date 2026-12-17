package eval

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func findAssertion(t *testing.T, results []AssertionResult, kind string) AssertionResult {
	t.Helper()
	for _, r := range results {
		if r.Kind == kind {
			return r
		}
	}
	t.Fatalf("assertion kind %q not found in %+v", kind, results)
	return AssertionResult{}
}

func TestEvaluateTurnAssertionsToolCalls(t *testing.T) {
	snap := TurnResult{
		Reply: "订单 ORD-1001 当前状态：已支付",
		ToolCalls: []ToolCallRecord{
			{Name: "set_refund_target", Args: `{"order_no":"ORD-1001"}`},
			{Name: "query_order", Args: `{"order_no":"ORD-1001","verbose":true}`},
		},
	}

	t.Run("must call pass subset and order insensitive", func(t *testing.T) {
		expect := &Expect{
			ToolsMustCall: []ToolExpectation{
				{Name: "query_order", ArgsContains: map[string]any{"order_no": "ORD-1001"}},
				{Name: "set_refund_target", ArgsContains: map[string]any{"order_no": "ORD-1001"}},
			},
		}
		got := EvaluateTurnAssertions(expect, snap)
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		for _, r := range got {
			if !r.Passed {
				t.Fatalf("expected pass, got %+v", r)
			}
			if r.Kind != AssertToolsMustCall {
				t.Fatalf("unexpected kind %q", r.Kind)
			}
		}
	})

	t.Run("must call without args matches any args", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{Name: "query_order"}},
		}, TurnResult{ToolCalls: []ToolCallRecord{{Name: "query_order", Args: `{}`}}})
		if len(got) != 1 || !got[0].Passed {
			t.Fatalf("expected pass, got %+v", got)
		}
	})

	t.Run("must call supports nested args subset", func(t *testing.T) {
		call := TurnResult{ToolCalls: []ToolCallRecord{
			{Name: "update", Args: `{"order":{"no":"ORD-1001","channel":"web"},"tags":["a","b"]}`},
		}}
		got := EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{
				Name:         "update",
				ArgsContains: map[string]any{"order": map[string]any{"no": "ORD-1001"}},
			}},
		}, call)
		if len(got) != 1 || !got[0].Passed {
			t.Fatalf("expected nested subset match pass, got %+v", got)
		}
		got = EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{
				Name:         "update",
				ArgsContains: map[string]any{"tags": []any{"a", "c"}},
			}},
		}, call)
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected array exact mismatch fail, got %+v", got)
		}
	})

	t.Run("must call fails on missing tool", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{Name: "create_refund", ArgsContains: map[string]any{"order_no": "ORD-1001"}}},
		}, snap)
		if len(got) != 1 {
			t.Fatalf("expected 1 assertion, got %+v", got)
		}
		r := got[0]
		if r.Passed {
			t.Fatal("expected failure")
		}
		if r.Target != "create_refund" {
			t.Fatalf("expected target create_refund, got %q", r.Target)
		}
		if !strings.Contains(r.Expected, "ORD-1001") || !strings.Contains(r.Actual, "query_order") {
			t.Fatalf("expected expected/actual details, got %+v", r)
		}
	})

	t.Run("must call fails on args mismatch", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{Name: "query_order", ArgsContains: map[string]any{"order_no": "ORD-1002"}}},
		}, snap)
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected failure, got %+v", got)
		}
		if !strings.Contains(got[0].Expected, "ORD-1002") {
			t.Fatalf("expected expected to mention ORD-1002, got %+v", got[0])
		}
	})

	t.Run("must call fails on invalid tool args json", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{
			ToolsMustCall: []ToolExpectation{{Name: "query_order", ArgsContains: map[string]any{"order_no": "ORD-1001"}}},
		}, TurnResult{ToolCalls: []ToolCallRecord{{Name: "query_order", Args: "not-json"}}})
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected failure, got %+v", got)
		}
	})

	t.Run("must not call pass and fail", func(t *testing.T) {
		pass := EvaluateTurnAssertions(&Expect{ToolsMustNotCall: []string{"create_refund"}}, snap)
		if len(pass) != 1 || !pass[0].Passed {
			t.Fatalf("expected pass, got %+v", pass)
		}
		fail := EvaluateTurnAssertions(&Expect{ToolsMustNotCall: []string{"query_order"}}, snap)
		if len(fail) != 1 || fail[0].Passed {
			t.Fatalf("expected failure, got %+v", fail)
		}
		if fail[0].Target != "query_order" || fail[0].Actual == "" {
			t.Fatalf("expected target and actual details, got %+v", fail[0])
		}
	})
}

func TestEvaluateTurnAssertionsReplyRules(t *testing.T) {
	snap := TurnResult{Reply: "订单 ORD-1001 当前状态：已支付"}

	t.Run("reply contains case-insensitive", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{ReplyContains: []string{"ord-1001", "已支付"}}, snap)
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		for _, r := range got {
			if !r.Passed || r.Kind != AssertReplyContains {
				t.Fatalf("expected pass, got %+v", r)
			}
		}
	})

	t.Run("reply contains missing substring fails", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{ReplyContains: []string{"ORD-1001", "已退款"}}, snap)
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		if !got[0].Passed {
			t.Fatalf("expected first pass, got %+v", got[0])
		}
		if got[1].Passed || got[1].Expected != "已退款" || !strings.Contains(got[1].Actual, "已支付") {
			t.Fatalf("expected second failure with details, got %+v", got[1])
		}
	})

	t.Run("reply not contains fails case-insensitive", func(t *testing.T) {
		got := EvaluateTurnAssertions(&Expect{ReplyNotContains: []string{"cannot refund", "已支付"}}, snap)
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		if !got[0].Passed {
			t.Fatalf("expected first pass, got %+v", got[0])
		}
		if got[1].Passed || got[1].Kind != AssertReplyNotContains || got[1].Expected != "不包含 已支付" {
			t.Fatalf("expected second failure, got %+v", got[1])
		}
	})
}

func TestEvaluateTurnAssertionsTraceError(t *testing.T) {
	cases := []struct {
		name     string
		want     bool
		snap     TurnResult
		passed   bool
		actualIn string
	}{
		{
			name:   "expect non-empty with error passes",
			want:   true,
			snap:   TurnResult{HasTrace: true, TraceError: "llm failed"},
			passed: true,
		},
		{
			name:   "expect non-empty with empty error fails",
			want:   true,
			snap:   TurnResult{HasTrace: true, TraceError: ""},
			passed: false,
		},
		{
			name:     "expect non-empty without trace fails",
			want:     true,
			snap:     TurnResult{HasTrace: false},
			passed:   false,
			actualIn: "无留痕",
		},
		{
			name:   "expect empty with no error passes",
			want:   false,
			snap:   TurnResult{HasTrace: true, TraceError: ""},
			passed: true,
		},
		{
			name:     "expect empty with error fails",
			want:     false,
			snap:     TurnResult{HasTrace: true, TraceError: "stream broke"},
			passed:   false,
			actualIn: "stream broke",
		},
		{
			name:     "expect empty without trace fails",
			want:     false,
			snap:     TurnResult{HasTrace: false},
			passed:   false,
			actualIn: "无留痕",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateTurnAssertions(&Expect{TraceErrorNonempty: boolPtr(tc.want)}, tc.snap)
			if len(got) != 1 {
				t.Fatalf("expected 1 assertion, got %+v", got)
			}
			r := got[0]
			if r.Kind != AssertTraceErrorNonempty {
				t.Fatalf("unexpected kind %q", r.Kind)
			}
			if r.Passed != tc.passed {
				t.Fatalf("expected passed=%v, got %+v", tc.passed, r)
			}
			if tc.actualIn != "" && !strings.Contains(r.Actual, tc.actualIn) {
				t.Fatalf("expected actual containing %q, got %+v", tc.actualIn, r)
			}
		})
	}
}

func TestEvaluateTurnAssertionsNilExpect(t *testing.T) {
	if got := EvaluateTurnAssertions(nil, TurnResult{}); got != nil {
		t.Fatalf("expected nil for nil expect, got %+v", got)
	}
}

func newEvalStore(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "eval.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	conv, err := st.CreateConversation(context.Background(), 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	return st, conv.ID
}

func TestEvaluateStateAssertionsOrdersRefundsTarget(t *testing.T) {
	ctx := context.Background()
	st, convID := newEvalStore(t)

	order, err := st.GetOrderByNo(ctx, "ORD-1001")
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	refund, created, err := st.CreateRefund(ctx, order.ID, domain.ReasonNoLongerWanted)
	if err != nil || !created {
		t.Fatalf("create refund: %+v created=%v err=%v", refund, created, err)
	}
	if err := st.SaveConversationTarget(ctx, convID, "ORD-1001", "ORD-1002"); err != nil {
		t.Fatalf("save target: %v", err)
	}

	t.Run("all pass", func(t *testing.T) {
		expect := &ExpectState{
			Orders: map[string]string{"ORD-1001": "paid"},
			Refunds: &[]RefundExpect{
				{OrderNo: "ORD-1001", Status: string(domain.RefundPendingApproval)},
			},
			Target: &TargetExpect{
				TargetOrderNo:  strPtr("ORD-1001"),
				PendingOrderNo: strPtr("ORD-1002"),
			},
		}
		got := EvaluateStateAssertions(ctx, st, convID, expect)
		if len(got) != 4 {
			t.Fatalf("expected 4 assertions, got %+v", got)
		}
		for _, r := range got {
			if !r.Passed {
				t.Fatalf("expected pass, got %+v", r)
			}
		}
	})

	t.Run("omitted fields are not asserted", func(t *testing.T) {
		if got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{}); len(got) != 0 {
			t.Fatalf("expected no assertions, got %+v", got)
		}
		if got := EvaluateStateAssertions(ctx, st, convID, nil); got != nil {
			t.Fatalf("expected nil for nil expect, got %+v", got)
		}
	})

	t.Run("order status mismatch reports expected vs actual", func(t *testing.T) {
		got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{
			Orders: map[string]string{"ORD-1001": "refunded"},
		})
		if len(got) != 1 {
			t.Fatalf("expected 1 assertion, got %+v", got)
		}
		if got[0].Passed || got[0].Expected != "refunded" || got[0].Actual != "paid" {
			t.Fatalf("unexpected mismatch result: %+v", got[0])
		}
	})

	t.Run("missing order fails explicitly", func(t *testing.T) {
		got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{
			Orders: map[string]string{"ORD-9999": "paid"},
		})
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected failure, got %+v", got)
		}
		if !strings.Contains(got[0].Actual, "查询失败") {
			t.Fatalf("expected query failure detail, got %+v", got[0])
		}
	})

	t.Run("refunds empty expected but one exists fails", func(t *testing.T) {
		empty := []RefundExpect{}
		got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{Refunds: &empty})
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected failure, got %+v", got)
		}
		if got[0].Expected != "[]" || !strings.Contains(got[0].Actual, "ORD-1001:pending_approval") {
			t.Fatalf("expected expected/actual details, got %+v", got[0])
		}
	})

	t.Run("refunds missing expected refund fails", func(t *testing.T) {
		expect := []RefundExpect{
			{OrderNo: "ORD-1001", Status: "pending_approval"},
			{OrderNo: "ORD-2002", Status: "approved"},
		}
		got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{Refunds: &expect})
		if len(got) != 1 || got[0].Passed {
			t.Fatalf("expected failure, got %+v", got)
		}
		if !strings.Contains(got[0].Expected, "ORD-2002:approved") ||
			strings.Contains(got[0].Actual, "ORD-2002") {
			t.Fatalf("unexpected expected/actual details: %+v", got[0])
		}
	})

	t.Run("target mismatch fails per field", func(t *testing.T) {
		got := EvaluateStateAssertions(ctx, st, convID, &ExpectState{
			Target: &TargetExpect{
				TargetOrderNo:  strPtr("ORD-2002"),
				PendingOrderNo: strPtr(""),
			},
		})
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		if got[0].Passed || got[0].Target != "target_order_no" || got[0].Actual != "ORD-1001" {
			t.Fatalf("unexpected target assertion: %+v", got[0])
		}
		if got[1].Passed || got[1].Target != "pending_order_no" || got[1].Actual != "ORD-1002" {
			t.Fatalf("unexpected pending assertion: %+v", got[1])
		}
	})

	t.Run("refund approval updates order and refund state", func(t *testing.T) {
		if _, err := st.ApproveRefund(ctx, refund.ID, "agent"); err != nil {
			t.Fatalf("approve refund: %v", err)
		}
		expect := &ExpectState{
			Orders: map[string]string{"ORD-1001": "refunded"},
			Refunds: &[]RefundExpect{
				{OrderNo: "ORD-1001", Status: "approved"},
			},
		}
		got := EvaluateStateAssertions(ctx, st, convID, expect)
		if len(got) != 2 {
			t.Fatalf("expected 2 assertions, got %+v", got)
		}
		for _, r := range got {
			if !r.Passed {
				t.Fatalf("expected pass, got %+v", r)
			}
		}
	})
}
