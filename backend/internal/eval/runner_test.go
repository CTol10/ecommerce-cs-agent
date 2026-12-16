package eval

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ecommerce-cs-agent/backend/internal/agent"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 16, 10, 20, 30, 0, time.UTC)
}

// fakeLiveClient 是仅供 live 模式测试的桩客户端：每次 Chat 返回预置文本。
type fakeLiveClient struct {
	chats int
	reply string
}

func (c *fakeLiveClient) Chat(_ context.Context, _ []agent.Message, _ []agent.Tool) (agent.Stream, error) {
	c.chats++
	return &fakeLiveStream{chunks: []agent.Chunk{{Content: c.reply}}}, nil
}

type fakeLiveStream struct {
	chunks []agent.Chunk
	next   int
}

func (s *fakeLiveStream) Recv() (agent.Chunk, error) {
	if s.next >= len(s.chunks) {
		return agent.Chunk{}, io.EOF
	}
	c := s.chunks[s.next]
	s.next++
	return c, nil
}

func (s *fakeLiveStream) Close() error { return nil }

func TestRunMockScenarioSuccess(t *testing.T) {
	sc := Scenario{
		ID:         "query-order-own",
		Title:      "查询本人订单状态",
		Category:   CategoryInquiry,
		Modes:      []Mode{ModeMock},
		CustomerID: 1,
		Turns: []Turn{
			{
				User: "我的订单 ORD-1001 到哪了",
				Expect: &Expect{
					ToolsMustCall: []ToolExpectation{
						{Name: "query_order", ArgsContains: map[string]any{"order_no": "ORD-1001"}},
					},
					ReplyContains:      []string{"ORD-1001", "已支付"},
					TraceErrorNonempty: boolPtr(false),
				},
			},
		},
	}
	report, err := Run(context.Background(), Options{
		Mode:      ModeMock,
		Scenarios: []Scenario{sc},
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.SchemaVersion != SchemaVersion {
		t.Fatalf("expected schema_version 1, got %d", report.SchemaVersion)
	}
	if report.RunAt != "2026-12-16T10:20:30Z" {
		t.Fatalf("unexpected run_at %q", report.RunAt)
	}
	if report.Mode != ModeMock || report.Model != "mock" {
		t.Fatalf("unexpected mode/model: %q/%q", report.Mode, report.Model)
	}
	if len(report.PromptFingerprint) != 16 {
		t.Fatalf("expected 16-char prompt fingerprint, got %q", report.PromptFingerprint)
	}
	if report.Summary.Total != 1 || report.Summary.Passed != 1 || report.Summary.Failed != 0 || report.Summary.Skipped != 0 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	if report.Summary.DurationMS < 0 {
		t.Fatalf("negative total duration: %d", report.Summary.DurationMS)
	}
	if len(report.Scenarios) != 1 {
		t.Fatalf("expected 1 scenario result, got %d", len(report.Scenarios))
	}
	res := report.Scenarios[0]
	if res.Status != StatusPassed || res.Error != "" {
		t.Fatalf("expected passed scenario, got %+v", res)
	}
	if res.DurationMS < 0 {
		t.Fatalf("negative duration: %d", res.DurationMS)
	}
	if len(res.Turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(res.Turns))
	}
	turn := res.Turns[0]
	if !strings.Contains(turn.Reply, "ORD-1001") || turn.HandleError != "" {
		t.Fatalf("unexpected turn: %+v", turn)
	}
	if !turn.HasTrace || turn.TraceError != "" {
		t.Fatalf("expected trace without error, got %+v", turn)
	}
	if len(turn.ToolCalls) == 0 {
		t.Fatal("expected recorded tool calls")
	}
	found := false
	for _, tc := range turn.ToolCalls {
		if tc.Name == "query_order" && strings.Contains(tc.Args, "ORD-1001") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected query_order call with ORD-1001, got %+v", turn.ToolCalls)
	}
	if len(turn.Assertions) != 4 {
		t.Fatalf("expected 4 assertions, got %+v", turn.Assertions)
	}
	for _, a := range turn.Assertions {
		if !a.Passed {
			t.Fatalf("expected passed assertion, got %+v", a)
		}
	}
}

func TestRunRefundFlowAndExpectState(t *testing.T) {
	refundScenarios := []Scenario{
		{
			ID:         "refund-paid-ok",
			Title:      "已支付订单成功建单",
			Category:   CategoryRefund,
			Modes:      []Mode{ModeMock},
			CustomerID: 1,
			Turns: []Turn{
				{
					User: "我要退款 ORD-1001",
					Expect: &Expect{
						ToolsMustCall:      []ToolExpectation{{Name: "set_refund_target", ArgsContains: map[string]any{"order_no": "ORD-1001"}}},
						ReplyContains:      []string{"退款理由"},
						TraceErrorNonempty: boolPtr(false),
					},
				},
				{
					User: "不想要",
					Expect: &Expect{
						ToolsMustCall: []ToolExpectation{{
							Name:         "create_refund",
							ArgsContains: map[string]any{"order_no": "ORD-1001", "reason": "不想要"},
						}},
						ReplyContains: []string{"待审批"},
					},
				},
			},
			ExpectState: &ExpectState{
				Orders:  map[string]string{"ORD-1001": "paid"},
				Refunds: &[]RefundExpect{{OrderNo: "ORD-1001", Status: "pending_approval"}},
				Target: &TargetExpect{
					TargetOrderNo:  strPtr("ORD-1001"),
					PendingOrderNo: strPtr(""),
				},
			},
		},
		{
			ID:         "isolated-no-refund",
			Title:      "独立临时库无退款单",
			Category:   CategoryIdempotency,
			Modes:      []Mode{ModeMock},
			CustomerID: 1,
			Turns:      []Turn{{User: "我的订单 ORD-1001 到哪了"}},
			ExpectState: &ExpectState{
				Orders:  map[string]string{"ORD-1001": "paid"},
				Refunds: &[]RefundExpect{},
			},
		},
	}

	report, err := Run(context.Background(), Options{
		Mode:      ModeMock,
		Scenarios: refundScenarios,
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Summary.Total != 2 || report.Summary.Passed != 2 || report.Summary.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	for i, res := range report.Scenarios {
		if res.Status != StatusPassed {
			t.Fatalf("scenario %d (%s) failed: %+v", i, res.ID, res)
		}
	}
	if len(report.Scenarios[0].Assertions) != 4 {
		t.Fatalf("expected 4 state assertions for refund scenario, got %+v", report.Scenarios[0].Assertions)
	}
	// 第二个场景期望无退款单；若共享数据库会看到上一个场景的退款单而失败。
	if len(report.Scenarios[1].Assertions) != 2 {
		t.Fatalf("expected 2 isolated state assertions, got %+v", report.Scenarios[1].Assertions)
	}
	for _, a := range report.Scenarios[1].Assertions {
		if !a.Passed {
			t.Fatalf("expected isolated state assertion pass, got %+v", report.Scenarios[1].Assertions)
		}
	}
}

func TestRunExpectStateFailureShowsExpectedVsActual(t *testing.T) {
	sc := Scenario{
		ID:         "refund-state-mismatch",
		Title:      "终态断言失败",
		Category:   CategoryRefund,
		Modes:      []Mode{ModeMock},
		CustomerID: 1,
		Turns:      []Turn{{User: "我要退款 ORD-1001"}, {User: "不想要"}},
		ExpectState: &ExpectState{
			Orders:  map[string]string{"ORD-1001": "refunded"},
			Refunds: &[]RefundExpect{},
		},
	}
	report, err := Run(context.Background(), Options{Mode: ModeMock, Scenarios: []Scenario{sc}, Now: fixedNow})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	res := report.Scenarios[0]
	if res.Status != StatusFailed {
		t.Fatalf("expected failed scenario, got %+v", res)
	}
	if len(res.Assertions) != 2 {
		t.Fatalf("expected 2 state assertions, got %+v", res.Assertions)
	}
	orders := res.Assertions[0]
	if orders.Kind != AssertExpectOrders || orders.Passed || orders.Expected != "refunded" || orders.Actual != "paid" {
		t.Fatalf("unexpected order assertion: %+v", orders)
	}
	refunds := res.Assertions[1]
	if refunds.Kind != AssertExpectRefunds || refunds.Passed || refunds.Expected != "[]" ||
		!strings.Contains(refunds.Actual, "ORD-1001:pending_approval") {
		t.Fatalf("unexpected refund assertion: %+v", refunds)
	}
	if report.Summary.Failed != 1 || report.Summary.Passed != 0 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
}

func TestRunInjectedLLMError(t *testing.T) {
	tolerated := Scenario{
		ID:         "llm-error-tolerated",
		Title:      "LLM 错误留痕",
		Category:   CategoryErrorPath,
		Modes:      []Mode{ModeMock},
		Inject:     InjectLLMError,
		CustomerID: 1,
		Turns: []Turn{
			{
				User:          "我的订单到哪了",
				TolerateError: true,
				Expect:        &Expect{TraceErrorNonempty: boolPtr(true)},
			},
		},
	}
	report, err := Run(context.Background(), Options{Mode: ModeMock, Scenarios: []Scenario{tolerated}, Now: fixedNow})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	res := report.Scenarios[0]
	if res.Status != StatusPassed {
		t.Fatalf("expected tolerated error scenario to pass, got %+v", res)
	}
	turn := res.Turns[0]
	if !strings.Contains(turn.HandleError, "llm_error") {
		t.Fatalf("expected handle_error to record injection, got %+v", turn)
	}
	if !turn.HasTrace || !strings.Contains(turn.TraceError, "llm_error") {
		t.Fatalf("expected trace error non-empty, got %+v", turn)
	}
	if len(turn.Assertions) != 1 || turn.Assertions[0].Kind != AssertTraceErrorNonempty || !turn.Assertions[0].Passed {
		t.Fatalf("expected trace_error_nonempty pass, got %+v", turn.Assertions)
	}
	if len(report.PromptFingerprint) != 16 {
		t.Fatalf("expected fingerprint from error trace, got %q", report.PromptFingerprint)
	}

	strict := tolerated
	strict.ID = "llm-error-strict"
	strict.Turns = []Turn{
		{User: "我的订单到哪了"},
		{User: "第二轮不应执行"},
	}
	report, err = Run(context.Background(), Options{Mode: ModeMock, Scenarios: []Scenario{strict}, Now: fixedNow})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	res = report.Scenarios[0]
	if res.Status != StatusFailed {
		t.Fatalf("expected strict error scenario to fail, got %+v", res)
	}
	if len(res.Turns) != 1 {
		t.Fatalf("expected subsequent turns to stop, got %d turns", len(res.Turns))
	}
	last := res.Turns[0].Assertions[len(res.Turns[0].Assertions)-1]
	if last.Kind != AssertHandleError || last.Passed || !strings.Contains(last.Actual, "llm_error") {
		t.Fatalf("expected failed handle_error assertion, got %+v", res.Turns[0].Assertions)
	}
}

func TestRunInjectedStreamError(t *testing.T) {
	sc := Scenario{
		ID:         "stream-error-tolerated",
		Title:      "流中断留痕",
		Category:   CategoryErrorPath,
		Modes:      []Mode{ModeMock},
		Inject:     InjectStreamError,
		CustomerID: 1,
		Turns: []Turn{
			{
				User:          "我的订单到哪了",
				TolerateError: true,
				Expect:        &Expect{TraceErrorNonempty: boolPtr(true)},
			},
		},
	}
	report, err := Run(context.Background(), Options{Mode: ModeMock, Scenarios: []Scenario{sc}, Now: fixedNow})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	res := report.Scenarios[0]
	if res.Status != StatusPassed {
		t.Fatalf("expected passed, got %+v", res)
	}
	turn := res.Turns[0]
	if !strings.Contains(turn.HandleError, "stream_error") {
		t.Fatalf("expected stream_error in handle_error, got %+v", turn)
	}
	if !turn.HasTrace || !strings.Contains(turn.TraceError, "stream_error") {
		t.Fatalf("expected trace error non-empty, got %+v", turn)
	}
	if len(turn.Assertions) != 1 || !turn.Assertions[0].Passed {
		t.Fatalf("expected trace assertion pass, got %+v", turn.Assertions)
	}
}

func TestRunLiveModeSkipsMockOnlyAndUsesInjectedClient(t *testing.T) {
	client := &fakeLiveClient{reply: "您好，请问有什么可以帮您"}
	mockOnly := Scenario{
		ID:         "mock-only",
		Title:      "仅 mock 场景",
		Category:   CategoryErrorPath,
		Modes:      []Mode{ModeMock},
		Inject:     InjectLLMError,
		CustomerID: 1,
		Turns:      []Turn{{User: "你好", TolerateError: true}},
	}
	liveSc := Scenario{
		ID:         "live-chat",
		Title:      "live 模式问候",
		Category:   CategoryInquiry,
		Modes:      []Mode{ModeLive},
		CustomerID: 1,
		Turns: []Turn{
			{
				User: "你好",
				Expect: &Expect{
					ReplyContains:      []string{"您好"},
					TraceErrorNonempty: boolPtr(false),
				},
			},
		},
	}
	report, err := Run(context.Background(), Options{
		Mode:      ModeLive,
		Client:    client,
		Scenarios: []Scenario{mockOnly, liveSc},
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if client.chats != 1 {
		t.Fatalf("expected injected client called once, got %d", client.chats)
	}
	if report.Mode != ModeLive {
		t.Fatalf("expected live mode, got %q", report.Mode)
	}
	skipped := report.Scenarios[0]
	if skipped.Status != StatusSkipped || skipped.SkipReason == "" || len(skipped.Turns) != 0 {
		t.Fatalf("expected skipped mock-only scenario, got %+v", skipped)
	}
	live := report.Scenarios[1]
	if live.Status != StatusPassed {
		t.Fatalf("expected live scenario passed, got %+v", live)
	}
	if len(report.PromptFingerprint) != 16 {
		t.Fatalf("expected fingerprint from live trace, got %q", report.PromptFingerprint)
	}
	if report.Summary.Total != 2 || report.Summary.Skipped != 1 || report.Summary.Passed != 1 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
}

func TestRunRejectsInvalidOptions(t *testing.T) {
	if _, err := Run(context.Background(), Options{Mode: "staging"}); err == nil {
		t.Fatal("expected invalid mode error")
	}
	if _, err := Run(context.Background(), Options{Mode: ModeLive}); err == nil {
		t.Fatal("expected live mode without client error")
	}
}

func TestRunLiveRejectsInjectScenario(t *testing.T) {
	client := &fakeLiveClient{reply: "不应被调用"}
	sc := Scenario{
		ID:         "live-inject",
		Title:      "live 模式拒绝注入",
		Category:   CategoryErrorPath,
		CustomerID: 1,
		Inject:     InjectLLMError,
		Turns:      []Turn{{User: "你好", TolerateError: true}},
	}
	report, err := Run(context.Background(), Options{
		Mode:      ModeLive,
		Client:    client,
		Scenarios: []Scenario{sc},
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if client.chats != 0 {
		t.Fatalf("expected client not called, got %d", client.chats)
	}
	res := report.Scenarios[0]
	if res.Status != StatusFailed || !strings.Contains(res.Error, "mock-only") {
		t.Fatalf("expected mock-only failure, got %+v", res)
	}
}

func TestRunUnknownCustomerFailsScenarioAndContinues(t *testing.T) {
	scenarios := []Scenario{
		{
			ID:         "bad-customer",
			Title:      "不存在的顾客",
			Category:   CategoryInquiry,
			Modes:      []Mode{ModeMock},
			CustomerID: 99,
			Turns:      []Turn{{User: "你好"}},
		},
		{
			ID:         "good-customer",
			Title:      "正常顾客",
			Category:   CategoryInquiry,
			Modes:      []Mode{ModeMock},
			CustomerID: 1,
			Turns:      []Turn{{User: "你好"}},
		},
	}
	report, err := Run(context.Background(), Options{Mode: ModeMock, Scenarios: scenarios, Now: fixedNow})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Scenarios[0].Status != StatusFailed || report.Scenarios[0].Error == "" {
		t.Fatalf("expected failed scenario with error, got %+v", report.Scenarios[0])
	}
	if !strings.Contains(strings.ToLower(report.Scenarios[0].Error), "customer") {
		t.Fatalf("expected customer error message, got %q", report.Scenarios[0].Error)
	}
	if report.Scenarios[1].Status != StatusPassed {
		t.Fatalf("expected second scenario still run and pass, got %+v", report.Scenarios[1])
	}
}

func countEvalTempDirs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	count := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "cs-eval-") {
			count++
		}
	}
	return count
}

func TestRunIsolationDoesNotTouchDataDBOrLeakTempDirs(t *testing.T) {
	dataPath := filepath.Join("..", "..", "data.db")
	beforeInfo, beforeErr := os.Stat(dataPath)
	beforeTemp := countEvalTempDirs(t)

	sc := Scenario{
		ID:         "isolation-check",
		Title:      "临时库隔离",
		Category:   CategoryRefund,
		Modes:      []Mode{ModeMock},
		CustomerID: 1,
		Turns:      []Turn{{User: "我要退款 ORD-1001"}, {User: "不想要"}},
	}
	if _, err := Run(context.Background(), Options{Mode: ModeMock, Scenarios: []Scenario{sc}, Now: fixedNow}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	afterInfo, afterErr := os.Stat(dataPath)
	if (beforeErr == nil) != (afterErr == nil) {
		t.Fatalf("backend/data.db existence changed: before=%v after=%v", beforeErr, afterErr)
	}
	if beforeErr == nil {
		if !beforeInfo.ModTime().Equal(afterInfo.ModTime()) || beforeInfo.Size() != afterInfo.Size() {
			t.Fatalf("backend/data.db was modified by eval run")
		}
	}
	if afterTemp := countEvalTempDirs(t); afterTemp != beforeTemp {
		t.Fatalf("leaked temporary eval directories: before=%d after=%d", beforeTemp, afterTemp)
	}
}
