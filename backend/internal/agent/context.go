package agent

import (
	"strings"
	"unicode/utf8"

	"ecommerce-cs-agent/backend/internal/store"
)

// 上下文窗口阈值：最近 20 条消息且累计 ≤ 8000 字符，取更严者。
const (
	maxWindowMessages    = 20
	maxWindowChars       = 8000
	maxProtectedMessages = 5
)

// contextBudget 描述送入模型的历史窗口预算。
type contextBudget struct {
	MaxMessages int
	MaxChars    int
}

// defaultContextBudget 是生产使用的窗口预算。
var defaultContextBudget = contextBudget{MaxMessages: maxWindowMessages, MaxChars: maxWindowChars}

// contextFacts 是从全量历史确定性抽取、用于补偿截断的事实块。
type contextFacts struct {
	Orders     []string
	LastIntent Intent
	Truncated  int
}

// windowMessages 返回送入模型的历史窗口：保留最近消息，条数与字符预算取更严者，
// 并把窗口头部对齐到 customer 消息（按轮次整对）。最新一条消息始终保留，
// 即使它单独超出字符预算（否则模型将收不到顾客本轮问题）。
func windowMessages(history []store.Message, budget contextBudget) []store.Message {
	if len(history) == 0 {
		return nil
	}

	start := len(history) - 1
	chars := utf8.RuneCountInString(history[start].Content)
	count := 1
	for i := start - 1; i >= 0; i-- {
		next := chars + utf8.RuneCountInString(history[i].Content)
		if count+1 > budget.MaxMessages || next > budget.MaxChars {
			break
		}
		chars = next
		count++
		start = i
	}

	// 裁剪后若以 agent 消息开头，继续丢弃直到 customer 消息，保证窗口按轮次整对；
	// 只剩一条时保留它，避免历史以 agent 消息收尾时把窗口裁空。
	for start < len(history)-1 && history[start].Role != store.RoleCustomer {
		start++
	}
	return history[start:]
}

// buildContext 计算本轮送入模型的历史窗口，并把被截断但提及聚焦/候选订单的消息
// 按原顺序插回（上限 maxProtectedMessages 条，且不突破字符预算）。返回窗口与被截断条数。
// 保护带可能插回更早的 agent 消息，因此合并后首条不保证是 customer 消息；
// 窗口主体仍按轮次整对。history 来自 ListMessages，消息 ID 唯一，合并依赖 ID。
func buildContext(history []store.Message, target store.ConversationTarget) ([]store.Message, int) {
	window := windowMessages(history, defaultContextBudget)
	if len(window) == len(history) {
		return window, 0
	}

	// 保护带与窗口共享字符预算；预算放不下时宁可不保留，避免击穿模型上下文上限。
	candidates := protectByTarget(history[:len(history)-len(window)], target)
	remaining := defaultContextBudget.MaxChars - totalRunes(window)
	protected := make([]store.Message, 0, maxProtectedMessages)
	for i := len(candidates) - 1; i >= 0 && len(protected) < maxProtectedMessages; i-- {
		chars := utf8.RuneCountInString(candidates[i].Content)
		if chars > remaining {
			continue
		}
		remaining -= chars
		protected = append(protected, candidates[i])
	}
	if len(protected) == 0 {
		return window, len(history) - len(window)
	}
	for i, j := 0, len(protected)-1; i < j; i, j = i+1, j-1 {
		protected[i], protected[j] = protected[j], protected[i]
	}

	keep := make(map[int64]bool, len(window)+len(protected))
	for _, m := range window {
		keep[m.ID] = true
	}
	for _, m := range protected {
		keep[m.ID] = true
	}
	merged := make([]store.Message, 0, len(keep))
	for _, m := range history {
		if keep[m.ID] {
			merged = append(merged, m)
		}
	}
	return merged, len(history) - len(merged)
}

// totalRunes 返回消息内容的字符总数（与窗口预算同口径）。
func totalRunes(messages []store.Message) int {
	total := 0
	for _, m := range messages {
		total += utf8.RuneCountInString(m.Content)
	}
	return total
}

// protectByTarget 从被截断的消息中挑出提及当前聚焦订单或待确认候选订单的消息
// （大小写不敏感），由新到旧最多 maxProtectedMessages 条，按时间正序返回。
func protectByTarget(messages []store.Message, target store.ConversationTarget) []store.Message {
	if target.OrderNo == "" && target.PendingOrderNo == "" {
		return nil
	}
	protected := make([]store.Message, 0, maxProtectedMessages)
	for i := len(messages) - 1; i >= 0 && len(protected) < maxProtectedMessages; i-- {
		if mentionsTarget(messages[i].Content, target) {
			protected = append(protected, messages[i])
		}
	}
	for i, j := 0, len(protected)-1; i < j; i, j = i+1, j-1 {
		protected[i], protected[j] = protected[j], protected[i]
	}
	return protected
}

// mentionsTarget 报告文本是否提及聚焦订单或候选订单号。
// 与事实块共用 orderNoPattern 做整号比对，避免 ORD-1001 命中 ORD-10010。
func mentionsTarget(content string, target store.ConversationTarget) bool {
	orderNo := strings.ToUpper(strings.TrimSpace(target.OrderNo))
	pendingOrderNo := strings.ToUpper(strings.TrimSpace(target.PendingOrderNo))
	for _, mentioned := range orderNoPattern.FindAllString(content, -1) {
		mentioned = strings.ToUpper(mentioned)
		if (orderNo != "" && mentioned == orderNo) || (pendingOrderNo != "" && mentioned == pendingOrderNo) {
			return true
		}
	}
	return false
}

// extractFacts 从全量历史（含被截断部分）抽取事实块：出现过的订单号
// （大写去重、保持首次出现顺序）、最近顾客意图与被截断条数。
func extractFacts(history []store.Message, truncated int) contextFacts {
	facts := contextFacts{LastIntent: IntentChat, Truncated: truncated}
	seen := make(map[string]bool)
	lastCustomerText := ""
	for _, m := range history {
		for _, raw := range orderNoPattern.FindAllString(m.Content, -1) {
			orderNo := strings.ToUpper(raw)
			if !seen[orderNo] {
				seen[orderNo] = true
				facts.Orders = append(facts.Orders, orderNo)
			}
		}
		if m.Role == store.RoleCustomer {
			lastCustomerText = m.Content
		}
	}
	if lastCustomerText != "" {
		facts.LastIntent = ClassifyIntent(lastCustomerText)
	}
	return facts
}
