package domain

import (
	"errors"
	"strings"
	"testing"
)

func paidOrder() Order {
	return Order{
		ID:         1,
		OrderNo:    "ORD-1001",
		CustomerID: 10,
		Status:     OrderPaid,
		TotalCents: 12900,
	}
}

func pendingRefund(order Order, reason RefundReason) *Refund {
	return &Refund{
		ID:         100,
		OrderID:    order.ID,
		CustomerID: order.CustomerID,
		Reason:     reason,
		Status:     RefundPendingApproval,
	}
}

func TestValidateRefundPaidOrderAllowed(t *testing.T) {
	ok, reason := ValidateRefund(paidOrder(), nil)
	if !ok {
		t.Fatalf("expected paid order to be refundable, got reason %q", reason)
	}
	if reason != "" {
		t.Fatalf("expected empty reason when allowed, got %q", reason)
	}
}

func TestValidateRefundRejectsEveryNonPaidStatus(t *testing.T) {
	statuses := []OrderStatus{
		OrderPending,
		OrderShipped,
		OrderDelivered,
		OrderCompleted,
		OrderRefunded,
	}
	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			order := paidOrder()
			order.Status = status
			ok, reason := ValidateRefund(order, nil)
			if ok {
				t.Fatalf("expected status %q to be non-refundable", status)
			}
			if strings.TrimSpace(reason) == "" {
				t.Fatalf("expected a clear reason for status %q", status)
			}
		})
	}
}

func TestValidateRefundExistingPendingBlocksNewRequest(t *testing.T) {
	order := paidOrder()
	ok, reason := ValidateRefund(order, pendingRefund(order, ReasonProductIssue))
	if ok {
		t.Fatal("expected a second request to be rejected while a pending refund exists")
	}
	if !strings.Contains(reason, "待审批") {
		t.Fatalf("expected reason to mention the pending refund, got %q", reason)
	}
}

func TestValidateRefundRejectedRefundDoesNotBlock(t *testing.T) {
	order := paidOrder()
	decided := pendingRefund(order, ReasonProductIssue)
	decided.Status = RefundRejected
	if ok, reason := ValidateRefund(order, decided); !ok {
		t.Fatalf("expected rejected refund not to block a new request, got reason %q", reason)
	}
}

func TestValidateRefundIgnoresMismatchedPendingRefund(t *testing.T) {
	order := paidOrder()
	other := paidOrder()
	other.ID = 2
	ok, reason := ValidateRefund(order, pendingRefund(other, ReasonProductIssue))
	if !ok {
		t.Fatalf("expected another order's pending refund not to block this order, got reason %q", reason)
	}
}

func TestRequestRefundCreatesPendingRefund(t *testing.T) {
	order := paidOrder()
	refund, created, err := RequestRefund(order, nil, ReasonNoLongerWanted)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created {
		t.Fatal("expected a new refund to be created")
	}
	if refund.OrderID != order.ID || refund.CustomerID != order.CustomerID {
		t.Fatalf("refund not linked to order: %+v", refund)
	}
	if refund.Status != RefundPendingApproval {
		t.Fatalf("expected pending_approval status, got %q", refund.Status)
	}
	if refund.Reason != ReasonNoLongerWanted {
		t.Fatalf("expected reason preserved, got %q", refund.Reason)
	}
}

func TestRequestRefundReturnsExistingPendingRefund(t *testing.T) {
	order := paidOrder()
	existing := pendingRefund(order, ReasonProductIssue)
	refund, created, err := RequestRefund(order, existing, ReasonOther)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created {
		t.Fatal("expected no new refund to be created for an idempotent request")
	}
	if refund.ID != existing.ID || refund.Status != existing.Status {
		t.Fatalf("expected existing refund returned, got %+v", refund)
	}
}

func TestRequestRefundRequiresReason(t *testing.T) {
	if _, _, err := RequestRefund(paidOrder(), nil, "  "); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("expected ErrReasonRequired, got %v", err)
	}
}

func TestRequestRefundRejectsNonPaidOrder(t *testing.T) {
	order := paidOrder()
	order.Status = OrderShipped
	if _, _, err := RequestRefund(order, nil, ReasonOther); !errors.Is(err, ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable, got %v", err)
	}
}

func TestRequestRefundStatusCheckPrecedesReasonCheck(t *testing.T) {
	order := paidOrder()
	order.Status = OrderShipped
	if _, _, err := RequestRefund(order, nil, ""); !errors.Is(err, ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable before ErrReasonRequired, got %v", err)
	}
}

func TestRequestRefundRejectsMismatchedPendingRefund(t *testing.T) {
	order := paidOrder()
	other := paidOrder()
	other.ID = 2
	if _, _, err := RequestRefund(order, pendingRefund(other, ReasonProductIssue), ReasonOther); !errors.Is(err, ErrRefundOrderMismatch) {
		t.Fatalf("expected ErrRefundOrderMismatch, got %v", err)
	}
}

func TestApproveRefundRefundsOrder(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	newOrder, newRefund, err := ApproveRefund(order, refund, "agent-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newOrder.Status != OrderRefunded {
		t.Fatalf("expected order refunded, got %q", newOrder.Status)
	}
	if newRefund.Status != RefundApproved {
		t.Fatalf("expected refund approved, got %q", newRefund.Status)
	}
	if newRefund.DecidedBy != "agent-01" {
		t.Fatalf("expected decided_by recorded, got %q", newRefund.DecidedBy)
	}
	// 值语义：入参不被修改。
	if order.Status != OrderPaid || refund.Status != RefundPendingApproval {
		t.Fatal("approve must not mutate its inputs")
	}
}

func TestApproveRefundRejectsNonPendingRefund(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	refund.Status = RefundRejected
	if _, _, err := ApproveRefund(order, refund, "agent-01"); !errors.Is(err, ErrRefundNotPending) {
		t.Fatalf("expected ErrRefundNotPending, got %v", err)
	}
}

func TestApproveRefundRejectsNonPaidOrder(t *testing.T) {
	order := paidOrder()
	order.Status = OrderShipped
	refund := *pendingRefund(order, ReasonProductIssue)
	if _, _, err := ApproveRefund(order, refund, "agent-01"); !errors.Is(err, ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable, got %v", err)
	}
}

func TestApproveRefundRejectsMismatchedOrder(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	order.ID = 2
	if _, _, err := ApproveRefund(order, refund, "agent-01"); !errors.Is(err, ErrRefundOrderMismatch) {
		t.Fatalf("expected ErrRefundOrderMismatch, got %v", err)
	}
}

func TestApproveRefundRequiresDecidedBy(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	if _, _, err := ApproveRefund(order, refund, ""); !errors.Is(err, ErrDecidedByRequired) {
		t.Fatalf("expected ErrDecidedByRequired, got %v", err)
	}
}

func TestRejectRefundKeepsOrderUnchanged(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	newOrder, newRefund, err := RejectRefund(order, refund, "agent-01", "不符合退款条件")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newOrder.Status != OrderPaid {
		t.Fatalf("expected order unchanged, got %q", newOrder.Status)
	}
	if newRefund.Status != RefundRejected {
		t.Fatalf("expected refund rejected, got %q", newRefund.Status)
	}
	if newRefund.RejectReason != "不符合退款条件" {
		t.Fatalf("expected reject reason recorded, got %q", newRefund.RejectReason)
	}
	if newRefund.DecidedBy != "agent-01" {
		t.Fatalf("expected decided_by recorded, got %q", newRefund.DecidedBy)
	}
}

func TestRejectRefundRequiresRejectReason(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	if _, _, err := RejectRefund(order, refund, "agent-01", "  "); !errors.Is(err, ErrRejectReasonRequired) {
		t.Fatalf("expected ErrRejectReasonRequired, got %v", err)
	}
}

func TestRejectRefundRejectsNonPendingRefund(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	refund.Status = RefundApproved
	if _, _, err := RejectRefund(order, refund, "agent-01", "reason"); !errors.Is(err, ErrRefundNotPending) {
		t.Fatalf("expected ErrRefundNotPending, got %v", err)
	}
}

func TestRejectRefundRejectsMismatchedOrder(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	order.ID = 2
	if _, _, err := RejectRefund(order, refund, "agent-01", "reason"); !errors.Is(err, ErrRefundOrderMismatch) {
		t.Fatalf("expected ErrRefundOrderMismatch, got %v", err)
	}
}

func TestRejectRefundRequiresDecidedBy(t *testing.T) {
	order := paidOrder()
	refund := *pendingRefund(order, ReasonProductIssue)
	if _, _, err := RejectRefund(order, refund, "  ", "reason"); !errors.Is(err, ErrDecidedByRequired) {
		t.Fatalf("expected ErrDecidedByRequired, got %v", err)
	}
}
