# Ticket 08 — 端到端联调与验收

- Status: `ready-for-human`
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

- 2026-12-11：端到端验收与文档完成，分支 `feat/08-integration-e2e`（stacked on `feat/07-frontend-console`，commits `430f218` + `2c02644`）。
  - 实现：新增 `backend/internal/api/e2e_test.go`（3 个 API 级全链路测试：询单+退款+批准、驳回、不可退负分支）；新增 `docs/e2e-checklist.md`（AC1–AC10 映射、种子数据、重置步骤、手动冒烟清单、可选 AC8 步骤）；重写 `README.md`（启动、环境变量、Mock/DeepSeek 两种模式、种子数据、命令、故障排查）。
  - 验证：`go test ./... -count=1`、`go vet ./...`、`go build ./...`、`npm run lint`、`npm run build` 全部通过；e2e 3/3 通过；真实进程 Mock 冒烟（临时 DB，`:18081`）跑通 AC1/2/3/4/5，日志 `LLM: mock mode`，批准后 `ORD-1001` 变为 `refunded`。
  - 独立双轴 review（Standards + Spec）：已修复 SSE 分片断言、重复断言 helper、AC10 过度声明、DB 重置路径、种子表重复、文件尾换行；wire 状态字面量作为契约断言保留。复核后两轴 findings 均已 resolved。
  - 未执行：AC8 真实 LLM（无 `DEEPSEEK_API_KEY`，checklist 第八节为可选步骤）；浏览器人工验收（AC1/AC5/AC10 的 UI 部分）待人工按 checklist 勾选，Agent 未声称已完成。
  - 已知限制：`/console` 跨标签页不自动刷新，需手动刷新，已文档化。
  - 状态：等待统一人工审查与 merge。
- GitHub: issue #8, PR #16
