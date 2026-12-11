# F05 客服审批（批准/驳回）

## 目标

客服在后台对退款单做人工审批：批准 → 退款单 `approved` + 订单 `refunded`；驳回 → 退款单 `rejected` + 订单不变。

## 入口

- 页面：`/console`（`frontend/src/ConsolePage.tsx`）。
- HTTP：`POST /api/refunds/{id}/approve`、`POST /api/refunds/{id}/reject`。

## 代码

- `backend/internal/api/handlers.go`：`handleApproveRefund`、`handleRejectRefund`。
- `backend/internal/domain/refund.go`：`ApproveRefund`、`RejectRefund`。
- `backend/internal/store/repo.go`：`ApproveRefund`、`RejectRefund`、`ListRefunds`。
- `backend/internal/api/dto.go`：`refundDTO`。

## 规则

- 仅 `pending_approval` 可审批；重复审批返回 409。
- 批准后订单 `paid → refunded`；驳回必须填写理由，订单保持 `paid`。
- `decided_by` 由前端传入（演示用途，无鉴权）。

## 测试

- `backend/internal/domain/refund_test.go`、`backend/internal/store/store_test.go`、`backend/internal/api/api_test.go`、`api/e2e_test.go`（AC5）。

## Spec / Ticket / 文档

- spec §3.2；ticket 02、05、07；`docs/api.md`、`docs/e2e-checklist.md`。