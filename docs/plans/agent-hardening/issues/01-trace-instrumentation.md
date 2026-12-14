# Ticket 01 — Agent 留痕（结构化 trace 落库）

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: —

## 目标

每次 `Handle` 处理一轮顾客消息时，把处理过程结构化写入 SQLite（`agent_traces` + `agent_trace_steps`），覆盖成功与错误路径，为人工排查与未来评估数据集提供原料。

## 范围

- `backend/internal/store`：
  - `store.go`：`migrate()` 新增 `agent_traces`、`agent_trace_steps` 两表（schema 见 spec §5.1）。
  - `models.go`：新增 `AgentTrace`、`AgentTraceStep` 类型。
  - `repo.go`：新增 `CreateTrace(ctx, trace)`、`AddTraceStep(ctx, step)`（返回自增 id）。
- `backend/internal/agent/service.go`：
  - `Handle` 进入 LLM 循环前生成 `trace_id`（唯一字符串，如 `crypto/rand` hex）与 `prompt_fingerprint`（FNV-1a 64 对「静态 system prompt 模板 + `toolDefinitions()` 序列化」取 16 位 hex，**不含**动态值）。
  - 记录 `started_at`；每执行一次工具（`runTool`）记录一条 step（step_no/tool_name/tool_args/tool_result/duration_ms）。
  - 轮末（含所有 `return reply.String(), err` 的早退路径）落库 trace：`reply_message_id`（`AddMessage` 返回值）、`error`、`ended_at`、`duration_ms`、`model`。
  - `persistPartial` 改为返回落库的 `store.Message`（及 error），供错误/流中断路径记录 `reply_message_id`。
  - 留痕写库为 best-effort：失败仅 `log.Printf` 告警，不改变 `Handle` 对外返回。
- `backend/internal/agent`：新增 fingerprint 计算的纯函数，供单测。

## 模块

`backend/internal/store`、`backend/internal/agent`。

## 依赖

cs-agent 首期（已落地，PR #19）；无新增前置。

## 验收标准

- 一轮询单/退款处理后：`agent_traces` 恰 1 条；`agent_trace_steps` 条数 = 本轮回合执行的工具次数；`tool_args`/`tool_result` 与 `runTool` 入参/返回值一致。
- 同一模板两次不同订单的对话，`prompt_fingerprint` 相等；改动任一工具定义（如描述文本）后再跑，指纹变化。
- 注入一个返回错误的 `LLMClient` 时，trace 仍落库且 `error` 非空、`duration_ms ≥ 0`；emit 报错（模拟客户端断开）同理。
- 留痕写库失败不改变 `Handle` 返回值（best-effort 语义）。
- `go test ./...`、`go vet`、`gofmt -l` 干净；既有测试不回归。

## 测试要求

- `store`：新表迁移 + repository 单测（创建 trace、追加 step、外键/字段往返）。
- `agent`：`prompt_fingerprint` 单测（稳定性 + 工具定义变更敏感性）；`service` 集成测试——mock 退款轮产 trace + step 齐全；错误 `LLMClient` 产 trace 且 `error` 非空；`persistPartial` 返回落库消息。

## Comments

- 分支：`feat/01-agent-traces`（base `main`）。
- 2026-12-14：Gate 2/3 人工确认通过，置 `ready-for-agent`，开分支 Coding。
- 刻意不做的：`slog`/OpenTelemetry/traceID 跨层注入、留痕查询 API/UI、原始 DeepSeek payload——均为后续票（见 spec §2.2）。