# Spec：Agent 评估与版本对比（cs-agent 三期）

- Feature：`agent-eval`
- Issue：#27
- 状态：`ready-for-human`（Gate 1/2/3 已于 2026-12-16 人工确认；tickets 01–03 已发布为 #28–#30，进入实现）
- 创建日期：2026-12-16

## 1. 需求背景与目标

cs-agent 二期已补齐留痕（`agent_traces` + `prompt_fingerprint`），每轮处理可回溯；但「改动 prompt / 工具定义 / 上下文策略后效果变好还是变坏」仍只能靠人工聊几句主观判断。本期建立**确定性、可复现的离线评估基线**：固定评估场景集 + 确定性断言 + 可对比报告，覆盖 Mock 与真实 DeepSeek 两种模式，使 Agent 行为改动在合并前可量化对比。

本期只做「测量」，不做「自动改写 prompt」。LLM 打分（judge）作为后续独立需求。

## 2. 功能范围

### 2.1 范围内

- **评估场景集**：12–15 个固定场景（JSON 数据，随仓版本化；种子内容由实现方设计）。
- **评估执行器**：每个场景在独立临时 SQLite 上重放，复用 `Service.Handle`；支持 Mock 与真实 DeepSeek 两种模式。
- **确定性断言**：工具调用、回复规则、留痕错误、落库终态四类，失败给出期望 vs 实际。
- **报告与对比**：JSON + Markdown 报告落库；两份报告按场景 diff 出回归/修复/变化。
- **CLI 入口**：`go run ./cmd/eval`（`run` / `compare`）；文档与 Feature Map（F09）。

### 2.2 范围外（非目标）

- LLM-as-judge / 回复质量的语义打分。
- 自动改写 prompt / 工具定义（自进化动作本身）。
- 从生产 `agent_traces` 自动回放或自动生成场景。
- HTTP API、前端 UI、客服后台展示。
- CI 流水线集成、定时任务、并发执行。

## 3. 核心业务规则

### 3.1 评估场景

- 场景是**数据**：`backend/internal/eval/scenarios/*.json`，通过 `//go:embed` 打入 CLI，随仓库版本化。
- **独立隔离**：每个场景新建临时 SQLite（`store.Open` 自动迁移 + 种子数据），场景间不共享状态；运行不读写 `backend/data.db`。
- 字段：`id`（唯一，kebab-case）、`title`、`category`（`inquiry` / `refund` / `target` / `idempotency` / `long-conversation` / `error-path`）、`modes`（缺省 `["mock","live"]`）、`customer_id`、`inject`（可选：`llm_error` | `stream_error`）、`turns`（`user`、可选 `expect`、可选 `tolerate_error`）、`expect_state`（可选）。
- 执行：为 `customer_id` 创建会话；按顺序调用 `Service.Handle`（回复取返回值）。`tolerate_error: false`（默认）时 `Handle` 返回错误即场景失败；`true` 时记录错误并继续。每轮结束读取该会话最新 trace/steps 供断言。
- 注入：用包装的 `LLMClient` 模拟——`llm_error` 使 `Chat` 返回错误；`stream_error` 使首轮 `Recv` 返回非 EOF 错误。注入场景必须 `modes: ["mock"]`。
- 模式：`mock` 用 `agent.NewMockClient()`；`live` 用 `.env`/环境变量配置的真实客户端。当前模式不在 `modes` 中 → 记 `skipped`（不失败），报告注明原因。`live` 缺 `DEEPSEEK_API_KEY` 时整次运行报错退出（非 0），不产报告。
- **种子场景覆盖**（12–15 个，具体输入与断言随实现票落地）：
  - 询单：本人订单状态、他人订单归属拒绝、商品查询、退款政策。
  - 退款：已支付成功建单、非 `paid` 拒绝、部分退款/退货退款拒绝、缺理由追问不建单。
  - 聚焦订单：模糊指代 → pending 且未确认不建单；肯定语确认 → 生效；点名他单作废 pending / 提问不切换。
  - 幂等：同订单重复申请仅一张 `pending_approval`。
  - 长会话：超过窗口阈值后关键信息不丢（`modes: ["mock"]`，避免真实模式高轮次成本）。
  - 错误路径：LLM 错误 / 流中断后 trace `error` 非空（`modes: ["mock"]`）。

### 3.2 确定性断言

只做代码规则判定，不调用模型：

1. **工具调用**（按轮）：`tools_must_call`（`name` + 可选 `args_contains` 对 trace `tool_args` 解析后的 JSON 做子集匹配；顺序不敏感）与 `tools_must_not_call`（工具名集合）。
2. **回复规则**（按轮）：`reply_contains`（全部子串命中，忽略大小写）与 `reply_not_contains`（任一命中即失败）。
3. **留痕**（按轮）：`trace_error_nonempty`（本轮 trace 的 `error` 应为空 / 非空）。
4. **落库终态**（场景级 `expect_state`）：`orders`（订单号 → 状态）、`refunds`（期望存在的退款单 `order_no` + `status` 列表；空数组=无退款单）、`target`（`target_order_no` / `pending_order_no`）；省略字段不断言。

每条断言记录 `kind / expected / actual / passed`；失败在报告展示期望与实际。

### 3.3 报告

- `run` 在 `--out` 目录（默认 `../docs/eval/reports`，相对 `backend/` 工作目录）写同名 `.json` 与 `.md`，文件名 `<UTC 时间戳 YYYYMMDDTHHMMSSZ>-<mode>`。
- JSON 含 `schema_version`、运行元数据（`run_at`、`mode`、`model`、`prompt_fingerprint`，后两者取自本次 trace）、`summary`（total/passed/failed/skipped/duration_ms）与逐场景结果（状态、耗时、每轮 `user`/`reply`/`handle_error`/工具调用/trace 错误/断言明细）。
- Markdown 为人工速览：汇总表 + 失败场景断言明细。
- 报告只含种子数据与模型回复，不写任何密钥或环境变量值。

### 3.4 版本对比（compare）

- 输入两份 `run` 生成的 JSON 报告（base / head），输出 Markdown：
  - 元数据差异：mode、model、prompt_fingerprint；
  - 场景状态迁移：回归（passed→failed）、修复（failed→passed）、新增 / 移除 / 跳过变化；
  - 回归与修复场景附首条失败断言摘要。
- 对比只报告不改退出码（正常 0）；输入不可读或 `schema_version` 不符返回非 0。

## 4. 关键交互与流程

```
【run】
加载并校验嵌入场景集 → 选模式(client) → 逐场景:
  新建临时 SQLite(迁移+种子) → CreateConversation(customer_id)
  → 逐轮 Handle(user) [可注入错误] → 读最新 trace/steps
  → 评估逐轮断言 → 结束时评估 expect_state
  → 清理临时库
→ 汇总 → 写 JSON + Markdown 报告 → 退出码(0/1)

【compare】
读 base.json + head.json → 校验 schema_version
→ 元数据 diff → 场景状态迁移 → 输出 Markdown(stdout 或 --out)
```

## 5. 技术方案

### 5.1 文件布局

- `backend/internal/eval/`：场景类型与嵌入加载/校验、执行器、断言评估、报告读写、compare（纯函数 + 薄 I/O）。
- `backend/internal/eval/scenarios/*.json`：种子评估场景集。
- `backend/cmd/eval/main.go`：CLI（`run` / `compare`）。
- `docs/eval/README.md`：用法、报告约定、何时重跑；`docs/eval/reports/`：产出的报告（随库版本化供对比）。
- `docs/feature-map/f09-agent-eval.md` + README 索引。

### 5.2 CLI 契约

```text
cd backend
go run ./cmd/eval run --mode mock|live [--out ../docs/eval/reports]
go run ./cmd/eval compare --base <base.json> --head <head.json> [--out <diff.md>]
```

- `run`：退出码 0 = 所有非 skipped 场景通过；1 = 存在失败或配置/加载错误（含 live 缺 key）。stdout 打印汇总表。
- `compare`：默认打印 Markdown 到 stdout；`--out` 时写文件。

### 5.3 代码

- 不改业务代码路径（`service.go` / `domain` / `api` / `frontend`）与数据库表结构；执行器只经现有公开 API 驱动：`store.Open`、`agent.NewService`、`Service.Handle`、`ListTracesByConversation` / `ListTraceSteps`、`GetOrderByNo`、`ListRefunds`、`GetConversationTarget`。
- 纯函数（场景校验、断言评估、compare 格式化）以表驱动单测覆盖；场景加载校验（重复 id、非法 mode/category、空 `turns` 等坏数据）有单测；引用的顾客/订单不存在在运行时作为场景失败明确报出。

## 6. 验收标准（可验证）

- **AC1** 在 `backend/` 执行 `go run ./cmd/eval run --mode mock`，嵌入场景集（12–15 个）全部运行，默认目录生成同名 `.json` 与 `.md` 报告；全部通过时退出码 0，stdout 汇总与报告一致。
- **AC2** 每个场景使用独立临时数据库、互不影响，运行结束不修改 `backend/data.db`；加载器拒绝重复 id、非法字段、空 `turns` 等坏数据并报错。
- **AC3** 四类断言均可触发失败并在报告中给出期望 vs 实际；对本仓库当前 main 的 Mock 实现跑种子场景 0 失败。
- **AC4** `llm_error` / `stream_error` 注入场景 trace 落库且 `error` 非空、断言通过；这两类场景在 live 模式记 skipped。
- **AC5** `live` 模式运行同一场景集（mock-only 跳过），报告记录真实模型名与 `prompt_fingerprint`；缺 key 时明确报错、非 0 退出且不产生半成品报告。
- **AC6** `compare` 正确列出回归、修复、新增/移除/跳过变化与元数据差异（含 fingerprint / model）；同一份报告自对比输出无变化。
- **AC7** 既有验收不回归：`go test ./...`、`go vet ./...` 通过；不改变业务行为与前端。
- **AC8** 文档落地：`docs/eval/README.md`（用法与报告约定）、`docs/feature-map/f09-agent-eval.md` 与 README 索引、`GLOSSARY.md` 新术语。

## 7. 非功能要求

- 不引入新运行时依赖（标准库 + 现有 chi/sqlite）。
- 确定性：同一 Mock 版本重复运行，报告除时间戳/耗时外一致。
- Mock 场景单跑毫秒级；串行执行，便于排查。
- 报告体积受控：保留断言所需字段与回复原文，不落完整 trace 原文。

## 8. 安全与约束（对齐 WORKFLOW.md）

- 不修改退款/订单状态机、聚焦守卫、Agent 行为与数据库 schema；不触发「资金安全 TDD 先行」门禁，但断言评估器与 compare 等纯逻辑仍以单测/TDD 覆盖。
- 评估只操作临时 SQLite，不读写 `backend/data.db`。
- `live` 模式产生真实模型调用费用，只能由人手动执行；报告与日志不得输出 API key。
- 报告只含种子顾客/订单（虚构演示数据），不含真实用户数据。
