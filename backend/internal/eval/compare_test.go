package eval

import (
	"path/filepath"
	"strings"
	"testing"
)

func statusScenario(id, status string) ScenarioResult {
	return ScenarioResult{
		ID:       id,
		Title:    "标题 " + id,
		Category: CategoryInquiry,
		Status:   status,
		Turns:    []TurnResult{{User: "hi", Reply: "yo", HasTrace: true}},
	}
}

func TestCompareSelfIsNoChange(t *testing.T) {
	report := sampleReport()
	out, err := Compare(report, report)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if !strings.Contains(out, "无变化") {
		t.Fatalf("expected no-change marker, got:\n%s", out)
	}
	for _, absent := range []string{"回归", "修复", "新增场景", "移除场景", "跳过变化"} {
		if strings.Contains(out, absent) {
			t.Fatalf("self compare should not contain %q:\n%s", absent, out)
		}
	}
}

func TestCompareMetadataDifferences(t *testing.T) {
	base := testReport(ModeMock, "mock", "aaaaaaaaaaaaaaaa")
	head := testReport(ModeLive, "deepseek-flash", "bbbbbbbbbbbbbbbb")
	out, err := Compare(base, head)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	for _, want := range []string{
		"元数据差异",
		"模式：mock → live",
		"模型：mock → deepseek-flash",
		"Prompt 指纹：aaaaaaaaaaaaaaaa → bbbbbbbbbbbbbbbb",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestCompareRegressionsAndFixes(t *testing.T) {
	baseFailed := statusScenario("fixed-one", StatusFailed)
	baseFailed.Turns[0].Assertions = []AssertionResult{
		{Kind: AssertReplyContains, Target: "已提交", Expected: "已提交", Actual: "失败", Passed: false},
	}
	headFailed := statusScenario("broken-one", StatusFailed)
	headFailed.Turns[0].Assertions = []AssertionResult{
		{Kind: AssertToolsMustCall, Target: "query_order", Expected: "query_order", Actual: "未调用任何工具", Passed: false},
	}
	base := testReport(ModeMock, "mock", "fp",
		statusScenario("broken-one", StatusPassed),
		baseFailed,
	)
	head := testReport(ModeMock, "mock", "fp",
		headFailed,
		statusScenario("fixed-one", StatusPassed),
	)

	out, err := Compare(base, head)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	for _, want := range []string{
		"回归",
		"修复",
		"broken-one",
		"fixed-one",
		"tools_must_call",
		"query_order",
		"未调用任何工具",
		"reply_contains",
		"已提交",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
	// 修复条目应引用 base 的首条失败断言。
	fixIdx := strings.Index(out, "修复")
	if fixIdx < 0 {
		t.Fatalf("missing fix section:\n%s", out)
	}
	if !strings.Contains(out[fixIdx:], "已提交") {
		t.Fatalf("expected fixed scenario summary from base failure:\n%s", out)
	}
}

func TestCompareAddedRemovedAndSkipChanges(t *testing.T) {
	baseSkipped := statusScenario("became-passed", StatusSkipped)
	baseSkipped.SkipReason = "仅 mock"
	headSkipped := statusScenario("became-skipped", StatusSkipped)
	headSkipped.SkipReason = "当前模式 live 不在场景模式 [mock] 中"

	base := testReport(ModeMock, "mock", "fp",
		baseSkipped,
		statusScenario("became-skipped", StatusPassed),
		statusScenario("removed-one", StatusPassed),
	)
	head := testReport(ModeMock, "mock", "fp",
		statusScenario("became-passed", StatusPassed),
		headSkipped,
		statusScenario("added-one", StatusFailed),
	)

	out, err := Compare(base, head)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	for _, want := range []string{
		"新增场景",
		"added-one",
		"移除场景",
		"removed-one",
		"跳过变化",
		"became-passed",
		"became-skipped",
		"当前模式 live 不在场景模式 [mock] 中",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestCompareSkipReasonChanges(t *testing.T) {
	baseSkipped := statusScenario("still-skipped", StatusSkipped)
	baseSkipped.SkipReason = "旧原因"
	headSkipped := statusScenario("still-skipped", StatusSkipped)
	headSkipped.SkipReason = "新原因"
	addedSkipped := statusScenario("new-skipped", StatusSkipped)
	addedSkipped.SkipReason = "仅 mock"

	base := testReport(ModeMock, "mock", "fp", baseSkipped)
	head := testReport(ModeMock, "mock", "fp", headSkipped, addedSkipped)
	out, err := Compare(base, head)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	for _, want := range []string{"跳过变化", "still-skipped", "旧原因 → 新原因", "新增场景", "new-skipped", "仅 mock"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestCompareOtherStatusChange(t *testing.T) {
	base := testReport(ModeMock, "mock", "fp", statusScenario("weird-one", StatusPassed))
	head := testReport(ModeMock, "mock", "fp", statusScenario("weird-one", "unknown"))
	out, err := Compare(base, head)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if !strings.Contains(out, "其他状态变化") || !strings.Contains(out, "weird-one") {
		t.Fatalf("expected other status change section:\n%s", out)
	}
}

func TestCompareRejectsUnsupportedSchema(t *testing.T) {
	good := testReport(ModeMock, "mock", "fp")
	badBase := good
	badBase.SchemaVersion = 2
	if _, err := Compare(badBase, good); err == nil || !strings.Contains(err.Error(), "schema_version") {
		t.Fatalf("expected base schema error, got %v", err)
	}
	badHead := good
	badHead.SchemaVersion = 0
	if _, err := Compare(good, badHead); err == nil || !strings.Contains(err.Error(), "schema_version") {
		t.Fatalf("expected head schema error, got %v", err)
	}
}

func TestWrittenReportsReadableByCompare(t *testing.T) {
	dir := t.TempDir()
	base := testReport(ModeMock, "mock", "fp-old", statusScenario("one", StatusPassed))
	head := testReport(ModeMock, "mock", "fp-new", statusScenario("one", StatusFailed))
	basePaths, err := WriteReport(filepath.Join(dir, "base"), base)
	if err != nil {
		t.Fatalf("write base: %v", err)
	}
	headPaths, err := WriteReport(filepath.Join(dir, "head"), head)
	if err != nil {
		t.Fatalf("write head: %v", err)
	}
	baseRead, err := ReadReport(basePaths.JSON)
	if err != nil {
		t.Fatalf("read base: %v", err)
	}
	headRead, err := ReadReport(headPaths.JSON)
	if err != nil {
		t.Fatalf("read head: %v", err)
	}
	out, err := Compare(baseRead, headRead)
	if err != nil {
		t.Fatalf("Compare written reports: %v", err)
	}
	if !strings.Contains(out, "回归") || !strings.Contains(out, "one") || !strings.Contains(out, "fp-old → fp-new") {
		t.Fatalf("unexpected compare output:\n%s", out)
	}
}
