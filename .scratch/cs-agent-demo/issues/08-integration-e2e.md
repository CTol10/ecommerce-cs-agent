# Ticket 08 — 端到端联调与验收

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 06, 07

## 目标
前后端全链路联调，完成 spec §6 的 AC1–AC10 端到端验收。

## 范围
- 全链路：顾客询单、退款申请、客服审批、状态更新。
- 两种模式验收：无 key（mock）、（可选）配置 `DEEPSEEK_API_KEY`（真实 LLM）。
- 完善 `README.md`：启动步骤、环境变量、两种模式说明。

## 模块
全局。

## 依赖
06、07。

## 验收标准
- AC1–AC10 全部满足。
- 无 key 时 mock 跑通询单 + 退款全流程。
- README 可复现启动步骤。

## 测试要求
端到端冒烟清单 + 手动验收（含退款审批闭环）。

## Comments
- GitHub: issue #8 (not started; blocked by #6, #7)
