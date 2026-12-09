# Ticket 02 — 领域类型与退款校验核心逻辑（TDD）

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 01

## 目标
定义订单/退款领域类型与状态机，并实现退款校验与状态流转核心逻辑。**资金安全相关，TDD 先行。**

## 范围
`backend/internal/domain` 包：
- 类型：`OrderStatus`（pending/paid/shipped/delivered/completed/refunded）、`RefundStatus`（pending_approval/approved/rejected）、`RefundReason`、`Order`、`Refund`。
- `ValidateRefund(order Order, existingPending *Refund) (ok bool, reason string)`：仅 `status=paid` 可退；已有 `pending_approval` 退款单则返回已有单（幂等）。
- 状态流转纯函数：`ApproveRefund`（订单→refunded，退款单→approved）、`RejectRefund`（退款单→rejected，订单不变）。

## 模块
`backend/internal/domain`。

## 依赖
02 依赖 01（在已有后端骨架内新建包）。

## 验收标准
- `paid` 订单 → 可退；`pending/shipped/delivered/completed/refunded` → 不可退，且返回明确理由。
- 存在 `pending_approval` 退款单时再次申请 → 返回已有单，不新建。
- 批准后订单 `refunded`；驳回后订单状态不变。

## 测试要求
**TDD 强制**：`go test ./internal/domain/...` 全绿，覆盖上述三条 AC 及边界。

## Comments
