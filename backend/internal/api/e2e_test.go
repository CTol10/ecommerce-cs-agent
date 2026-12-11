package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// 本文件是 ticket 08 的 API 级端到端验收：真实 chi router + 真实 SQLite +
// MockClient，覆盖「顾客询单 → 退款申请 → 客服审批 → 订单状态更新」全链路。

type sseEvent struct {
	Type    string `json:"type"`
	Content string `json:"content"`
	Message string `json:"message"`
}

// parseSSE 解析 SSE 响应体，要求多个 delta 分片、恰好一个 done、无 error，
// 且分片拼接内容与最终一致——既能发现事件格式错误，也能证明回复确实分片流式输出。
func parseSSE(t *testing.T, body string) string {
	t.Helper()
	var deltas strings.Builder
	var done string
	doneCount := 0
	deltaCount := 0
	for _, block := range strings.Split(body, "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		if !strings.HasPrefix(block, "data:") {
			t.Fatalf("unexpected SSE block: %q", block)
		}
		payload := strings.TrimSpace(strings.TrimPrefix(block, "data:"))
		var ev sseEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			t.Fatalf("decode SSE event %q: %v", block, err)
		}
		switch ev.Type {
		case "delta":
			deltaCount++
			deltas.WriteString(ev.Content)
		case "done":
			doneCount++
			done = ev.Content
		case "error":
			t.Fatalf("SSE error event: %s", ev.Message)
		default:
			t.Fatalf("unexpected SSE event type %q", ev.Type)
		}
	}
	if deltaCount < 2 {
		t.Fatalf("expected streamed reply to contain multiple delta events, got %d; body=%s", deltaCount, body)
	}
	if doneCount != 1 {
		t.Fatalf("expected exactly one done event, got %d; body=%s", doneCount, body)
	}
	if done == "" || deltas.String() != done {
		t.Fatalf("delta/done mismatch: deltas=%q done=%q", deltas.String(), done)
	}
	return done
}

func assertContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("reply missing %q: %s", want, got)
	}
}

func assertContainsAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		assertContains(t, got, want)
	}
}

func newConversation(t *testing.T, h http.Handler, customerID int64) int64 {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/conversations", map[string]any{"customer_id": customerID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create conversation status %d: %s", rec.Code, rec.Body.String())
	}
	payload := decode[struct {
		Conversation conversationDTO `json:"conversation"`
	}](t, rec)
	if payload.Conversation.ID == 0 {
		t.Fatalf("conversation id is zero: %+v", payload.Conversation)
	}
	return payload.Conversation.ID
}

func sendChat(t *testing.T, h http.Handler, conversationID int64, content string) string {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/conversations/"+itoa(conversationID)+"/messages",
		map[string]any{"content": content})
	if rec.Code != http.StatusOK {
		t.Fatalf("send %q status %d: %s", content, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("send %q content type %q", content, ct)
	}
	return parseSSE(t, rec.Body.String())
}

func listRefunds(t *testing.T, h http.Handler) []refundDTO {
	t.Helper()
	rec := doJSON(t, h, http.MethodGet, "/api/refunds", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list refunds status %d: %s", rec.Code, rec.Body.String())
	}
	return decode[struct {
		Refunds []refundDTO `json:"refunds"`
	}](t, rec).Refunds
}

func refundsForOrder(t *testing.T, h http.Handler, orderNo string) []refundDTO {
	t.Helper()
	out := make([]refundDTO, 0)
	for _, r := range listRefunds(t, h) {
		if r.OrderNo == orderNo {
			out = append(out, r)
		}
	}
	return out
}

func orderStatus(t *testing.T, h http.Handler, customerID int64, orderNo string) string {
	t.Helper()
	rec := doJSON(t, h, http.MethodGet, "/api/orders?customer_id="+itoa(customerID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list orders status %d: %s", rec.Code, rec.Body.String())
	}
	payload := decode[struct {
		Orders []orderDTO `json:"orders"`
	}](t, rec)
	for _, o := range payload.Orders {
		if o.OrderNo == orderNo {
			return o.Status
		}
	}
	t.Fatalf("order %s not found for customer %d: %+v", orderNo, customerID, payload.Orders)
	return ""
}

// TestEndToEndMockInquiryAndRefundApprove 覆盖 AC1/AC2/AC3/AC4（可退）/AC5（批准）/AC6。
// AC10 的前后端契约一致性由 npm run build 与浏览器人工验收覆盖，API 测试不冒充该结论。
func TestEndToEndMockInquiryAndRefundApprove(t *testing.T) {
	_, h := newTestAPI(t)

	rec := doJSON(t, h, http.MethodGet, "/api/customers", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list customers status %d: %s", rec.Code, rec.Body.String())
	}
	customers := decode[struct {
		Customers []customerDTO `json:"customers"`
	}](t, rec).Customers
	if len(customers) < 3 {
		t.Fatalf("expected at least 3 seeded customers, got %+v", customers)
	}
	if customers[0].ID != 1 || customers[0].Name != "张小满" {
		t.Fatalf("unexpected first customer: %+v", customers[0])
	}

	convID := newConversation(t, h, 1)

	// AC1：订单状态查询。
	reply := sendChat(t, h, convID, "我的订单 ORD-1001 到哪了")
	assertContainsAll(t, reply, "ORD-1001", "已支付", "纯棉基础T恤", "¥99.00")

	// AC2：商品价格/库存/规格。
	reply = sendChat(t, h, convID, "这个跑鞋多少钱")
	assertContainsAll(t, reply, "SKU-SN-003", "透气跑鞋", "¥459.00", "库存 25 件", "灰白/42")

	// AC3：退款政策。
	reply = sendChat(t, h, convID, "你们的退款政策是什么")
	assertContainsAll(t, reply, "全额仅退款", "人工客服审批")

	// AC4 正分支：paid 订单先收集理由，再生成待审批退款单。
	reply = sendChat(t, h, convID, "我要退款 ORD-1001")
	assertContains(t, reply, "请说明退款理由")
	if got := listRefunds(t, h); len(got) != 0 {
		t.Fatalf("refund must not be created before reason, got %+v", got)
	}

	reply = sendChat(t, h, convID, "不想要")
	assertContains(t, reply, "待审批")
	refunds := refundsForOrder(t, h, "ORD-1001")
	if len(refunds) != 1 {
		t.Fatalf("expected exactly one refund for ORD-1001, got %+v", refunds)
	}
	refund := refunds[0]
	if refund.Status != "pending_approval" || refund.Reason != "不想要" ||
		refund.CustomerName != "张小满" || refund.CreatedAt == "" || refund.DecidedAt != nil {
		t.Fatalf("unexpected pending refund: %+v", refund)
	}

	// AC6：重复申请返回已有退款单，不产生新单。
	reply = sendChat(t, h, convID, "我要退款 ORD-1001 不想要")
	assertContains(t, reply, "无需重复提交")
	if got := refundsForOrder(t, h, "ORD-1001"); len(got) != 1 {
		t.Fatalf("expected idempotent single refund, got %+v", got)
	}

	// 会话持久化：6 轮对话 = 12 条消息，角色交替，最后一条等于上一步回复。
	rec = doJSON(t, h, http.MethodGet, "/api/conversations/"+itoa(convID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get conversation status %d: %s", rec.Code, rec.Body.String())
	}
	messages := decode[struct {
		Messages []messageDTO `json:"messages"`
	}](t, rec).Messages
	if len(messages) != 12 {
		t.Fatalf("expected 12 persisted messages, got %d: %+v", len(messages), messages)
	}
	for i, m := range messages {
		wantRole := "customer"
		if i%2 == 1 {
			wantRole = "agent"
		}
		if m.Role != wantRole {
			t.Fatalf("message %d role = %q, want %q", i, m.Role, wantRole)
		}
	}
	if messages[len(messages)-1].Content != reply {
		t.Fatalf("last agent message does not match reply: %q vs %q", messages[len(messages)-1].Content, reply)
	}

	// AC5：客服批准 → 退款单 approved、订单 refunded。
	approvePath := "/api/refunds/" + itoa(refund.ID) + "/approve"
	rec = doJSON(t, h, http.MethodPost, approvePath, map[string]any{"decided_by": "客服-01"})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve status %d: %s", rec.Code, rec.Body.String())
	}
	approved := decode[struct {
		Refund refundDTO `json:"refund"`
	}](t, rec).Refund
	if approved.Status != "approved" || approved.DecidedBy != "客服-01" ||
		approved.DecidedAt == nil || approved.OrderNo != "ORD-1001" {
		t.Fatalf("unexpected approved refund: %+v", approved)
	}
	if status := orderStatus(t, h, 1, "ORD-1001"); status != "refunded" {
		t.Fatalf("order status = %q, want refunded", status)
	}

	// AC5：状态更新对顾客可见。
	reply = sendChat(t, h, convID, "我的订单 ORD-1001 到哪了")
	assertContains(t, reply, "已退款")

	// 审批是终态：重复批准返回 409。
	if rec := doJSON(t, h, http.MethodPost, approvePath, map[string]any{"decided_by": "客服-01"}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double approve, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestEndToEndMockRefundReject 覆盖 AC5（驳回后退款单 rejected、订单不变）。
func TestEndToEndMockRefundReject(t *testing.T) {
	_, h := newTestAPI(t)
	convID := newConversation(t, h, 2)

	reply := sendChat(t, h, convID, "我的订单 ORD-2002 到哪了")
	assertContainsAll(t, reply, "已支付", "通勤双肩包", "¥189.00")

	reply = sendChat(t, h, convID, "我要退款 ORD-2002")
	assertContains(t, reply, "请说明退款理由")

	reply = sendChat(t, h, convID, "拍错")
	assertContains(t, reply, "待审批")
	refunds := refundsForOrder(t, h, "ORD-2002")
	if len(refunds) != 1 || refunds[0].CustomerName != "李明" || refunds[0].Status != "pending_approval" {
		t.Fatalf("unexpected refunds for ORD-2002: %+v", refunds)
	}

	rejectPath := "/api/refunds/" + itoa(refunds[0].ID) + "/reject"
	rec := doJSON(t, h, http.MethodPost, rejectPath, map[string]any{
		"decided_by":    "客服-02",
		"reject_reason": "理由不充分",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reject status %d: %s", rec.Code, rec.Body.String())
	}
	rejected := decode[struct {
		Refund refundDTO `json:"refund"`
	}](t, rec).Refund
	if rejected.Status != "rejected" || rejected.RejectReason != "理由不充分" || rejected.DecidedAt == nil {
		t.Fatalf("unexpected rejected refund: %+v", rejected)
	}
	if status := orderStatus(t, h, 2, "ORD-2002"); status != "paid" {
		t.Fatalf("order status = %q, want paid after reject", status)
	}

	reply = sendChat(t, h, convID, "我的订单 ORD-2002 到哪了")
	assertContains(t, reply, "已支付")
}

// TestEndToEndMockNonRefundableRefund 覆盖 AC4 负分支：非 paid 订单不生成退款单。
func TestEndToEndMockNonRefundableRefund(t *testing.T) {
	_, h := newTestAPI(t)
	convID := newConversation(t, h, 1)

	reply := sendChat(t, h, convID, "我要退款 ORD-1002 不想要")
	assertContainsAll(t, reply, "已发货", "仅退款")
	if got := listRefunds(t, h); len(got) != 0 {
		t.Fatalf("non-refundable order must not create a refund, got %+v", got)
	}
}
