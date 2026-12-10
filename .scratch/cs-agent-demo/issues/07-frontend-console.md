# Ticket 07 — 客服后台（Console）

- Status: `ready-for-human`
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

- 2026-12-10：客服后台完成，分支 `feat/07-frontend-console`（stacked on `feat/06-frontend-chat`，commit `9a0a441` + review 修复）。
  - 实现：会话列表与详情（含顾客名、时间）、退款单列表与状态徽章、批准/驳回（驳回理由必填）、审批后刷新；路由 `/console`。
  - 验收：`npm run build`、`npm run lint` 通过；本地后端 + Vite 冒烟：经代理创建退款单 → 批准 → 订单 `refunded`。
  - 独立 review（medium）：2 important（会话切换慢响应覆盖、审批成功但刷新失败误报失败）+ 8 nit，除 CLAUDE.md（用户未提交文件）外全部修复。
  - 范围例外（已获用户当场指示）：本分支还包含 `AGENTS.md`（行为宪法）、`WORKFLOW.md`（Phase 7 增加 push + PR）、README 指针；这是用户明确要求的流程改造，不属于 ticket 07 的功能范围，统一 review 时请知悉。
  - 状态：stacked 推进，等待统一人工审查与 merge。
- GitHub: issue #7, PR pending
