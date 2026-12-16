package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SchemaVersion 是报告 JSON 结构的当前版本。
const SchemaVersion = 1

// 场景结果状态。
const (
	StatusPassed  = "passed"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
)

const reportFileNameLayout = "20060102T150405Z"

// Report 是一次评估运行的完整结果。
type Report struct {
	SchemaVersion     int              `json:"schema_version"`
	RunAt             string           `json:"run_at"`
	Mode              Mode             `json:"mode"`
	Model             string           `json:"model"`
	PromptFingerprint string           `json:"prompt_fingerprint"`
	Summary           Summary          `json:"summary"`
	Scenarios         []ScenarioResult `json:"scenarios"`
}

// Summary 是场景结果汇总。
type Summary struct {
	Total      int   `json:"total"`
	Passed     int   `json:"passed"`
	Failed     int   `json:"failed"`
	Skipped    int   `json:"skipped"`
	DurationMS int64 `json:"duration_ms"`
}

// ScenarioResult 是单个场景的运行结果。
type ScenarioResult struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Category   Category          `json:"category"`
	Status     string            `json:"status"`
	SkipReason string            `json:"skip_reason,omitempty"`
	Error      string            `json:"error,omitempty"`
	DurationMS int64             `json:"duration_ms"`
	Turns      []TurnResult      `json:"turns"`
	Assertions []AssertionResult `json:"assertions,omitempty"`
}

// TurnResult 是场景内单轮的运行结果。
type TurnResult struct {
	User        string            `json:"user"`
	Reply       string            `json:"reply"`
	HandleError string            `json:"handle_error,omitempty"`
	HasTrace    bool              `json:"has_trace"`
	ToolCalls   []ToolCallRecord  `json:"tool_calls"`
	TraceError  string            `json:"trace_error"`
	Assertions  []AssertionResult `json:"assertions,omitempty"`
}

// Failed 判断场景是否失败：存在场景级错误或任一失败断言。
func (r ScenarioResult) Failed() bool {
	return r.Error != "" || r.FirstFailedAssertion() != nil
}

// FirstFailedAssertion 返回该场景首条失败断言（先轮级后场景级）；全部通过返回 nil。
func (r ScenarioResult) FirstFailedAssertion() *AssertionResult {
	for i := range r.Turns {
		for j := range r.Turns[i].Assertions {
			if !r.Turns[i].Assertions[j].Passed {
				a := r.Turns[i].Assertions[j]
				return &a
			}
		}
	}
	for i := range r.Assertions {
		if !r.Assertions[i].Passed {
			a := r.Assertions[i]
			return &a
		}
	}
	return nil
}

// ReportPaths 是 WriteReport 写出的文件路径。
type ReportPaths struct {
	JSON     string
	Markdown string
}

// ReportBaseName 返回报告文件名（不含扩展名）：<UTC yyyymmddTHHMMSSZ>-<mode>。
func ReportBaseName(report Report) (string, error) {
	if !report.Mode.Valid() {
		return "", fmt.Errorf("eval: invalid report mode %q", report.Mode)
	}
	t, err := time.Parse(time.RFC3339, report.RunAt)
	if err != nil {
		return "", fmt.Errorf("eval: invalid report run_at %q: %w", report.RunAt, err)
	}
	return t.UTC().Format(reportFileNameLayout) + "-" + string(report.Mode), nil
}

// WriteReport 在 outDir 下写出同名 .json 与 .md 报告。
func WriteReport(outDir string, report Report) (ReportPaths, error) {
	if report.SchemaVersion != SchemaVersion {
		return ReportPaths{}, fmt.Errorf("eval: unsupported report schema_version %d (want %d)",
			report.SchemaVersion, SchemaVersion)
	}
	baseName, err := ReportBaseName(report)
	if err != nil {
		return ReportPaths{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ReportPaths{}, fmt.Errorf("eval: create report dir: %w", err)
	}
	jsonPath := filepath.Join(outDir, baseName+".json")
	mdPath := filepath.Join(outDir, baseName+".md")

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return ReportPaths{}, fmt.Errorf("eval: encode report: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(jsonPath, encoded, 0o644); err != nil {
		return ReportPaths{}, fmt.Errorf("eval: write json report: %w", err)
	}
	if err := os.WriteFile(mdPath, []byte(FormatMarkdown(report)), 0o644); err != nil {
		return ReportPaths{}, fmt.Errorf("eval: write markdown report: %w", err)
	}
	return ReportPaths{JSON: jsonPath, Markdown: mdPath}, nil
}

// ReadReport 读取并校验一份 JSON 报告。
func ReadReport(path string) (Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Report{}, fmt.Errorf("eval: read report %s: %w", path, err)
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return Report{}, fmt.Errorf("eval: decode report %s: %w", path, err)
	}
	if report.SchemaVersion != SchemaVersion {
		return Report{}, fmt.Errorf("eval: report %s has unsupported schema_version %d (want %d)",
			path, report.SchemaVersion, SchemaVersion)
	}
	return report, nil
}

// FormatMarkdown 渲染报告的人工速览 Markdown：元数据、汇总表、场景结果与失败断言明细。
func FormatMarkdown(report Report) string {
	var b strings.Builder
	b.WriteString("# Agent 评估报告\n\n")
	fmt.Fprintf(&b, "- 运行时间：%s\n", report.RunAt)
	fmt.Fprintf(&b, "- 模式：%s\n", report.Mode)
	fmt.Fprintf(&b, "- 模型：%s\n", orDash(report.Model))
	fmt.Fprintf(&b, "- Prompt 指纹：%s\n", orDash(report.PromptFingerprint))
	b.WriteString("\n## 汇总\n\n")
	b.WriteString("| 场景总数 | 通过 | 失败 | 跳过 | 耗时(ms) |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d | %d |\n",
		report.Summary.Total, report.Summary.Passed, report.Summary.Failed,
		report.Summary.Skipped, report.Summary.DurationMS)

	b.WriteString("\n## 场景结果\n\n")
	b.WriteString("| 场景 | 标题 | 分类 | 状态 | 耗时(ms) | 失败断言 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, sc := range report.Scenarios {
		status := sc.Status
		if sc.Status == StatusSkipped && sc.SkipReason != "" {
			status += "（" + sc.SkipReason + "）"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %d | %d |\n",
			sc.ID, mdCell(sc.Title), sc.Category, mdCell(status), sc.DurationMS, failedAssertionCount(sc))
	}

	b.WriteString("\n## 失败断言明细\n\n")
	hasFailureDetail := false
	for _, sc := range report.Scenarios {
		if sc.Status != StatusFailed {
			continue
		}
		var lines []string
		if sc.Error != "" {
			lines = append(lines, "- 场景错误："+sc.Error)
		}
		for turnIdx, turn := range sc.Turns {
			for _, a := range turn.Assertions {
				if !a.Passed {
					lines = append(lines, fmt.Sprintf("- 第 %d 轮（%s）：%s", turnIdx+1, mdCell(turn.User), formatAssertion(a)))
				}
			}
		}
		for _, a := range sc.Assertions {
			if !a.Passed {
				lines = append(lines, "- 终态断言："+formatAssertion(a))
			}
		}
		if len(lines) == 0 {
			lines = append(lines, "- （无失败断言明细）")
		}
		hasFailureDetail = true
		fmt.Fprintf(&b, "### `%s` %s\n\n", sc.ID, sc.Title)
		for _, line := range lines {
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	if !hasFailureDetail {
		b.WriteString("无失败断言。\n")
	}
	return b.String()
}

func failedAssertionCount(sc ScenarioResult) int {
	count := 0
	for _, turn := range sc.Turns {
		for _, a := range turn.Assertions {
			if !a.Passed {
				count++
			}
		}
	}
	for _, a := range sc.Assertions {
		if !a.Passed {
			count++
		}
	}
	return count
}

func formatAssertion(a AssertionResult) string {
	kind := a.Kind
	if a.Target != "" {
		kind += "[" + a.Target + "]"
	}
	return fmt.Sprintf("%s 期望 %q 实际 %q", kind, a.Expected, a.Actual)
}

func orDash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func mdCell(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "|", "\\|")
	return value
}
