package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"ecommerce-cs-agent/backend/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func mustOrder(t *testing.T, st *Store, orderNo string) domain.Order {
	t.Helper()
	o, err := st.GetOrderByNo(context.Background(), orderNo)
	if err != nil {
		t.Fatalf("get order %s: %v", orderNo, err)
	}
	return o
}

func countRows(t *testing.T, st *Store, table string) int {
	t.Helper()
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestOpenSeedsIdempotently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	first := map[string]int{
		"customers": countRows(t, st, "customers"),
		"products":  countRows(t, st, "products"),
		"orders":    countRows(t, st, "orders"),
	}
	_ = st.Close()

	if first["customers"] < 3 || first["products"] < 5 || first["orders"] < 5 {
		t.Fatalf("seed too small: %+v", first)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer func() { _ = st2.Close() }()

	for table, want := range first {
		if got := countRows(t, st2, table); got != want {
			t.Fatalf("table %s re-seeded on restart: got %d want %d", table, got, want)
		}
	}

	rows, err := st2.db.Query(`SELECT DISTINCT status FROM orders`)
	if err != nil {
		t.Fatalf("distinct statuses: %v", err)
	}
	defer func() { _ = rows.Close() }()
	seen := map[string]bool{}
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			t.Fatalf("scan status: %v", err)
		}
		seen[status] = true
	}
	for _, want := range []string{"pending", "paid", "shipped", "delivered", "completed", "refunded"} {
		if !seen[want] {
			t.Fatalf("seed missing order status %q (got %v)", want, seen)
		}
	}
}

func TestListCustomers(t *testing.T) {
	st := newTestStore(t)
	customers, err := st.ListCustomers(context.Background())
	if err != nil {
		t.Fatalf("list customers: %v", err)
	}
	if len(customers) < 3 {
		t.Fatalf("expected at least 3 customers, got %d", len(customers))
	}
	if customers[0].Name == "" || customers[0].Email == "" {
		t.Fatalf("customer missing fields: %+v", customers[0])
	}
}

func TestFindProducts(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	byID, err := st.FindProducts(ctx, "3")
	if err != nil || len(byID) != 1 || byID[0].SKU != "SKU-SN-003" {
		t.Fatalf("find by id: %+v err=%v", byID, err)
	}
	bySKU, err := st.FindProducts(ctx, "sku-jk-002")
	if err != nil || len(bySKU) != 1 || bySKU[0].Name != "轻量防风夹克" {
		t.Fatalf("find by sku: %+v err=%v", bySKU, err)
	}
	byName, err := st.FindProducts(ctx, "保温")
	if err != nil || len(byName) != 1 || byName[0].SKU != "SKU-CP-005" {
		t.Fatalf("find by name: %+v err=%v", byName, err)
	}
	all, err := st.FindProducts(ctx, "")
	if err != nil || len(all) < 5 {
		t.Fatalf("find all: %d err=%v", len(all), err)
	}

	// 非规范数字不应被当作 ID；LIKE 通配符按字面匹配。
	if got, err := st.FindProducts(ctx, "001"); err != nil || len(got) != 0 {
		t.Fatalf("expected no match for 001, got %+v err=%v", got, err)
	}
	if got, err := st.FindProducts(ctx, "%"); err != nil || len(got) != 0 {
		t.Fatalf("expected no match for %%, got %+v err=%v", got, err)
	}
}

func TestOrderLookup(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// 订单号查询忽略大小写与首尾空白。
	o, err := st.GetOrderByNo(ctx, "  ord-1001 ")
	if err != nil {
		t.Fatalf("case-insensitive order lookup: %v", err)
	}
	if o.Status != domain.OrderPaid {
		t.Fatalf("expected ORD-1001 paid, got %q", o.Status)
	}
	if o.CustomerID != 1 || o.TotalCents != 9900 {
		t.Fatalf("unexpected order fields: %+v", o)
	}

	items, err := st.ListOrderItems(ctx, o.ID)
	if err != nil || len(items) != 1 || items[0].ProductID != 1 {
		t.Fatalf("order items: %+v err=%v", items, err)
	}

	orders, err := st.ListOrdersByCustomer(ctx, 1)
	if err != nil || len(orders) != 2 {
		t.Fatalf("customer orders: %d err=%v", len(orders), err)
	}

	if _, err := st.GetOrderByNo(ctx, "ORD-NOPE"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := st.GetOrder(ctx, 99999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestEmptyListsAreNotNil(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	convs, err := st.ListConversations(ctx)
	if err != nil || convs == nil || len(convs) != 0 {
		t.Fatalf("expected empty non-nil conversations, got %+v err=%v", convs, err)
	}
	refunds, err := st.ListRefunds(ctx)
	if err != nil || refunds == nil || len(refunds) != 0 {
		t.Fatalf("expected empty non-nil refunds, got %+v err=%v", refunds, err)
	}
	msgs, err := st.ListMessages(ctx, 1)
	if err != nil || msgs == nil || len(msgs) != 0 {
		t.Fatalf("expected empty non-nil messages, got %+v err=%v", msgs, err)
	}
}

func TestConversationAndMessages(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	conv, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if conv.ID == 0 || conv.Status != "open" {
		t.Fatalf("unexpected conversation: %+v", conv)
	}

	if _, err := st.AddMessage(ctx, conv.ID, RoleCustomer, "我的订单到哪了？"); err != nil {
		t.Fatalf("add customer message: %v", err)
	}
	if _, err := st.AddMessage(ctx, conv.ID, RoleAgent, "正在为您查询。"); err != nil {
		t.Fatalf("add agent message: %v", err)
	}
	msgs, err := st.ListMessages(ctx, conv.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != RoleCustomer || msgs[1].Role != RoleAgent {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
	if msgs[0].CreatedAt.IsZero() {
		t.Fatal("expected message timestamp")
	}

	if _, err := st.AddMessage(ctx, conv.ID, "narrator", "x"); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("expected ErrInvalidMessage for role, got %v", err)
	}
	if _, err := st.AddMessage(ctx, conv.ID, RoleCustomer, "   "); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("expected ErrInvalidMessage for empty content, got %v", err)
	}
	if _, err := st.AddMessage(ctx, 99999, RoleCustomer, "hi"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing conversation, got %v", err)
	}

	list, err := st.ListConversations(ctx)
	if err != nil || len(list) != 1 || list[0].CustomerName != "张小满" {
		t.Fatalf("list conversations: %+v err=%v", list, err)
	}
}

func TestCreateRefundIsIdempotent(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	order := mustOrder(t, st, "ORD-1001")

	refund, created, err := st.CreateRefund(ctx, order.ID, domain.ReasonProductIssue)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	if !created || refund.Status != domain.RefundPendingApproval || refund.ID == 0 {
		t.Fatalf("unexpected refund: %+v created=%v", refund, created)
	}

	again, created, err := st.CreateRefund(ctx, order.ID, domain.ReasonOther)
	if err != nil {
		t.Fatalf("repeat refund: %v", err)
	}
	if created {
		t.Fatal("expected idempotent repeat not to create a new refund")
	}
	if again.ID != refund.ID || again.Reason != refund.Reason {
		t.Fatalf("expected existing refund returned, got %+v", again)
	}

	var pending int
	if err := st.db.QueryRow(
		`SELECT COUNT(*) FROM refunds WHERE order_id = ? AND status = 'pending_approval'`, order.ID,
	).Scan(&pending); err != nil {
		t.Fatalf("count pending: %v", err)
	}
	if pending != 1 {
		t.Fatalf("expected exactly 1 pending refund, got %d", pending)
	}
}

func TestCreateRefundRejectsNonPaidOrder(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	shipped := mustOrder(t, st, "ORD-1002")

	if _, _, err := st.CreateRefund(ctx, shipped.ID, domain.ReasonOther); !errors.Is(err, domain.ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable, got %v", err)
	}
	if _, _, err := st.CreateRefund(ctx, 99999, domain.ReasonOther); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCreateRefundRequiresReason(t *testing.T) {
	st := newTestStore(t)
	order := mustOrder(t, st, "ORD-1001")
	if _, _, err := st.CreateRefund(context.Background(), order.ID, " "); !errors.Is(err, domain.ErrReasonRequired) {
		t.Fatalf("expected ErrReasonRequired, got %v", err)
	}
}

func TestApproveRefundUpdatesOrderAndRefund(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	order := mustOrder(t, st, "ORD-1001")

	refund, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonNoLongerWanted)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}

	approved, err := st.ApproveRefund(ctx, refund.ID, "agent-01")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != domain.RefundApproved || approved.DecidedBy != "agent-01" {
		t.Fatalf("unexpected approved refund: %+v", approved)
	}

	updated, err := st.GetOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if updated.Status != domain.OrderRefunded {
		t.Fatalf("expected order refunded, got %q", updated.Status)
	}

	views, err := st.ListRefunds(ctx)
	if err != nil || len(views) != 1 {
		t.Fatalf("list refunds: %+v err=%v", views, err)
	}
	if views[0].OrderNo != "ORD-1001" || views[0].CustomerName != "张小满" || views[0].DecidedAt == nil {
		t.Fatalf("unexpected refund view: %+v", views[0])
	}
}

func TestApproveTwiceFails(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	order := mustOrder(t, st, "ORD-2002")
	refund, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonProductIssue)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	if _, err := st.ApproveRefund(ctx, refund.ID, "agent-01"); err != nil {
		t.Fatalf("first approve: %v", err)
	}
	if _, err := st.ApproveRefund(ctx, refund.ID, "agent-01"); !errors.Is(err, domain.ErrRefundNotPending) {
		t.Fatalf("expected ErrRefundNotPending, got %v", err)
	}
}

func TestRejectRefundKeepsOrderPaid(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	order := mustOrder(t, st, "ORD-2002")
	refund, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonWrongItem)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}

	rejected, err := st.RejectRefund(ctx, refund.ID, "agent-02", "理由不充分")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != domain.RefundRejected || rejected.RejectReason != "理由不充分" {
		t.Fatalf("unexpected rejected refund: %+v", rejected)
	}

	unchanged, err := st.GetOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if unchanged.Status != domain.OrderPaid {
		t.Fatalf("expected order still paid, got %q", unchanged.Status)
	}
}

func TestRefundCanBeRecreatedAfterRejection(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	order := mustOrder(t, st, "ORD-1001")

	first, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonProductIssue)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	if _, err := st.RejectRefund(ctx, first.ID, "agent-02", "不满足条件"); err != nil {
		t.Fatalf("reject: %v", err)
	}

	second, created, err := st.CreateRefund(ctx, order.ID, domain.ReasonOther)
	if err != nil {
		t.Fatalf("recreate refund: %v", err)
	}
	if !created || second.ID == first.ID {
		t.Fatalf("expected a new refund after rejection, got %+v created=%v", second, created)
	}
}

func TestApproveRefundMissingID(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.ApproveRefund(context.Background(), 99999, "agent-01"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGetLatestConversation(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.GetLatestConversation(ctx, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound without conversations, got %v", err)
	}

	first, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create first conversation: %v", err)
	}
	if _, err := st.CreateConversation(ctx, 2); err != nil {
		t.Fatalf("create other customer conversation: %v", err)
	}
	latestForCustomer1, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create latest conversation: %v", err)
	}

	got, err := st.GetLatestConversation(ctx, 1)
	if err != nil {
		t.Fatalf("get latest conversation: %v", err)
	}
	if got.ID != latestForCustomer1.ID || got.ID == first.ID {
		t.Fatalf("expected latest conversation %d, got %+v", latestForCustomer1.ID, got)
	}
	if got.CustomerID != 1 || got.CustomerName != "张小满" || got.Status != "open" {
		t.Fatalf("unexpected latest conversation fields: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("expected created_at to round-trip")
	}

	if _, err := st.GetLatestConversation(ctx, 99999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown customer, got %v", err)
	}
}

func TestAgentTraceRoundTrip(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	conv, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	customerMsg, err := st.AddMessage(ctx, conv.ID, RoleCustomer, "我要退款 ORD-1001")
	if err != nil {
		t.Fatalf("add customer message: %v", err)
	}
	replyMsg, err := st.AddMessage(ctx, conv.ID, RoleAgent, "已为您提交退款申请。")
	if err != nil {
		t.Fatalf("add agent message: %v", err)
	}

	started := time.Now().UTC().Add(-1500 * time.Millisecond).Truncate(time.Microsecond)
	ended := time.Now().UTC().Truncate(time.Microsecond)
	id, err := st.CreateTrace(ctx, AgentTrace{
		TraceID:           "0123456789abcdef0123456789abcdef",
		ConversationID:    conv.ID,
		CustomerMessageID: customerMsg.ID,
		PromptFingerprint: "fedcba9876543210",
		Model:             "mock",
		ReplyMessageID:    sql.NullInt64{Int64: replyMsg.ID, Valid: true},
		StartedAt:         started,
		EndedAt:           ended,
		DurationMS:        1500,
	})
	if err != nil {
		t.Fatalf("create trace: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero trace id")
	}

	steps := []AgentTraceStep{
		{TraceID: id, StepNo: 1, ToolName: "query_order", ToolArgs: `{"order_no":"ORD-1001"}`,
			ToolResult: `{"order":{"order_no":"ORD-1001"}}`, DurationMS: 3},
		{TraceID: id, StepNo: 2, ToolName: "create_refund", ToolArgs: `{"order_no":"ORD-1001","reason":"不想要"}`,
			ToolResult: `{"created":true}`, DurationMS: 5},
	}
	for _, step := range steps {
		if err := st.AddTraceStep(ctx, step); err != nil {
			t.Fatalf("add trace step %d: %v", step.StepNo, err)
		}
	}

	traces, err := st.ListTracesByConversation(ctx, conv.ID)
	if err != nil {
		t.Fatalf("list traces: %v", err)
	}
	if len(traces) != 1 {
		t.Fatalf("expected 1 trace, got %d", len(traces))
	}
	got := traces[0]
	if got.ID != id || got.TraceID != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected trace identity: %+v", got)
	}
	if got.ConversationID != conv.ID || got.CustomerMessageID != customerMsg.ID {
		t.Fatalf("unexpected trace refs: %+v", got)
	}
	if got.PromptFingerprint != "fedcba9876543210" || got.Model != "mock" || got.Error != "" {
		t.Fatalf("unexpected trace fields: %+v", got)
	}
	if !got.ReplyMessageID.Valid || got.ReplyMessageID.Int64 != replyMsg.ID {
		t.Fatalf("unexpected reply message id: %+v", got.ReplyMessageID)
	}
	if got.DurationMS != 1500 || !got.StartedAt.Equal(started) || !got.EndedAt.Equal(ended) {
		t.Fatalf("unexpected trace timing: %+v", got)
	}

	gotSteps, err := st.ListTraceSteps(ctx, id)
	if err != nil {
		t.Fatalf("list trace steps: %v", err)
	}
	if len(gotSteps) != len(steps) {
		t.Fatalf("expected %d steps, got %d", len(steps), len(gotSteps))
	}
	for i, want := range steps {
		step := gotSteps[i]
		if step.TraceID != id || step.StepNo != want.StepNo || step.ToolName != want.ToolName ||
			step.ToolArgs != want.ToolArgs || step.ToolResult != want.ToolResult || step.DurationMS != want.DurationMS {
			t.Fatalf("step %d mismatch: got %+v want %+v", i, step, want)
		}
	}
}

func TestAgentTraceAllowsMissingReplyAndEnforcesForeignKey(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	conv, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	customerMsg, err := st.AddMessage(ctx, conv.ID, RoleCustomer, "你好")
	if err != nil {
		t.Fatalf("add customer message: %v", err)
	}
	now := time.Now().UTC()
	id, err := st.CreateTrace(ctx, AgentTrace{
		TraceID:           "trace-without-reply",
		ConversationID:    conv.ID,
		CustomerMessageID: customerMsg.ID,
		Model:             "mock",
		Error:             "agent: no reply produced",
		StartedAt:         now,
		EndedAt:           now,
	})
	if err != nil {
		t.Fatalf("create trace without reply: %v", err)
	}
	traces, err := st.ListTracesByConversation(ctx, conv.ID)
	if err != nil || len(traces) != 1 {
		t.Fatalf("list traces: %+v err=%v", traces, err)
	}
	if traces[0].ReplyMessageID.Valid {
		t.Fatalf("expected null reply message id, got %+v", traces[0].ReplyMessageID)
	}
	if traces[0].Error != "agent: no reply produced" {
		t.Fatalf("expected error recorded, got %q", traces[0].Error)
	}
	if steps, err := st.ListTraceSteps(ctx, id); err != nil || len(steps) != 0 {
		t.Fatalf("expected no steps, got %+v err=%v", steps, err)
	}

	// 外键约束：指向不存在的 trace 的 step 必须被拒绝。
	if err := st.AddTraceStep(ctx, AgentTraceStep{TraceID: 99999, StepNo: 1, ToolName: "query_order",
		ToolArgs: "{}", ToolResult: "{}"}); err == nil {
		t.Fatal("expected foreign key violation for unknown trace id")
	}
}

func TestConversationTargetRoundTrip(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	conv, err := st.CreateConversation(ctx, 1)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}

	got, err := st.GetConversationTarget(ctx, conv.ID)
	if err != nil {
		t.Fatalf("get empty target: %v", err)
	}
	if got.OrderNo != "" || got.PendingOrderNo != "" {
		t.Fatalf("expected empty target, got %+v", got)
	}

	if err := st.SaveConversationTarget(ctx, conv.ID, "ORD-1002", ""); err != nil {
		t.Fatalf("save target: %v", err)
	}
	got, err = st.GetConversationTarget(ctx, conv.ID)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	if got.OrderNo != "ORD-1002" || got.PendingOrderNo != "" {
		t.Fatalf("unexpected target: %+v", got)
	}

	if err := st.SaveConversationTarget(ctx, conv.ID, "ORD-1002", "ORD-1001"); err != nil {
		t.Fatalf("save pending target: %v", err)
	}
	got, err = st.GetConversationTarget(ctx, conv.ID)
	if err != nil {
		t.Fatalf("get pending target: %v", err)
	}
	if got.OrderNo != "ORD-1002" || got.PendingOrderNo != "ORD-1001" {
		t.Fatalf("unexpected pending target: %+v", got)
	}

	// UPSERT：同一会话只有一行，切换后 pending 清空。
	if err := st.SaveConversationTarget(ctx, conv.ID, "ORD-1001", ""); err != nil {
		t.Fatalf("switch target: %v", err)
	}
	got, err = st.GetConversationTarget(ctx, conv.ID)
	if err != nil {
		t.Fatalf("get switched target: %v", err)
	}
	if got.OrderNo != "ORD-1001" || got.PendingOrderNo != "" {
		t.Fatalf("unexpected switched target: %+v", got)
	}

	var rows int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM conversation_targets WHERE conversation_id = ?`, conv.ID).Scan(&rows); err != nil {
		t.Fatalf("count targets: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 target row, got %d", rows)
	}
}
