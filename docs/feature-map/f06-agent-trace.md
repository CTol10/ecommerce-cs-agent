# F06 Agent 留痕（trace 落库）

每轮顾客消息处理后，把 Agent 的处理过程结构化落 SQLite（`agent_traces` + `agent_trace_steps`），供人工排查与未来评估数据集使用。纯旁路：不暴露 API/UI，不影响回复。

## 目标

- 一轮 `Handle` 一条 trace；一轮内每次工具调用一条 step。
- 覆盖成功与错误路径（LLM 失败、流中断、emit 断开、落库失败），错误写入 `error` 字段。
- `prompt_fingerprint` 对「静态 system prompt 模板 + 工具定义」求 FNV-1a 64（16 位 hex），用于未来对比改 prompt/工具前后的效果；**不含**每轮动态值。

## 入口

- 无用户入口：留痕仅写 SQLite；读取用 `store.ListTracesByConversation` / `ListTraceSteps`。
- 表：`agent_traces`、`agent_trace_steps`（`store/store.go` schema）。

## 代码

- `backend/internal/agent/trace.go`：`newTraceID`、`promptFingerprint`、`clientModel`、`traceRecorder.addStep`、`Service.flushTrace`。
- `backend/internal/agent/service.go`：`Handle` 具名返回 + `defer flushTrace`（覆盖全部早退路径）、工具循环计时、`persistPartial` 返回落库消息、`systemPromptTemplate` 常量。
- `backend/internal/store/models.go`：`AgentTrace`（`ReplyMessageID` 为 `sql.NullInt64`）、`AgentTraceStep`。
- `backend/internal/store/repo.go`：`CreateTrace`、`AddTraceStep`、`ListTracesByConversation`、`ListTraceSteps`。

## 规则

- 留痕是 best-effort：写库失败只 `log.Printf` 告警，不改变 `Handle` 返回值；落库用独立 3s 超时上下文（`Handle` 的 ctx 可能已取消）。
- 只引用消息 ID，不复制消息原文；不落原始 DeepSeek payload；不引入新敏感字段。
- `tool_args` 与实际执行入参一致（空参数归一化为 `{}`，见 `toolArgs`）。
- 动态值（顾客名、聚焦订单号）不参与指纹，保证同一模板跨轮稳定。

## 测试

- `backend/internal/agent/trace_test.go`：指纹稳定性/敏感性、mock 退款轮 1 trace + step 一一对应、错误客户端留痕、emit 断开留痕、`persistPartial` 返回值。
- `backend/internal/store/store_test.go`：trace/step 往返、可空 `reply_message_id`、step 外键约束。

## Spec / Ticket / 文档

- `docs/plans/agent-hardening/spec.md` §3.1/§5.1、AC1/AC2；ticket `docs/plans/agent-hardening/issues/01-trace-instrumentation.md`；`GLOSSARY.md`「留痕」。