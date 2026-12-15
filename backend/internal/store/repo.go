package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ecommerce-cs-agent/backend/internal/domain"
)

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ---- 顾客 ----

// ListCustomers 返回全部顾客，供前端身份选择器使用。
func (s *Store) ListCustomers(ctx context.Context) ([]Customer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, email, phone FROM customers ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Customer, 0)
	for rows.Next() {
		var c Customer
		if err := rows.Scan(&c.ID, &c.Name, &c.Email, &c.Phone); err != nil {
			return nil, fmt.Errorf("scan customer: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCustomer 按 ID 查询顾客。
func (s *Store) GetCustomer(ctx context.Context, id int64) (Customer, error) {
	var c Customer
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, email, phone FROM customers WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Email, &c.Phone)
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, fmt.Errorf("%w: customer %d", ErrNotFound, id)
	}
	if err != nil {
		return Customer{}, fmt.Errorf("get customer: %w", err)
	}
	return c, nil
}

// ---- 商品 ----

// ListProducts 返回全部商品。
func (s *Store) ListProducts(ctx context.Context) ([]Product, error) {
	return s.queryProducts(ctx, `SELECT id, sku, name, description, price_cents, stock, spec FROM products ORDER BY id`)
}

// GetProduct 按 ID 查询商品。
func (s *Store) GetProduct(ctx context.Context, id int64) (Product, error) {
	p, err := scanProduct(s.db.QueryRowContext(ctx,
		`SELECT id, sku, name, description, price_cents, stock, spec FROM products WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, fmt.Errorf("%w: product %d", ErrNotFound, id)
	}
	return p, err
}

// FindProducts 按 ID（纯数字）/ SKU / 名称模糊匹配商品；query 为空时返回全部。
func (s *Store) FindProducts(ctx context.Context, query string) ([]Product, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return s.ListProducts(ctx)
	}
	// 只有规范十进制写法才按 ID 精确匹配（"001" 不应被当成 1）。
	if id, err := strconv.ParseInt(query, 10, 64); err == nil && strconv.FormatInt(id, 10) == query {
		p, err := s.GetProduct(ctx, id)
		if err == nil {
			return []Product{p}, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		// ID 未命中时继续按 SKU / 名称匹配。
	}
	return s.queryProducts(ctx,
		`SELECT id, sku, name, description, price_cents, stock, spec FROM products
		 WHERE sku = ? COLLATE NOCASE OR name LIKE ? ESCAPE '\' ORDER BY id`,
		query, "%"+escapeLike(query)+"%")
}

func (s *Store) queryProducts(ctx context.Context, query string, args ...any) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Product, 0)
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanProduct(scanner interface{ Scan(...any) error }) (Product, error) {
	var p Product
	err := scanner.Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.PriceCents, &p.Stock, &p.Spec)
	return p, err
}

// ---- 订单 ----

// GetOrder 按 ID 查询订单。
func (s *Store) GetOrder(ctx context.Context, id int64) (domain.Order, error) {
	return s.getOrder(ctx, s.db, id)
}

// GetOrderByNo 按订单号查询订单。
func (s *Store) GetOrderByNo(ctx context.Context, orderNo string) (domain.Order, error) {
	o, err := scanOrder(s.db.QueryRowContext(ctx,
		`SELECT id, order_no, customer_id, status, total_cents FROM orders
		 WHERE order_no = ? COLLATE NOCASE`, strings.TrimSpace(orderNo)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Order{}, fmt.Errorf("%w: order %s", ErrNotFound, orderNo)
	}
	return o, err
}

// ListOrdersByCustomer 返回顾客名下订单（新单在前）。
func (s *Store) ListOrdersByCustomer(ctx context.Context, customerID int64) ([]domain.Order, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, order_no, customer_id, status, total_cents FROM orders
		 WHERE customer_id = ? ORDER BY id DESC`, customerID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]domain.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListOrderItems 返回订单行。
func (s *Store) ListOrderItems(ctx context.Context, orderID int64) ([]OrderItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, order_id, product_id, qty, unit_price_cents FROM order_items
		 WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OrderItem, 0)
	for rows.Next() {
		var it OrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.Qty, &it.UnitPriceCents); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) getOrder(ctx context.Context, q rowQuerier, id int64) (domain.Order, error) {
	o, err := scanOrder(q.QueryRowContext(ctx,
		`SELECT id, order_no, customer_id, status, total_cents FROM orders WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Order{}, fmt.Errorf("%w: order %d", ErrNotFound, id)
	}
	return o, err
}

func scanOrder(scanner interface{ Scan(...any) error }) (domain.Order, error) {
	var o domain.Order
	var status string
	err := scanner.Scan(&o.ID, &o.OrderNo, &o.CustomerID, &status, &o.TotalCents)
	o.Status = domain.OrderStatus(status)
	return o, err
}

// ---- 会话与消息 ----

// CreateConversation 为顾客新建会话。
func (s *Store) CreateConversation(ctx context.Context, customerID int64) (Conversation, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM customers WHERE id = ?`, customerID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Conversation{}, fmt.Errorf("%w: customer %d", ErrNotFound, customerID)
		}
		return Conversation{}, fmt.Errorf("check customer: %w", err)
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO conversations (customer_id, status, created_at) VALUES (?, 'open', ?)`,
		customerID, now.Format(timeLayout))
	if err != nil {
		return Conversation{}, fmt.Errorf("create conversation: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Conversation{}, fmt.Errorf("conversation id: %w", err)
	}
	return Conversation{ID: id, CustomerID: customerID, Status: "open", CreatedAt: now}, nil
}

// ListConversations 返回会话列表（含顾客名），供客服后台使用。
func (s *Store) ListConversations(ctx context.Context) ([]Conversation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.customer_id, c.status, c.created_at, cu.name
		 FROM conversations c JOIN customers cu ON cu.id = c.customer_id
		 ORDER BY c.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Conversation, 0)
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan conversation: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetLatestConversation 返回顾客最近一次会话（新会话在前），无会话返回 ErrNotFound。
func (s *Store) GetLatestConversation(ctx context.Context, customerID int64) (Conversation, error) {
	c, err := scanConversation(s.db.QueryRowContext(ctx,
		`SELECT c.id, c.customer_id, c.status, c.created_at, cu.name
		 FROM conversations c JOIN customers cu ON cu.id = c.customer_id
		 WHERE c.customer_id = ? ORDER BY c.id DESC LIMIT 1`, customerID))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, fmt.Errorf("%w: latest conversation for customer %d", ErrNotFound, customerID)
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("get latest conversation: %w", err)
	}
	return c, nil
}

// GetConversation 按 ID 查询会话。
func (s *Store) GetConversation(ctx context.Context, id int64) (Conversation, error) {
	c, err := scanConversation(s.db.QueryRowContext(ctx,
		`SELECT c.id, c.customer_id, c.status, c.created_at, cu.name
		 FROM conversations c JOIN customers cu ON cu.id = c.customer_id WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, fmt.Errorf("%w: conversation %d", ErrNotFound, id)
	}
	return c, err
}

func scanConversation(scanner interface{ Scan(...any) error }) (Conversation, error) {
	var c Conversation
	var created string
	err := scanner.Scan(&c.ID, &c.CustomerID, &c.Status, &created, &c.CustomerName)
	if err != nil {
		return c, err
	}
	c.CreatedAt, err = parseTime(created)
	return c, err
}

// GetConversationTarget 返回会话的聚焦订单；无记录时返回零值。
func (s *Store) GetConversationTarget(ctx context.Context, conversationID int64) (ConversationTarget, error) {
	var t ConversationTarget
	err := s.db.QueryRowContext(ctx,
		`SELECT conversation_id, target_order_no, pending_order_no
		 FROM conversation_targets WHERE conversation_id = ?`, conversationID).
		Scan(&t.ConversationID, &t.OrderNo, &t.PendingOrderNo)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationTarget{ConversationID: conversationID}, nil
	}
	if err != nil {
		return ConversationTarget{}, fmt.Errorf("get conversation target: %w", err)
	}
	return t, nil
}

// SaveConversationTarget UPSERT 会话的聚焦订单状态。
func (s *Store) SaveConversationTarget(ctx context.Context, conversationID int64, orderNo, pendingOrderNo string) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO conversation_targets (conversation_id, target_order_no, pending_order_no, updated_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(conversation_id) DO UPDATE SET
		   target_order_no = excluded.target_order_no,
		   pending_order_no = excluded.pending_order_no,
		   updated_at = excluded.updated_at`,
		conversationID, orderNo, pendingOrderNo, now.Format(timeLayout))
	if err != nil {
		return fmt.Errorf("save conversation target: %w", err)
	}
	return nil
}

// AddMessage 向会话追加一条消息。
func (s *Store) AddMessage(ctx context.Context, conversationID int64, role MessageRole, content string) (Message, error) {
	switch role {
	case RoleCustomer, RoleAgent, RoleSystem:
	default:
		return Message{}, fmt.Errorf("%w: unknown role %q", ErrInvalidMessage, role)
	}
	if strings.TrimSpace(content) == "" {
		return Message{}, fmt.Errorf("%w: empty content", ErrInvalidMessage)
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM conversations WHERE id = ?`, conversationID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Message{}, fmt.Errorf("%w: conversation %d", ErrNotFound, conversationID)
		}
		return Message{}, fmt.Errorf("check conversation: %w", err)
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO messages (conversation_id, role, content, created_at) VALUES (?, ?, ?, ?)`,
		conversationID, string(role), content, now.Format(timeLayout))
	if err != nil {
		return Message{}, fmt.Errorf("add message: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Message{}, fmt.Errorf("message id: %w", err)
	}
	return Message{ID: id, ConversationID: conversationID, Role: role, Content: content, CreatedAt: now}, nil
}

// ListMessages 返回会话消息（按时间正序）。
func (s *Store) ListMessages(ctx context.Context, conversationID int64) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, conversation_id, role, content, created_at FROM messages
		 WHERE conversation_id = ? ORDER BY id`, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Message, 0)
	for rows.Next() {
		var m Message
		var role, created string
		if err := rows.Scan(&m.ID, &m.ConversationID, &role, &m.Content, &created); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		m.Role = MessageRole(role)
		if m.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ---- 留痕 ----

// CreateTrace 写入一条 Agent 留痕，返回自增 ID。
func (s *Store) CreateTrace(ctx context.Context, t AgentTrace) (int64, error) {
	var replyID any
	if t.ReplyMessageID.Valid {
		replyID = t.ReplyMessageID.Int64
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO agent_traces (trace_id, conversation_id, customer_message_id, prompt_fingerprint,
		   model, reply_message_id, error, started_at, ended_at, duration_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.TraceID, t.ConversationID, t.CustomerMessageID, t.PromptFingerprint, t.Model, replyID,
		t.Error, t.StartedAt.UTC().Format(timeLayout), t.EndedAt.UTC().Format(timeLayout), t.DurationMS)
	if err != nil {
		return 0, fmt.Errorf("create trace: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("trace id: %w", err)
	}
	return id, nil
}

// AddTraceStep 追加一条工具调用步骤，TraceID 指向 agent_traces.id。
func (s *Store) AddTraceStep(ctx context.Context, step AgentTraceStep) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO agent_trace_steps (trace_id, step_no, tool_name, tool_args, tool_result, duration_ms)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		step.TraceID, step.StepNo, step.ToolName, step.ToolArgs, step.ToolResult, step.DurationMS)
	if err != nil {
		return fmt.Errorf("add trace step: %w", err)
	}
	return nil
}

// ListTracesByConversation 返回会话的全部留痕（按写入顺序），供排查与评估使用。
func (s *Store) ListTracesByConversation(ctx context.Context, conversationID int64) ([]AgentTrace, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, trace_id, conversation_id, customer_message_id, prompt_fingerprint, model,
		        reply_message_id, error, started_at, ended_at, duration_ms
		 FROM agent_traces WHERE conversation_id = ? ORDER BY id`, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list traces: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AgentTrace, 0)
	for rows.Next() {
		var t AgentTrace
		var started, ended string
		if err := rows.Scan(&t.ID, &t.TraceID, &t.ConversationID, &t.CustomerMessageID,
			&t.PromptFingerprint, &t.Model, &t.ReplyMessageID, &t.Error,
			&started, &ended, &t.DurationMS); err != nil {
			return nil, fmt.Errorf("scan trace: %w", err)
		}
		var parseErr error
		if t.StartedAt, parseErr = parseTime(started); parseErr != nil {
			return nil, parseErr
		}
		if t.EndedAt, parseErr = parseTime(ended); parseErr != nil {
			return nil, parseErr
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListTraceSteps 返回一条留痕的全部工具调用步骤（按 step_no 正序）。
func (s *Store) ListTraceSteps(ctx context.Context, traceID int64) ([]AgentTraceStep, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, trace_id, step_no, tool_name, tool_args, tool_result, duration_ms
		 FROM agent_trace_steps WHERE trace_id = ? ORDER BY step_no`, traceID)
	if err != nil {
		return nil, fmt.Errorf("list trace steps: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AgentTraceStep, 0)
	for rows.Next() {
		var step AgentTraceStep
		if err := rows.Scan(&step.ID, &step.TraceID, &step.StepNo, &step.ToolName,
			&step.ToolArgs, &step.ToolResult, &step.DurationMS); err != nil {
			return nil, fmt.Errorf("scan trace step: %w", err)
		}
		out = append(out, step)
	}
	return out, rows.Err()
}

// ---- 退款单 ----

// CreateRefund 为订单创建退款单；已有待审批退款单时原样返回（created=false）。
func (s *Store) CreateRefund(ctx context.Context, orderID int64, reason domain.RefundReason) (domain.Refund, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Refund{}, false, fmt.Errorf("create refund begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	order, err := s.getOrder(ctx, tx, orderID)
	if err != nil {
		return domain.Refund{}, false, err
	}
	existing, err := getPendingRefundByOrder(ctx, tx, orderID)
	if err == nil {
		return *existing, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return domain.Refund{}, false, err
	}

	refund, created, err := domain.RequestRefund(order, nil, reason)
	if err != nil {
		return domain.Refund{}, false, err
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO refunds (order_id, customer_id, reason, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		refund.OrderID, refund.CustomerID, string(refund.Reason), string(refund.Status),
		time.Now().UTC().Format(timeLayout))
	if err != nil {
		return domain.Refund{}, false, fmt.Errorf("insert refund: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Refund{}, false, fmt.Errorf("refund id: %w", err)
	}
	refund.ID = id
	if err := tx.Commit(); err != nil {
		return domain.Refund{}, false, fmt.Errorf("create refund commit: %w", err)
	}
	return refund, created, nil
}

// GetRefund 按 ID 查询退款单。
func (s *Store) GetRefund(ctx context.Context, id int64) (domain.Refund, error) {
	return getRefund(ctx, s.db, id)
}

// ListRefunds 返回全部退款单（含订单号与顾客名），新单在前。
func (s *Store) ListRefunds(ctx context.Context) ([]RefundView, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.order_id, r.customer_id, r.reason, r.status, r.reject_reason, r.decided_by,
		        o.order_no, cu.name, r.created_at, r.decided_at
		 FROM refunds r
		 JOIN orders o ON o.id = r.order_id
		 JOIN customers cu ON cu.id = r.customer_id
		 ORDER BY r.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list refunds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RefundView, 0)
	for rows.Next() {
		v, err := scanRefundView(rows)
		if err != nil {
			return nil, fmt.Errorf("scan refund: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetRefundView 按 ID 返回退款单联表视图（含订单号、顾客名与时间）。
func (s *Store) GetRefundView(ctx context.Context, id int64) (RefundView, error) {
	v, err := scanRefundView(s.db.QueryRowContext(ctx,
		`SELECT r.id, r.order_id, r.customer_id, r.reason, r.status, r.reject_reason, r.decided_by,
		        o.order_no, cu.name, r.created_at, r.decided_at
		 FROM refunds r
		 JOIN orders o ON o.id = r.order_id
		 JOIN customers cu ON cu.id = r.customer_id
		 WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return RefundView{}, fmt.Errorf("%w: refund %d", ErrNotFound, id)
	}
	return v, err
}

func scanRefundView(scanner interface{ Scan(...any) error }) (RefundView, error) {
	var v RefundView
	var reason, status, created string
	var decidedAt sql.NullString
	if err := scanner.Scan(&v.Refund.ID, &v.Refund.OrderID, &v.Refund.CustomerID, &reason, &status,
		&v.Refund.RejectReason, &v.Refund.DecidedBy, &v.OrderNo, &v.CustomerName, &created, &decidedAt); err != nil {
		return v, err
	}
	v.Refund.Reason = domain.RefundReason(reason)
	v.Refund.Status = domain.RefundStatus(status)
	var err error
	if v.CreatedAt, err = parseTime(created); err != nil {
		return v, err
	}
	if decidedAt.Valid {
		t, err := parseTime(decidedAt.String)
		if err != nil {
			return v, err
		}
		v.DecidedAt = &t
	}
	return v, nil
}

// ApproveRefund 事务性批准退款单：退款单 approved + 订单 refunded。
func (s *Store) ApproveRefund(ctx context.Context, refundID int64, decidedBy string) (domain.Refund, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Refund{}, fmt.Errorf("approve begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	refund, err := getRefund(ctx, tx, refundID)
	if err != nil {
		return domain.Refund{}, err
	}
	order, err := s.getOrder(ctx, tx, refund.OrderID)
	if err != nil {
		return domain.Refund{}, err
	}
	newOrder, newRefund, err := domain.ApproveRefund(order, refund, decidedBy)
	if err != nil {
		return domain.Refund{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET status = ? WHERE id = ?`,
		string(newOrder.Status), newOrder.ID); err != nil {
		return domain.Refund{}, fmt.Errorf("update order: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE refunds SET status = ?, decided_by = ?, decided_at = ? WHERE id = ?`,
		string(newRefund.Status), newRefund.DecidedBy, time.Now().UTC().Format(timeLayout), newRefund.ID); err != nil {
		return domain.Refund{}, fmt.Errorf("update refund: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Refund{}, fmt.Errorf("approve commit: %w", err)
	}
	return newRefund, nil
}

// RejectRefund 事务性驳回退款单：退款单 rejected，订单不变。
func (s *Store) RejectRefund(ctx context.Context, refundID int64, decidedBy, rejectReason string) (domain.Refund, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Refund{}, fmt.Errorf("reject begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	refund, err := getRefund(ctx, tx, refundID)
	if err != nil {
		return domain.Refund{}, err
	}
	order, err := s.getOrder(ctx, tx, refund.OrderID)
	if err != nil {
		return domain.Refund{}, err
	}
	_, newRefund, err := domain.RejectRefund(order, refund, decidedBy, rejectReason)
	if err != nil {
		return domain.Refund{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE refunds SET status = ?, reject_reason = ?, decided_by = ?, decided_at = ? WHERE id = ?`,
		string(newRefund.Status), newRefund.RejectReason, newRefund.DecidedBy,
		time.Now().UTC().Format(timeLayout), newRefund.ID); err != nil {
		return domain.Refund{}, fmt.Errorf("update refund: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Refund{}, fmt.Errorf("reject commit: %w", err)
	}
	return newRefund, nil
}

func getRefund(ctx context.Context, q rowQuerier, id int64) (domain.Refund, error) {
	return scanRefund(q.QueryRowContext(ctx,
		`SELECT id, order_id, customer_id, reason, status, reject_reason, decided_by FROM refunds WHERE id = ?`, id))
}

func getPendingRefundByOrder(ctx context.Context, q rowQuerier, orderID int64) (*domain.Refund, error) {
	refund, err := scanRefund(q.QueryRowContext(ctx,
		`SELECT id, order_id, customer_id, reason, status, reject_reason, decided_by
		 FROM refunds WHERE order_id = ? AND status = 'pending_approval' ORDER BY id DESC LIMIT 1`, orderID))
	if errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("%w: pending refund for order %d", ErrNotFound, orderID)
	}
	if err != nil {
		return nil, fmt.Errorf("get pending refund: %w", err)
	}
	return &refund, nil
}

// escapeLike 转义 LIKE 通配符，使用户输入按字面匹配（配合 ESCAPE '\'）。
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func scanRefund(scanner interface{ Scan(...any) error }) (domain.Refund, error) {
	var r domain.Refund
	var reason, status string
	err := scanner.Scan(&r.ID, &r.OrderID, &r.CustomerID, &reason, &status, &r.RejectReason, &r.DecidedBy)
	r.Reason = domain.RefundReason(reason)
	r.Status = domain.RefundStatus(status)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func parseTime(value string) (time.Time, error) {
	t, err := time.Parse(timeLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", value, err)
	}
	return t, nil
}
