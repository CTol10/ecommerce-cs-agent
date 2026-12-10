// Package domain 定义电商客服的订单与退款领域类型、状态机与纯函数规则。
//
// 本包不含任何 I/O：退款可退条件、幂等与审批流转均以纯函数表达，
// 由 store / agent / api 层负责持久化与编排。
package domain

import (
	"errors"
	"fmt"
	"strings"
)

// OrderStatus 是订单状态机的状态值。
type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderPaid      OrderStatus = "paid"
	OrderShipped   OrderStatus = "shipped"
	OrderDelivered OrderStatus = "delivered"
	OrderCompleted OrderStatus = "completed"
	OrderRefunded  OrderStatus = "refunded"
)

// RefundStatus 是退款单状态。
type RefundStatus string

const (
	RefundPendingApproval RefundStatus = "pending_approval"
	RefundApproved        RefundStatus = "approved"
	RefundRejected        RefundStatus = "rejected"
)

// RefundReason 是顾客填写的退款理由，允许自由文本，常用取值见常量。
type RefundReason string

const (
	ReasonProductIssue   RefundReason = "商品问题"
	ReasonWrongItem      RefundReason = "拍错"
	ReasonNoLongerWanted RefundReason = "不想要"
	ReasonOther          RefundReason = "其他"
)

// Order 是一笔订单的领域视图（不含支付凭证类敏感字段）。
type Order struct {
	ID         int64
	OrderNo    string
	CustomerID int64
	Status     OrderStatus
	TotalCents int64
}

// Refund 是一张退款单。
type Refund struct {
	ID           int64
	OrderID      int64
	CustomerID   int64
	Reason       RefundReason
	Status       RefundStatus
	RejectReason string
	DecidedBy    string
}

var (
	// ErrOrderNotRefundable 表示订单当前状态不允许申请退款。
	ErrOrderNotRefundable = errors.New("order not refundable")
	// ErrRefundNotPending 表示退款单不在待审批状态，不能再次审批。
	ErrRefundNotPending = errors.New("refund not pending approval")
	// ErrRefundOrderMismatch 表示退款单与订单不匹配。
	ErrRefundOrderMismatch = errors.New("refund does not belong to order")
	// ErrReasonRequired 表示退款理由缺失。
	ErrReasonRequired = errors.New("refund reason required")
	// ErrRejectReasonRequired 表示驳回理由缺失。
	ErrRejectReasonRequired = errors.New("reject reason required")
	// ErrDecidedByRequired 表示审批人缺失。
	ErrDecidedByRequired = errors.New("decided_by required")
)

// ValidateRefund 判断订单当前是否可以创建新的退款单。
//
// 仅 status=paid 的订单可退；若已有 pending_approval 退款单，则返回 false，
// 调用方应返回该已有退款单（幂等），而不是新建。
// reason 为面向顾客的可读说明，仅在不可退时非空。
func ValidateRefund(order Order, existingPending *Refund) (ok bool, reason string) {
	if order.Status != OrderPaid {
		return false, notRefundableReason(order.Status)
	}
	// 只认属于本订单的待审批退款单；传入其他订单的退款单不应误伤本单。
	if existingPending != nil && existingPending.OrderID == order.ID &&
		existingPending.Status == RefundPendingApproval {
		return false, "该订单已有待审批的退款单，无需重复申请"
	}
	return true, ""
}

// RequestRefund 在领域层构造退款单：已有待审批退款单时原样返回（created=false），
// 否则返回一张新的 pending_approval 退款单（created=true）。持久化由调用方完成。
func RequestRefund(order Order, existingPending *Refund, reason RefundReason) (refund Refund, created bool, err error) {
	// 先判定订单状态：不可退订单即使理由为空也应返回「不可退」，而不是索要理由。
	if order.Status != OrderPaid {
		return Refund{}, false, fmt.Errorf("%w: %s", ErrOrderNotRefundable, notRefundableReason(order.Status))
	}
	if existingPending != nil && existingPending.Status == RefundPendingApproval {
		if existingPending.OrderID != order.ID {
			return Refund{}, false, ErrRefundOrderMismatch
		}
		return *existingPending, false, nil
	}
	if strings.TrimSpace(string(reason)) == "" {
		return Refund{}, false, ErrReasonRequired
	}
	return Refund{
		OrderID:    order.ID,
		CustomerID: order.CustomerID,
		Reason:     reason,
		Status:     RefundPendingApproval,
	}, true, nil
}

// ApproveRefund 返回审批通过后的订单与退款单：订单变为 refunded，退款单变为 approved。
// 入参为值类型，不会被修改。
func ApproveRefund(order Order, refund Refund, decidedBy string) (Order, Refund, error) {
	if strings.TrimSpace(decidedBy) == "" {
		return order, refund, ErrDecidedByRequired
	}
	if refund.Status != RefundPendingApproval {
		return order, refund, ErrRefundNotPending
	}
	if refund.OrderID != order.ID {
		return order, refund, ErrRefundOrderMismatch
	}
	if order.Status != OrderPaid {
		return order, refund, fmt.Errorf("%w: %s", ErrOrderNotRefundable, notRefundableReason(order.Status))
	}
	order.Status = OrderRefunded
	refund.Status = RefundApproved
	refund.DecidedBy = decidedBy
	return order, refund, nil
}

// RejectRefund 返回驳回后的订单与退款单：退款单变为 rejected，订单状态不变。
func RejectRefund(order Order, refund Refund, decidedBy, rejectReason string) (Order, Refund, error) {
	if refund.Status != RefundPendingApproval {
		return order, refund, ErrRefundNotPending
	}
	if refund.OrderID != order.ID {
		return order, refund, ErrRefundOrderMismatch
	}
	if strings.TrimSpace(decidedBy) == "" {
		return order, refund, ErrDecidedByRequired
	}
	if strings.TrimSpace(rejectReason) == "" {
		return order, refund, ErrRejectReasonRequired
	}
	refund.Status = RefundRejected
	refund.RejectReason = rejectReason
	refund.DecidedBy = decidedBy
	return order, refund, nil
}

func notRefundableReason(status OrderStatus) string {
	switch status {
	case OrderPending:
		return "订单尚未支付，不可申请退款"
	case OrderShipped:
		return "订单已发货，仅已支付且未发货的订单支持仅退款"
	case OrderDelivered:
		return "订单已收货，不支持仅退款"
	case OrderCompleted:
		return "订单已完成，不可申请退款"
	case OrderRefunded:
		return "订单已退款，不可重复申请"
	default:
		return "订单当前状态不支持退款"
	}
}
