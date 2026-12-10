package api

import (
	"time"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

type customerDTO struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type productDTO struct {
	ID          int64  `json:"id"`
	SKU         string `json:"sku"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Stock       int    `json:"stock"`
	Spec        string `json:"spec"`
}

type conversationDTO struct {
	ID           int64  `json:"id"`
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
}

type messageDTO struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversation_id"`
	Role           string `json:"role"`
	Content        string `json:"content"`
	CreatedAt      string `json:"created_at"`
}

type orderDTO struct {
	ID         int64  `json:"id"`
	OrderNo    string `json:"order_no"`
	CustomerID int64  `json:"customer_id"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
}

// refundDTO 既用于退款单列表（含联表字段），也用于审批结果（联表字段为空）。
type refundDTO struct {
	ID           int64   `json:"id"`
	OrderID      int64   `json:"order_id"`
	OrderNo      string  `json:"order_no,omitempty"`
	CustomerID   int64   `json:"customer_id"`
	CustomerName string  `json:"customer_name,omitempty"`
	Reason       string  `json:"reason"`
	Status       string  `json:"status"`
	RejectReason string  `json:"reject_reason"`
	DecidedBy    string  `json:"decided_by"`
	CreatedAt    string  `json:"created_at,omitempty"`
	DecidedAt    *string `json:"decided_at"`
}

func toCustomerDTO(c store.Customer) customerDTO {
	return customerDTO{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone}
}

func toProductDTO(p store.Product) productDTO {
	return productDTO{
		ID: p.ID, SKU: p.SKU, Name: p.Name, Description: p.Description,
		PriceCents: p.PriceCents, Stock: p.Stock, Spec: p.Spec,
	}
}

func toConversationDTO(c store.Conversation) conversationDTO {
	return conversationDTO{
		ID: c.ID, CustomerID: c.CustomerID, CustomerName: c.CustomerName,
		Status: c.Status, CreatedAt: formatTime(c.CreatedAt),
	}
}

func toMessageDTO(m store.Message) messageDTO {
	return messageDTO{
		ID: m.ID, ConversationID: m.ConversationID, Role: string(m.Role),
		Content: m.Content, CreatedAt: formatTime(m.CreatedAt),
	}
}

func toOrderDTO(o domain.Order) orderDTO {
	return orderDTO{
		ID: o.ID, OrderNo: o.OrderNo, CustomerID: o.CustomerID,
		Status: string(o.Status), TotalCents: o.TotalCents,
	}
}

func toRefundViewDTO(v store.RefundView) refundDTO {
	return refundDTO{
		ID: v.Refund.ID, OrderID: v.Refund.OrderID, OrderNo: v.OrderNo,
		CustomerID: v.Refund.CustomerID, CustomerName: v.CustomerName,
		Reason: string(v.Refund.Reason), Status: string(v.Refund.Status),
		RejectReason: v.Refund.RejectReason, DecidedBy: v.Refund.DecidedBy,
		CreatedAt: formatTime(v.CreatedAt), DecidedAt: formatTimePtr(v.DecidedAt),
	}
}

// toRefundDTO 是审批成功但联表补查失败时的兜底响应（不含 order_no/customer_name/时间）。
func toRefundDTO(r domain.Refund) refundDTO {
	return refundDTO{
		ID: r.ID, OrderID: r.OrderID, CustomerID: r.CustomerID,
		Reason: string(r.Reason), Status: string(r.Status),
		RejectReason: r.RejectReason, DecidedBy: r.DecidedBy,
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}
