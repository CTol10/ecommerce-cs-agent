# Ticket 01 — 评估内核（场景模型、执行器、断言与报告）

- Issue: #28
- Status: `ready-for-human`
- Type: `task`
- Blocked by: —

## 目标

提供 `backend/internal/eval` 评估库：评估场景模型与加载校验、隔离执行器（临时 SQLite + Mock/注入客户端）、四类确定性断言评估、报告读写与版本对比；不依赖 CLI 与种子场景即可独立单测。

## 范围

- `backend/internal/eval/scenario.go`（新文件）：
  - `Scenario` / `Turn` / `Expect` / `ExpectState` 等结构体，字段与 spec §3.1/§3.2 一致（JSON tag 用 snake_case）；`category`（inquiry/refund/target/idempotency/long-conversation/error-path）、`modes`（缺省 mock+live）、`inject`（空/llm_error/stream_error）。
  - `LoadScenarios(fsys fs.FS, pattern string) ([]Scenario, error)`：解析 JSON 并校验——id 唯一且 kebab-case、title/category/modes/turns 非空、mode/inject 合法、turn.user 非空、inject 场景必须仅 mock 模式；返回带场景 id 的聚合错误。
- `backend/internal/eval/runner.go`（新文件）：
  - `Run(ctx, options) (Report, error)`：逐场景新建临时 SQLite（`store.Open` 迁移 + 种子，结束后关闭并删除；绝不触碰 `data.db`）→ `CreateConversation(customer_id)` → 按 `turns` 顺序调用 `Service.Handle`（emit 传 nil）。
  - 客户端：mock → `agent.NewMockClient()`；live → 注入的 `LLMClient` 工厂；`inject` 用包装 `LLMClient`（`llm_error` 使 `Chat` 返回错误；`stream_error` 使首轮 `Recv` 返回非 EOF 错误）。
  - `tolerate_error` 控制 `Handle` 返回错误时场景失败还是记录后继续。
  - 每轮后取该会话最新 trace 与 steps（`ListTracesByConversation` / `ListTraceSteps`）供断言与报告；`model` / `prompt_fingerprint` 从 trace 提取。
- `backend/internal/eval/assert.go`（新文件）：纯函数评估四类断言（工具调用 `tools_must_call` 含 `args_contains` 子集匹配、`tools_must_not_call`、`reply_contains` / `reply_not_contains` 忽略大小写、`trace_error_nonempty`、场景级 `expect_state` 的 orders / refunds / target），产物 `AssertionResult{Kind, Expected, Actual, Passed}`。
- `backend/internal/eval/report.go`（新文件）：`Report` / `ScenarioResult` / `TurnResult`（JSON `schema_version: 1`，字段见 spec §3.3）；`WriteReport(outDir, report)` 写 `<UTC yyyymmddTHHMMSSZ>-<mode>.json` 与同名 `.md`；`FormatMarkdown(report)`。
- `backend/internal/eval/compare.go`（新文件）：`Compare(base, head Report) (string, error)` 输出 Markdown：元数据差异（mode/model/prompt_fingerprint）、回归/修复/新增/移除/跳过变化；回归与修复附首条失败断言摘要；`schema_version` 不符报错。
- 测试（`*_test.go`）：表驱动覆盖场景校验坏数据、四类断言通过与失败、compare 各迁移与自对比无变化、runner 用内联小场景跑 mock 流程 + 注入 `llm_error` / `stream_error` 留痕断言 + `expect_state` 断言 + 临时库隔离（测试期间不动 `backend/data.db`）。

## 模块

`backend/internal/eval`（仅新增，不改现有业务代码与表结构）。

## 依赖

无（二期留痕 / 上下文窗口 / 会话恢复已在 main）。种子场景集与 CLI 见 ticket 02/03。

## 验收标准

- 加载校验、断言评估、报告格式化、compare 四个纯逻辑部件有表驱动单测；`go test ./internal/eval/...` 通过。
- 用内联场景驱动 runner：mock 成功路径产出完整 Report（trace 工具调用、断言明细、耗时、model、fingerprint）；`llm_error`、`stream_error` 场景 trace `error` 非空且断言可判定；`expect_state` 能断言订单状态、退款单列表、target/pending 并给出期望 vs 实际。
- 报告写入指定目录后 JSON 可被 `Compare` 重新读入；同一报告自对比输出「无变化」。
- 不改动 `service.go` / `domain` / `api` / 前端 / schema；`go test ./...`、`go vet ./...` 全绿。

## 测试要求

- 纯逻辑（校验 / 断言 / compare / 格式化）TDD 先行，表驱动。
- runner 集成测试使用临时目录建库并在结束后清理；不读写仓库内 `data.db`。

## Comments

- 分支：`feat/01-eval-core`（基于 `docs/agent-eval-spec`，stacked on 文档 PR #31；#31 合并后 rebase 并将 base 调整为 `main`）。
- 2026-12-16：Gate 2/3 人工确认通过，置 `ready-for-agent`，开分支 Coding。
- 2026-12-16：实现完成并提交双轴 review；测试 `go test ./...` / `go vet ./...` / `gofmt` 全通过，复审 Gate 5 通过。PR #32：https://github.com/CTol10/ecommerce-cs-agent/pull/32 。置 `ready-for-human` 待人工审批 Merge。
