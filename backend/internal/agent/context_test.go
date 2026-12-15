package agent

import (
	"strings"
	"testing"
	"unicode/utf8"

	"ecommerce-cs-agent/backend/internal/store"
)

func message(id int64, role store.MessageRole, content string) store.Message {
	return store.Message{ID: id, Role: role, Content: content}
}

func TestWindowMessagesKeepsRecentTurnPairs(t *testing.T) {
	history := make([]store.Message, 0, 30)
	for i := 0; i < 15; i++ {
		history = append(history,
			message(int64(2*i+1), store.RoleCustomer, "顾客消息"),
			message(int64(2*i+2), store.RoleAgent, "客服回复"),
		)
	}

	window := windowMessages(history, defaultContextBudget)
	if len(window) > maxWindowMessages {
		t.Fatalf("window has %d messages, budget is %d", len(window), maxWindowMessages)
	}
	if window[0].Role != store.RoleCustomer {
		t.Fatalf("window should start with a customer message, got %q", window[0].Role)
	}
	if window[len(window)-1].ID != history[len(history)-1].ID {
		t.Fatal("window should end with the latest message")
	}
	if len(window) < maxWindowMessages-1 {
		t.Fatalf("expected window to use the budget, got %d messages", len(window))
	}
}

func TestWindowMessagesRespectsCharBudget(t *testing.T) {
	body := strings.Repeat("字", 3000)
	history := []store.Message{
		message(1, store.RoleCustomer, body),
		message(2, store.RoleAgent, body),
		message(3, store.RoleCustomer, body),
	}

	window := windowMessages(history, defaultContextBudget)
	total := 0
	for _, m := range window {
		total += utf8.RuneCountInString(m.Content)
	}
	if total > maxWindowChars {
		t.Fatalf("window has %d chars, budget is %d", total, maxWindowChars)
	}
	if len(window) != 1 || window[0].ID != 3 {
		t.Fatalf("expected only the latest message within char budget, got %+v", window)
	}
}

func TestWindowMessagesAlwaysKeepsLatestMessage(t *testing.T) {
	long := strings.Repeat("字", maxWindowChars+1000)
	history := []store.Message{
		message(1, store.RoleCustomer, "你好"),
		message(2, store.RoleCustomer, long),
	}

	window := windowMessages(history, defaultContextBudget)
	if len(window) != 1 || window[0].ID != 2 {
		t.Fatalf("expected the latest over-budget message to be kept, got %+v", window)
	}

	// 历史以 agent 消息收尾时（真实流程中不会出现），不能把窗口裁空。
	agentTail := []store.Message{
		message(1, store.RoleCustomer, "你好"),
		message(2, store.RoleAgent, long),
	}
	window = windowMessages(agentTail, defaultContextBudget)
	if len(window) != 1 || window[0].ID != 2 {
		t.Fatalf("expected the latest message to survive turn-pair trimming, got %+v", window)
	}
}

func TestWindowMessagesStartsAtCustomer(t *testing.T) {
	history := []store.Message{
		message(1, store.RoleAgent, "您好"),
		message(2, store.RoleCustomer, "查订单"),
		message(3, store.RoleAgent, "已支付"),
		message(4, store.RoleCustomer, "退款"),
		message(5, store.RoleAgent, "请说明理由"),
	}

	// 预算 3 条时尾部窗口为 [agent(3), customer(4), agent(5)]，需再丢弃开头的 agent。
	window := windowMessages(history, contextBudget{MaxMessages: 3, MaxChars: maxWindowChars})
	if len(window) != 2 || window[0].ID != 4 || window[1].ID != 5 {
		t.Fatalf("expected window to start at customer message 4, got %+v", window)
	}
}

func TestProtectByTargetSelectsMentionedMessages(t *testing.T) {
	dropped := []store.Message{
		message(1, store.RoleCustomer, "查一下 ord-1001"),
		message(2, store.RoleAgent, "ORD-1001 已支付"),
		message(3, store.RoleCustomer, "好的"),
	}

	protected := protectByTarget(dropped, store.ConversationTarget{OrderNo: "ORD-1001"})
	if len(protected) != 2 || protected[0].ID != 1 || protected[1].ID != 2 {
		t.Fatalf("expected both ORD-1001 messages in order, got %+v", protected)
	}

	// 待确认候选订单同样受保护，大小写不敏感。
	pending := protectByTarget(dropped, store.ConversationTarget{PendingOrderNo: "ord-1001"})
	if len(pending) != 2 {
		t.Fatalf("expected pending target mentions protected, got %+v", pending)
	}

	if got := protectByTarget(dropped, store.ConversationTarget{}); got != nil {
		t.Fatalf("expected no protection without a target, got %+v", got)
	}

	// 订单号必须整号匹配：ORD-10010 不算提及 ORD-1001。
	near := []store.Message{message(1, store.RoleCustomer, "ORD-10010 呢")}
	if got := protectByTarget(near, store.ConversationTarget{OrderNo: "ORD-1001"}); len(got) != 0 {
		t.Fatalf("expected ORD-10010 not to match ORD-1001, got %+v", got)
	}
}

func TestProtectByTargetCapsAtFive(t *testing.T) {
	dropped := make([]store.Message, 0, 8)
	for i := 0; i < 8; i++ {
		dropped = append(dropped, message(int64(i+1), store.RoleCustomer, "还是 ORD-1001 那单"))
	}

	protected := protectByTarget(dropped, store.ConversationTarget{OrderNo: "ORD-1001"})
	if len(protected) != maxProtectedMessages {
		t.Fatalf("expected cap of %d protected messages, got %d", maxProtectedMessages, len(protected))
	}
	// 保留离窗口最近的 5 条，并恢复时间正序。
	if protected[0].ID != 4 || protected[len(protected)-1].ID != 8 {
		t.Fatalf("expected the most recent 5 messages, got %+v", protected)
	}
}

func TestBuildContextProtectsTargetMentions(t *testing.T) {
	history := []store.Message{
		message(1, store.RoleCustomer, "我想退 ORD-1001"),
		message(2, store.RoleAgent, "好的，请说明退款理由"),
	}
	for i := 0; i < 30; i++ {
		role, content := store.RoleCustomer, "随便聊聊"
		if i%2 == 1 {
			role, content = store.RoleAgent, "好的好的"
		}
		history = append(history, message(int64(3+i), role, content))
	}
	history = append(history, message(100, store.RoleCustomer, "继续"))

	window, truncated := buildContext(history, store.ConversationTarget{OrderNo: "ORD-1001"})
	if truncated <= 0 || truncated != len(history)-len(window) {
		t.Fatalf("unexpected truncated count: %d (history %d, window %d)", truncated, len(history), len(window))
	}
	if len(window) > maxWindowMessages+maxProtectedMessages {
		t.Fatalf("window exceeds budget plus protection band: %d", len(window))
	}
	if window[0].ID != 1 {
		t.Fatalf("expected the early ORD-1001 message to be protected, got window head %+v", window[0])
	}
	if window[0].Role != store.RoleCustomer {
		t.Fatalf("window should still start with a customer message, got %q", window[0].Role)
	}
	if window[len(window)-1].ID != 100 {
		t.Fatal("window should end with the latest message")
	}
}

func TestWindowMessagesExactlyAtBudget(t *testing.T) {
	history := make([]store.Message, 0, maxWindowMessages)
	for i := 0; i < maxWindowMessages; i++ {
		role := store.RoleCustomer
		if i%2 == 1 {
			role = store.RoleAgent
		}
		history = append(history, message(int64(i+1), role, "消息"))
	}

	window, truncated := buildContext(history, store.ConversationTarget{})
	if truncated != 0 || len(window) != maxWindowMessages {
		t.Fatalf("expected full window without truncation, got %d/%d", len(window), truncated)
	}
	if window[0].Role != store.RoleCustomer {
		t.Fatalf("expected window to start with a customer message, got %q", window[0].Role)
	}
}

func TestBuildContextProtectionRespectsCharBudget(t *testing.T) {
	huge := strings.Repeat("字", maxWindowChars)
	history := []store.Message{
		message(1, store.RoleCustomer, "我想退 ORD-1001 "+huge),
	}
	for i := 0; i < maxWindowMessages; i++ {
		history = append(history, message(int64(2+i), store.RoleCustomer, "好的"))
	}

	window, truncated := buildContext(history, store.ConversationTarget{OrderNo: "ORD-1001"})
	if truncated != 1 {
		t.Fatalf("expected only the huge message truncated, got %d", truncated)
	}
	if total := totalRunes(window); total > maxWindowChars {
		t.Fatalf("protection band broke the char budget: %d chars", total)
	}
	for _, m := range window {
		if m.ID == 1 {
			t.Fatal("expected over-budget protected message to be dropped")
		}
	}
}

func TestBuildContextNoTruncationWithinBudget(t *testing.T) {
	history := []store.Message{
		message(1, store.RoleCustomer, "你好"),
		message(2, store.RoleAgent, "您好"),
	}
	window, truncated := buildContext(history, store.ConversationTarget{})
	if truncated != 0 || len(window) != 2 {
		t.Fatalf("expected the full history within budget, got %d/%d", len(window), truncated)
	}
}

func TestExtractFacts(t *testing.T) {
	history := []store.Message{
		message(1, store.RoleCustomer, "订单 ord-1001 到哪了"),
		message(2, store.RoleAgent, "ORD-1001 已支付"),
		message(3, store.RoleCustomer, "ORD-1001 也看看"),
		message(4, store.RoleCustomer, "我想退款 ORD-1002"),
	}

	facts := extractFacts(history, 12)
	if got := strings.Join(facts.Orders, ","); got != "ORD-1001,ORD-1002" {
		t.Fatalf("expected deduped uppercase order numbers, got %q", got)
	}
	if facts.LastIntent != IntentRefund {
		t.Fatalf("expected last intent refund, got %q", facts.LastIntent)
	}
	if facts.Truncated != 12 {
		t.Fatalf("expected truncated count 12, got %d", facts.Truncated)
	}

	// 没有顾客消息时兜底为 chat，且不产生订单号。
	empty := extractFacts([]store.Message{message(1, store.RoleAgent, "您好")}, 0)
	if empty.LastIntent != IntentChat || len(empty.Orders) != 0 || empty.Truncated != 0 {
		t.Fatalf("unexpected facts for empty history: %+v", empty)
	}
}

func TestContextFactsPromptBlock(t *testing.T) {
	facts := contextFacts{
		Orders:     []string{"ORD-1001", "ORD-1002"},
		LastIntent: IntentRefund,
		Truncated:  7,
	}
	block := facts.promptBlock()
	for _, want := range []string{"截断 7 条", "引导顾客重申", "ORD-1001", "ORD-1002", string(IntentRefund)} {
		if !strings.Contains(block, want) {
			t.Fatalf("facts block missing %q: %s", want, block)
		}
	}
}
