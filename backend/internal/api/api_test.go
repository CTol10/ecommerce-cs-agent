package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ecommerce-cs-agent/backend/internal/agent"
	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

func newTestAPI(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	handler := New(st, agent.NewService(st, agent.NewMockClient())).Router()
	return st, handler
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestHealthz(t *testing.T) {
	_, h := newTestAPI(t)
	rec := doJSON(t, h, http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("unexpected healthz: %d %q", rec.Code, rec.Body.String())
	}
}

func TestCustomers(t *testing.T) {
	_, h := newTestAPI(t)
	rec := doJSON(t, h, http.MethodGet, "/api/customers", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	payload := decode[struct {
		Customers []customerDTO `json:"customers"`
	}](t, rec)
	if len(payload.Customers) < 3 || payload.Customers[0].Name == "" {
		t.Fatalf("unexpected customers: %+v", payload.Customers)
	}
}

func TestCreateAndGetConversation(t *testing.T) {
	_, h := newTestAPI(t)

	rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 1})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", rec.Code, rec.Body.String())
	}
	created := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, rec)
	if created.Conversation.ID == 0 || created.Conversation.CustomerName != "张小满" {
		t.Fatalf("unexpected conversation: %+v", created.Conversation)
	}

	rec = doJSON(t, h, http.MethodGet, "/api/conversations", nil)
	list := decode[struct {
		Conversations []conversationDTO `json:"conversations"`
	}](t, rec)
	if len(list.Conversations) != 1 {
		t.Fatalf("expected 1 conversation, got %+v", list.Conversations)
	}

	rec = doJSON(t, h, http.MethodGet, "/api/conversations/"+itoa(created.Conversation.ID), nil)
	got := decode[struct {
		Conversation conversationDTO `json:"conversation"`
		Messages     []messageDTO    `json:"messages"`
	}](t, rec)
	if got.Conversation.ID != created.Conversation.ID || len(got.Messages) != 0 {
		t.Fatalf("unexpected conversation detail: %+v", got)
	}
}

func TestLatestConversation(t *testing.T) {
	_, h := newTestAPI(t)

	// 无会话 → 404
	rec := doJSON(t, h, http.MethodGet, "/api/conversations/latest?customer_id=1", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 without conversations, got %d: %s", rec.Code, rec.Body.String())
	}

	// 非法 customer_id → 400
	for _, path := range []string{
		"/api/conversations/latest",
		"/api/conversations/latest?customer_id=abc",
		"/api/conversations/latest?customer_id=0",
	} {
		if rec := doJSON(t, h, http.MethodGet, path, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %q, got %d", path, rec.Code)
		}
	}

	// 创建两个会话（另一个顾客一个），返回该顾客最新会话。
	created := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 1})
	first := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, created).Conversation
	doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 2})
	created = doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 1})
	latest := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, created).Conversation

	rec = doJSON(t, h, http.MethodGet, "/api/conversations/latest?customer_id=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("latest status %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, rec).Conversation
	if got.ID != latest.ID || got.ID == first.ID {
		t.Fatalf("expected latest conversation %d, got %+v", latest.ID, got)
	}
	if got.CustomerID != 1 || got.CustomerName != "张小满" {
		t.Fatalf("unexpected latest conversation: %+v", got)
	}
}

func TestCreateConversationValidation(t *testing.T) {
	_, h := newTestAPI(t)
	if rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing customer_id, got %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 9999}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown customer, got %d", rec.Code)
	}
}

func TestSendMessageSSE(t *testing.T) {
	_, h := newTestAPI(t)
	rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 1})
	conv := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, rec)

	rec = doJSON(t, h, http.MethodPost, "/api/conversations/"+itoa(conv.Conversation.ID)+"/messages",
		map[string]any{"content": "我的订单 ORD-1001 到哪了"})
	if rec.Code != http.StatusOK {
		t.Fatalf("send status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("unexpected content type: %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`"type":"delta"`, `"type":"done"`, "已支付", "纯棉基础T恤"} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE body missing %q:\n%s", want, body)
		}
	}

	rec = doJSON(t, h, http.MethodGet, "/api/conversations/"+itoa(conv.Conversation.ID), nil)
	detail := decode[struct {
		Messages []messageDTO `json:"messages"`
	}](t, rec)
	if len(detail.Messages) != 2 || detail.Messages[0].Role != "customer" || detail.Messages[1].Role != "agent" {
		t.Fatalf("unexpected persisted messages: %+v", detail.Messages)
	}
}

func TestSendMessageValidation(t *testing.T) {
	_, h := newTestAPI(t)
	if rec := doJSON(t, h, http.MethodPost, "/api/conversations/999/messages", map[string]any{"content": "hi"}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown conversation, got %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": 1})
	conv := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, rec)
	path := "/api/conversations/" + itoa(conv.Conversation.ID) + "/messages"
	if rec := doJSON(t, h, http.MethodPost, path, map[string]any{"content": "   "}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty content, got %d", rec.Code)
	}
}

func TestOrders(t *testing.T) {
	_, h := newTestAPI(t)
	if rec := doJSON(t, h, http.MethodGet, "/api/orders", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without customer_id, got %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/orders?customer_id=9999", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown customer, got %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodGet, "/api/orders?customer_id=1", nil)
	payload := decode[struct {
		Orders []orderDTO `json:"orders"`
	}](t, rec)
	if len(payload.Orders) != 2 {
		t.Fatalf("expected 2 orders, got %+v", payload.Orders)
	}
}

func TestProducts(t *testing.T) {
	_, h := newTestAPI(t)
	rec := doJSON(t, h, http.MethodGet, "/api/products?q=%E8%B7%91%E9%9E%8B", nil)
	payload := decode[struct {
		Products []productDTO `json:"products"`
	}](t, rec)
	if len(payload.Products) != 1 || payload.Products[0].SKU != "SKU-SN-003" {
		t.Fatalf("unexpected product search: %+v", payload.Products)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/products", nil)
	all := decode[struct {
		Products []productDTO `json:"products"`
	}](t, rec)
	if len(all.Products) < 5 {
		t.Fatalf("expected at least 5 products, got %d", len(all.Products))
	}
}

func TestRefundApproveFlow(t *testing.T) {
	st, h := newTestAPI(t)
	ctx := context.Background()
	order, err := st.GetOrderByNo(ctx, "ORD-1001")
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	refund, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonNoLongerWanted)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}

	rec := doJSON(t, h, http.MethodGet, "/api/refunds", nil)
	list := decode[struct {
		Refunds []refundDTO `json:"refunds"`
	}](t, rec)
	if len(list.Refunds) != 1 || list.Refunds[0].OrderNo != "ORD-1001" || list.Refunds[0].CreatedAt == "" {
		t.Fatalf("unexpected refunds: %+v", list.Refunds)
	}

	path := "/api/refunds/" + itoa(refund.ID) + "/approve"
	if rec := doJSON(t, h, http.MethodPost, path, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without decided_by, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPost, path, map[string]any{"decided_by": "agent-01"})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve status %d: %s", rec.Code, rec.Body.String())
	}
	approved := decode[struct {
		Refund refundDTO `json:"refund"`
	}](t, rec)
	if approved.Refund.Status != "approved" || approved.Refund.DecidedBy != "agent-01" {
		t.Fatalf("unexpected approved refund: %+v", approved.Refund)
	}
	if approved.Refund.DecidedAt == nil || approved.Refund.OrderNo != "ORD-1001" || approved.Refund.CreatedAt == "" {
		t.Fatalf("approve response missing view fields: %+v", approved.Refund)
	}

	updated, err := st.GetOrder(ctx, order.ID)
	if err != nil || updated.Status != domain.OrderRefunded {
		t.Fatalf("expected order refunded, got %+v err=%v", updated, err)
	}
	if rec := doJSON(t, h, http.MethodPost, path, map[string]any{"decided_by": "agent-01"}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double approve, got %d", rec.Code)
	}
}

func TestRefundRejectFlow(t *testing.T) {
	st, h := newTestAPI(t)
	ctx := context.Background()
	order, err := st.GetOrderByNo(ctx, "ORD-2002")
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	refund, _, err := st.CreateRefund(ctx, order.ID, domain.ReasonProductIssue)
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	path := "/api/refunds/" + itoa(refund.ID) + "/reject"

	if rec := doJSON(t, h, http.MethodPost, path, map[string]any{"decided_by": "agent-02"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without reject_reason, got %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodPost, path, map[string]any{"decided_by": "agent-02", "reject_reason": "理由不充分"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reject status %d: %s", rec.Code, rec.Body.String())
	}
	rejected := decode[struct {
		Refund refundDTO `json:"refund"`
	}](t, rec)
	if rejected.Refund.Status != "rejected" || rejected.Refund.RejectReason != "理由不充分" {
		t.Fatalf("unexpected rejected refund: %+v", rejected.Refund)
	}
	unchanged, err := st.GetOrder(ctx, order.ID)
	if err != nil || unchanged.Status != domain.OrderPaid {
		t.Fatalf("expected order still paid, got %+v err=%v", unchanged, err)
	}
}

func TestNotFoundAndInvalidIDs(t *testing.T) {
	_, h := newTestAPI(t)
	if rec := doJSON(t, h, http.MethodGet, "/api/conversations/999", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/conversations/abc", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid id, got %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/refunds/999/approve", map[string]any{"decided_by": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestUnknownRouteUsesJSONError(t *testing.T) {
	_, h := newTestAPI(t)
	rec := doJSON(t, h, http.MethodGet, "/api/refund", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	payload := decode[errorEnvelope](t, rec)
	if payload.Error.Code != "not_found" || payload.Error.Message == "" {
		t.Fatalf("unexpected error payload: %+v", payload)
	}

	rec = doJSON(t, h, http.MethodDelete, "/api/customers", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	payload = decode[errorEnvelope](t, rec)
	if payload.Error.Code != "method_not_allowed" {
		t.Fatalf("unexpected error payload: %+v", payload)
	}
}

func TestCORSPreflight(t *testing.T) {
	_, h := newTestAPI(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/customers", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("unexpected CORS header: %q", got)
	}
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
