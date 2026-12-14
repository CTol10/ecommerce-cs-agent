# Ticket 02 — 领域类型与退款校验核心逻辑（TDD）

- Status: `ready-for-human`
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

- 2026-12-10：Agent 实现完成，分支 `feat/02-refund-domain`（stacked on `feat/01-scaffold`，commits `64f3294`、`87d30f3`）。
  - TDD：先写 17 个测试确认红（编译失败），实现后全绿；review 修复后 22 个测试全绿。
  - 验收结果：`go test ./internal/domain/...`、`go vet ./...`、`go build ./...` 通过；覆盖 order 全状态拒绝、待审批幂等、批准/驳回流转、订单不匹配、空理由/空审批人。
  - 独立 review（medium）：1 important（幂等短路未校验订单归属）+ 6 nit，除 CLAUDE.md 过期描述（用户未提交文件，未触碰）外全部修复。
  - low 复审：无发现。
  - 状态说明：按用户 2026-12-10 指示，依赖未 merge 的 ticket 通过 stacked branch 推进，全部 ticket 完成后统一人工审查与 merge。
- GitHub: issue #2, PR #10
