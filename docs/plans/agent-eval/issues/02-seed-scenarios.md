# Ticket 02 — 种子评估场景集

- Issue: #29
- Status: `ready-for-human`
- Type: `task`
- Blocked by: 01

## 目标

落地 12–15 个固定评估场景（JSON 数据），覆盖 spec §3.1 列出的询单 / 退款 / 聚焦订单 / 幂等 / 长会话 / 错误路径六类，使 Mock 模式全量通过形成基线。

## 范围

- `backend/internal/eval/scenarios/*.json`：种子场景集（12–15 个，id kebab-case 唯一，含 title / category / modes / customer_id / turns / expect / expect_state），覆盖：
  - 询单：本人订单状态、他人订单归属拒绝、商品查询、退款政策。
  - 退款：已支付成功建单、非 `paid` 拒绝、部分退款 / 退货退款拒绝、缺理由追问不建单。
  - 聚焦订单：模糊指代 → pending 且未确认不建单；肯定语确认 → 生效；点名他单作废 pending / 提问不切换。
  - 幂等：同订单重复申请仅一张 `pending_approval`。
  - 长会话（`modes: ["mock"]`）：超过窗口阈值后仍能正确查询 / 锁定订单。
  - 错误路径（`modes: ["mock"]`）：`llm_error` 与 `stream_error` 各至少一个，断言 trace `error` 非空。
  - 断言只依据事实（订单号、状态词、工具与参数、落库状态），保证 live 模式也成立；具体输入文本与断言由实现方按现有 Mock / 工具行为设计。
- `backend/internal/eval/embed.go`（新文件）：`//go:embed scenarios/*.json` 暴露 `EmbeddedScenarios() ([]Scenario, error)`。
- `backend/internal/eval/scenarios_test.go`：嵌入场景加载校验通过；场景数 12–15；覆盖全部 category；mock-only 标注正确；用 runner 在 mock 模式跑全量种子场景，结果 0 失败。

## 模块

`backend/internal/eval`（场景数据 + 嵌入加载 + 测试）。

## 依赖

01（场景模型、执行器与断言库）。

## 验收标准

- 种子场景 12–15 个，覆盖 spec §3.1 六类与所有列出的行为点；每个场景有明确 `id` / `title` / `category` 与至少一条断言。
- `go test ./internal/eval/...` 中「种子场景 mock 全量运行 0 失败」通过；mock 模式下无 skipped。
- 场景断言有判别力：对 1–2 个场景做负向验证（改期望状态或工具名会失败），确认断言不是空转。
- 不改业务代码与 schema；`go test ./...` 全绿。

## 测试要求

- 场景加载校验测试；种子场景全量 mock 运行测试（0 失败、mock 模式无 skipped）；覆盖度断言（category 集合、数量范围、mock-only 集合）。

## Comments

- 分支：待建（基于 ticket 01 分支或 main，见 ticket 01 合并后调整）。
- 2026-12-16：Gate 3 待人工确认（tickets 已拆分并发布为 issue）。
