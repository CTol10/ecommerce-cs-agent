package eval

import (
	"fmt"
	"strings"
)

// Compare 对比两份评估报告（base → head），输出 Markdown 差异：
// 元数据差异、回归/修复/新增/移除/跳过变化，以及回归与修复的首条失败断言摘要。
func Compare(base, head Report) (string, error) {
	if base.SchemaVersion != SchemaVersion {
		return "", fmt.Errorf("eval: compare: base schema_version %d is unsupported (want %d)",
			base.SchemaVersion, SchemaVersion)
	}
	if head.SchemaVersion != SchemaVersion {
		return "", fmt.Errorf("eval: compare: head schema_version %d is unsupported (want %d)",
			head.SchemaVersion, SchemaVersion)
	}

	var b strings.Builder
	b.WriteString("# Agent 评估对比\n\n")

	b.WriteString("## 元数据差异\n\n")
	metaChanges := 0
	if base.Mode != head.Mode {
		fmt.Fprintf(&b, "- 模式：%s → %s\n", base.Mode, head.Mode)
		metaChanges++
	}
	if base.Model != head.Model {
		fmt.Fprintf(&b, "- 模型：%s → %s\n", orDash(base.Model), orDash(head.Model))
		metaChanges++
	}
	if base.PromptFingerprint != head.PromptFingerprint {
		fmt.Fprintf(&b, "- Prompt 指纹：%s → %s\n", orDash(base.PromptFingerprint), orDash(head.PromptFingerprint))
		metaChanges++
	}
	if metaChanges == 0 {
		b.WriteString("无变化。\n")
	}
	b.WriteString("\n")

	b.WriteString("## 场景变化\n\n")
	baseByID := make(map[string]ScenarioResult, len(base.Scenarios))
	for _, sc := range base.Scenarios {
		baseByID[sc.ID] = sc
	}
	headByID := make(map[string]ScenarioResult, len(head.Scenarios))
	for _, sc := range head.Scenarios {
		headByID[sc.ID] = sc
	}

	var regressions, fixes, added, removed, skipped, others []string
	for _, h := range head.Scenarios {
		old, ok := baseByID[h.ID]
		if !ok {
			detail := string(h.Status)
			if h.Status == StatusSkipped && h.SkipReason != "" {
				detail += "（跳过原因：" + h.SkipReason + "）"
			}
			added = append(added, scenarioLine(h.ID, h.Title, detail))
			continue
		}
		if old.Status == h.Status {
			if old.Status == StatusSkipped && old.SkipReason != h.SkipReason {
				skipped = append(skipped, scenarioLine(h.ID, h.Title,
					fmt.Sprintf("跳过原因变化：%s → %s", orDash(old.SkipReason), orDash(h.SkipReason))))
			}
			continue
		}
		switch {
		case old.Status == StatusPassed && h.Status == StatusFailed:
			regressions = append(regressions, scenarioLine(h.ID, h.Title, failedSummary(h)))
		case old.Status == StatusFailed && h.Status == StatusPassed:
			fixes = append(fixes, scenarioLine(h.ID, h.Title, failedSummary(old)))
		case old.Status == StatusSkipped || h.Status == StatusSkipped:
			detail := fmt.Sprintf("%s → %s", old.Status, h.Status)
			reason := old.SkipReason
			if reason == "" {
				reason = h.SkipReason
			}
			if reason != "" {
				detail += "（跳过原因：" + reason + "）"
			}
			skipped = append(skipped, scenarioLine(h.ID, h.Title, detail))
		default:
			others = append(others, scenarioLine(h.ID, h.Title, fmt.Sprintf("%s → %s", old.Status, h.Status)))
		}
	}
	for _, old := range base.Scenarios {
		if _, ok := headByID[old.ID]; !ok {
			removed = append(removed, scenarioLine(old.ID, old.Title, string(old.Status)))
		}
	}

	if len(regressions)+len(fixes)+len(added)+len(removed)+len(skipped)+len(others) == 0 {
		b.WriteString("无变化。\n")
		return b.String(), nil
	}
	writeSection := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "### %s（%d）\n\n", title, len(lines))
		for _, line := range lines {
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	writeSection("回归（passed → failed）", regressions)
	writeSection("修复（failed → passed）", fixes)
	writeSection("新增场景", added)
	writeSection("移除场景", removed)
	writeSection("跳过变化", skipped)
	writeSection("其他状态变化", others)
	return b.String(), nil
}

func failedSummary(sc ScenarioResult) string {
	if a := sc.FirstFailedAssertion(); a != nil {
		return formatAssertion(*a)
	}
	return "（无失败断言明细）"
}

func scenarioLine(id, title, detail string) string {
	return fmt.Sprintf("- `%s`（%s）：%s", id, orDash(title), detail)
}
