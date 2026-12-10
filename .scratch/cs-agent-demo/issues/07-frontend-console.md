# Ticket 07 — 客服后台（Console）

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 05

## 目标
实现人类客服的管理界面：查看会话、审批退款单。

## 范围
`frontend/src`：
- 会话列表 + 会话详情。
- 退款单列表（按 `pending_approval/approved/rejected` 展示）。
- 退款单审批：批准 / 驳回（附理由）；审批后状态与订单状态即时更新。

## 模块
`frontend/src`。

## 依赖
05（接口契约）。

## 验收标准
- 能看到会话与退款单；批准→订单 `refunded`，驳回→`rejected`，界面更新正确。
- `npm run build` 通过。

## 测试要求
构建通过 + 手动联调（后续在 08 统一端到端验收）。

## Comments
- GitHub: issue #7, PR pending
