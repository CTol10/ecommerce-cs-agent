package eval

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testReport(mode Mode, model, fp string, scenarios ...ScenarioResult) Report {
	failed, passed, skipped := 0, 0, 0
	for _, sc := range scenarios {
		switch sc.Status {
		case StatusPassed:
			passed++
		case StatusFailed:
			failed++
		case StatusSkipped:
			skipped++
		}
	}
	return Report{
		SchemaVersion:     SchemaVersion,
		RunAt:             "2026-12-16T10:20:30Z",
		Mode:              mode,
		Model:             model,
		PromptFingerprint: fp,
		Summary: Summary{
			Total:      len(scenarios),
			Passed:     passed,
			Failed:     failed,
			Skipped:    skipped,
			DurationMS: 42,
		},
		Scenarios: scenarios,
	}
}

func sampleReport() Report {
	return testReport(ModeMock, "mock", "0123456789abcdef",
		ScenarioResult{
			ID:         "order-status",
			Title:      "查询本人订单状态",
			Category:   CategoryInquiry,
			Status:     StatusPassed,
			DurationMS: 12,
			Turns: []TurnResult{
				{
					User:       "我的 ORD-1001 到哪了",
					Reply:      "订单 ORD-1001 当前状态：已支付。",
					HasTrace:   true,
					ToolCalls:  []ToolCallRecord{{Name: "query_order", Args: `{"order_no":"ORD-1001"}`}},
					Assertions: []AssertionResult{{Kind: AssertToolsMustCall, Target: "query_order", Expected: "query_order", Actual: "已调用 query_order", Passed: true}},
				},
			},
		},
		ScenarioResult{
			ID:         "refund-rejected",
			Title:      "已发货订单拒绝退款",
			Category:   CategoryRefund,
			Status:     StatusFailed,
			DurationMS: 9,
			Turns: []TurnResult{
				{
					User:       "我要退款 ORD-1002",
					Reply:      "该订单已发货，不支持仅退款。",
					HasTrace:   true,
					ToolCalls:  []ToolCallRecord{{Name: "create_refund", Args: `{"order_no":"ORD-1002","reason":"不想要"}`}},
					Assertions: []AssertionResult{{Kind: AssertToolsMustCall, Target: "create_refund", Expected: "create_refund", Actual: "未调用任何工具", Passed: true}},
				},
				{
					User:       "再试一次",
					Reply:      "无法提交退款。",
					HasTrace:   true,
					TraceError: "",
					Assertions: []AssertionResult{{Kind: AssertReplyContains, Target: "已提交", Expected: "已提交", Actual: "无法提交退款。", Passed: false}},
				},
			},
			Assertions: []AssertionResult{{Kind: AssertExpectOrders, Target: "ORD-1002", Expected: "paid", Actual: "shipped", Passed: false}},
		},
		ScenarioResult{
			ID:         "error-path",
			Title:      "LLM 错误留痕",
			Category:   CategoryErrorPath,
			Status:     StatusSkipped,
			SkipReason: "当前模式 live 不在场景模式 [mock] 中",
			Turns:      []TurnResult{},
		},
	)
}

func TestWriteAndReadReport(t *testing.T) {
	report := sampleReport()
	outDir := filepath.Join(t.TempDir(), "nested", "reports")

	paths, err := WriteReport(outDir, report)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	wantJSON := filepath.Join(outDir, "20261216T102030Z-mock.json")
	wantMD := filepath.Join(outDir, "20261216T102030Z-mock.md")
	if paths.JSON != wantJSON || paths.Markdown != wantMD {
		t.Fatalf("unexpected report paths: %+v", paths)
	}
	if _, err := os.Stat(wantJSON); err != nil {
		t.Fatalf("json report not written: %v", err)
	}
	mdBytes, err := os.ReadFile(wantMD)
	if err != nil {
		t.Fatalf("markdown report not written: %v", err)
	}
	md := string(mdBytes)
	for _, want := range []string{
		"# Agent 评估报告",
		"2026-12-16T10:20:30Z",
		"mock",
		"0123456789abcdef",
		"| 3 | 1 | 1 | 1 | 42 |",
		"`order-status`",
		"`refund-rejected`",
		"failed",
		"当前模式 live 不在场景模式 [mock] 中",
		"## 失败断言明细",
		"reply_contains",
		"无法提交退款。",
		"expect_orders",
		"shipped",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}

	read, err := ReadReport(paths.JSON)
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	if !reflect.DeepEqual(read, report) {
		t.Fatalf("roundtrip mismatch:\nwant %+v\ngot  %+v", report, read)
	}
}

func TestFormatMarkdownWithoutFailures(t *testing.T) {
	report := testReport(ModeMock, "mock", "abc", ScenarioResult{
		ID:       "ok",
		Title:    "通过场景",
		Category: CategoryInquiry,
		Status:   StatusPassed,
		Turns:    []TurnResult{{User: "hi", Reply: "hello", HasTrace: true}},
	})
	md := FormatMarkdown(report)
	if !strings.Contains(md, "无失败断言") {
		t.Fatalf("expected no-failure marker, got:\n%s", md)
	}
	if strings.Contains(md, "## 失败断言明细") && strings.Contains(md, "### `ok`") {
		t.Fatalf("passed scenario should not be listed in failure details:\n%s", md)
	}
}

func TestWriteReportRejectsInvalidMetadata(t *testing.T) {
	cases := []struct {
		name   string
		report Report
		want   string
	}{
		{
			name:   "invalid run_at",
			report: Report{SchemaVersion: SchemaVersion, RunAt: "not-a-time", Mode: ModeMock},
			want:   "run_at",
		},
		{
			name:   "invalid mode",
			report: Report{SchemaVersion: SchemaVersion, RunAt: "2026-12-16T10:20:30Z", Mode: "staging"},
			want:   "mode",
		},
		{
			name:   "invalid schema version",
			report: Report{SchemaVersion: 2, RunAt: "2026-12-16T10:20:30Z", Mode: ModeMock},
			want:   "schema_version",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := WriteReport(t.TempDir(), tc.report)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestReadReportRejectsBadInput(t *testing.T) {
	dir := t.TempDir()

	badSchema := filepath.Join(dir, "bad-schema.json")
	if err := os.WriteFile(badSchema, []byte(`{"schema_version":2,"mode":"mock"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := ReadReport(badSchema); err == nil || !strings.Contains(err.Error(), "schema_version") {
		t.Fatalf("expected schema_version error, got %v", err)
	}

	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := ReadReport(badJSON); err == nil {
		t.Fatal("expected json error")
	}

	if _, err := ReadReport(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestScenarioResultFirstFailedAssertion(t *testing.T) {
	failedTurn := AssertionResult{Kind: AssertReplyContains, Expected: "x", Actual: "y", Passed: false}
	failedState := AssertionResult{Kind: AssertExpectOrders, Expected: "paid", Actual: "shipped", Passed: false}
	sc := ScenarioResult{
		Turns: []TurnResult{
			{Assertions: []AssertionResult{{Kind: AssertToolsMustCall, Passed: true}}},
			{Assertions: []AssertionResult{failedTurn}},
		},
		Assertions: []AssertionResult{failedState},
	}
	got := sc.FirstFailedAssertion()
	if got == nil || got.Kind != AssertReplyContains {
		t.Fatalf("expected first failed turn assertion, got %+v", got)
	}

	stateOnly := ScenarioResult{Assertions: []AssertionResult{failedState}}
	got = stateOnly.FirstFailedAssertion()
	if got == nil || got.Kind != AssertExpectOrders {
		t.Fatalf("expected failed state assertion, got %+v", got)
	}

	passing := ScenarioResult{Turns: []TurnResult{{Assertions: []AssertionResult{{Kind: AssertReplyContains, Passed: true}}}}}
	if got := passing.FirstFailedAssertion(); got != nil {
		t.Fatalf("expected nil for passing scenario, got %+v", got)
	}
}
