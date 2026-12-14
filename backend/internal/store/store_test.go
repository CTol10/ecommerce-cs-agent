package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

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
