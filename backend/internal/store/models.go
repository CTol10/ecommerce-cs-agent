// Package store 提供 SQLite 持久化：建表、种子数据与 repository。
package store

import (
	"database/sql"
	"errors"
	"time"

	"ecommerce-cs-agent/backend/internal/domain"
)

// 常见错误。
var (
	// ErrNotFound 表示查询的记录不存在。
	ErrNotFound = errors.New("store: not found")
	// ErrInvalidMessage 表示消息角色或内容非法。
	ErrInvalidMessage = errors.New("store: invalid message")
)

// MessageRole 是会话消息的发送方角色。
type MessageRole string

const (
	RoleCustomer MessageRole = "customer"
	RoleAgent    MessageRole = "agent"
	RoleSystem   MessageRole = "system"
)

// Customer 是参与演示的顾客。
type Customer struct {
	ID    int64
	Name  string
	Email string
	Phone string
}

// Product 是商品信息。
type Product struct {
	ID          int64
	SKU         string
	Name        string
	Description string
	PriceCents  int64
	Stock       int
	Spec        string
}

// OrderItem 是订单行。
type OrderItem struct {
	ID             int64
	OrderID        int64
	ProductID      int64
	Qty            int
	UnitPriceCents int64
}

// Conversation 是顾客与 Agent 的会话。CustomerName 由列表查询联表填充。
type Conversation struct {
	ID           int64
	CustomerID   int64
	Status       string
	CustomerName string
	CreatedAt    time.Time
}

// ConversationTarget 是会话的聚焦订单状态。
// PendingOrderNo 表示 Agent 已提出、等待顾客确认的切换目标。
type ConversationTarget struct {
	ConversationID int64
	OrderNo        string
	PendingOrderNo string
}

// Message 是会话中的一条消息。
type Message struct {
	ID             int64
	ConversationID int64
	Role           MessageRole
	Content        string
	CreatedAt      time.Time
}

// RefundView 是客服后台展示退款单所需的联表视图。
type RefundView struct {
	Refund       domain.Refund
	OrderNo      string
	CustomerName string
	CreatedAt    time.Time
	DecidedAt    *time.Time
}

// AgentTrace 是 Agent 处理一轮顾客消息的结构化留痕。
// 只引用消息 ID，不复制消息原文；ReplyMessageID 为空表示本轮没有落库回复。
type AgentTrace struct {
	ID                int64
	TraceID           string
	ConversationID    int64
	CustomerMessageID int64
	PromptFingerprint string
	Model             string
	ReplyMessageID    sql.NullInt64
	Error             string
	StartedAt         time.Time
	EndedAt           time.Time
	DurationMS        int64
}

// AgentTraceStep 是留痕中的一次工具调用。
type AgentTraceStep struct {
	ID         int64
	TraceID    int64
	StepNo     int
	ToolName   string
	ToolArgs   string
	ToolResult string
	DurationMS int64
}
