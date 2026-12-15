package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (s *Server) handleCustomers(w http.ResponseWriter, r *http.Request) {
	customers, err := s.store.ListCustomers(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]customerDTO, 0, len(customers))
	for _, c := range customers {
		out = append(out, toCustomerDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"customers": out})
}

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CustomerID int64 `json:"customer_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.CustomerID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "customer_id 必填")
		return
	}
	conv, err := s.store.CreateConversation(r.Context(), body.CustomerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	// CreateConversation 不联表，补上顾客名；补查失败不应把已成功的创建变成错误。
	if conv.CustomerName == "" {
		if full, err := s.store.GetConversation(context.WithoutCancel(r.Context()), conv.ID); err == nil {
			conv = full
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"conversation": toConversationDTO(conv)})
}

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	convs, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]conversationDTO, 0, len(convs))
	for _, c := range convs {
		out = append(out, toConversationDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": out})
}

// queryCustomerID 解析查询参数 customer_id；缺失或非法返回 false。
func queryCustomerID(r *http.Request) (int64, bool) {
	customerID, err := strconv.ParseInt(r.URL.Query().Get("customer_id"), 10, 64)
	if err != nil || customerID <= 0 {
		return 0, false
	}
	return customerID, true
}

// handleLatestConversation 返回顾客最近一次会话，供聊天页刷新/重开后恢复。
func (s *Server) handleLatestConversation(w http.ResponseWriter, r *http.Request) {
	customerID, ok := queryCustomerID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "customer_id 必填")
		return
	}
	conv, err := s.store.GetLatestConversation(r.Context(), customerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": toConversationDTO(conv)})
}

func (s *Server) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "无效的会话 ID")
		return
	}
	conv, err := s.store.GetConversation(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msgs, err := s.store.ListMessages(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]messageDTO, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageDTO(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"conversation": toConversationDTO(conv),
		"messages":     out,
	})
}

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	customerID, ok := queryCustomerID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "customer_id 必填")
		return
	}
	if _, err := s.store.GetCustomer(r.Context(), customerID); err != nil {
		writeServiceError(w, err)
		return
	}
	orders, err := s.store.ListOrdersByCustomer(r.Context(), customerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]orderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, toOrderDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": out})
}

func (s *Server) handleProducts(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := s.store.FindProducts(r.Context(), query)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]productDTO, 0, len(items))
	for _, p := range items {
		out = append(out, toProductDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": out})
}

func (s *Server) handleListRefunds(w http.ResponseWriter, r *http.Request) {
	refunds, err := s.store.ListRefunds(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]refundDTO, 0, len(refunds))
	for _, v := range refunds {
		out = append(out, toRefundViewDTO(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"refunds": out})
}

func (s *Server) handleApproveRefund(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "无效的退款单 ID")
		return
	}
	var body struct {
		DecidedBy string `json:"decided_by"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体不合法")
		return
	}
	body.DecidedBy = strings.TrimSpace(body.DecidedBy)
	if body.DecidedBy == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "decided_by 必填")
		return
	}
	refund, err := s.store.ApproveRefund(r.Context(), id, body.DecidedBy)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	// 审批已提交；后续补查失败也必须返回成功，避免前端重试拿到 409。
	if view, err := s.store.GetRefundView(context.WithoutCancel(r.Context()), id); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"refund": toRefundViewDTO(view)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"refund": toRefundDTO(refund)})
}

func (s *Server) handleRejectRefund(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "无效的退款单 ID")
		return
	}
	var body struct {
		DecidedBy    string `json:"decided_by"`
		RejectReason string `json:"reject_reason"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体不合法")
		return
	}
	body.DecidedBy = strings.TrimSpace(body.DecidedBy)
	body.RejectReason = strings.TrimSpace(body.RejectReason)
	if body.DecidedBy == "" || body.RejectReason == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "decided_by 与 reject_reason 必填")
		return
	}
	refund, err := s.store.RejectRefund(r.Context(), id, body.DecidedBy, body.RejectReason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if view, err := s.store.GetRefundView(context.WithoutCancel(r.Context()), id); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"refund": toRefundViewDTO(view)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"refund": toRefundDTO(refund)})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
