# F07 上下文窗口（规则截断 + 事实块）

送入模型的历史消息按确定性规则裁剪（最近 20 条且 ≤8000 字符），被截断部分抽取「事实块」注入 system prompt，长会话不再击穿模型上下文；资金安全不依赖历史文本。

## 目标

- 窗口：最近 20 条消息、累计 ≤8000 字符（rune 计），取更严者；最新一条始终保留。
- 轮次整对：窗口主体以 customer 消息开头，开头的 agent 消息继续丢弃。
- 保护带：提及当前聚焦订单号或待确认候选订单的消息不丢，阈值外最多保留 5 条，且与窗口共享 8000 字符预算（放不下则不保留）；订单号整号比对。保护带可能插回更早的 agent 消息，合并后首条不保证是 customer。
- 事实块：从全量历史抽取订单号（大写去重、首次出现顺序）、最近顾客意图（`ClassifyIntent`）、被截断条数；发生截断时注入 system prompt，并声明「需要信息时请引导顾客重申」。

## 入口

- 无用户入口：`Handle` 组装模型消息时自动生效（DeepSeek 与 Mock 共用）。
- 纯函数：`backend/internal/agent/context.go`（无 I/O，全量单测）。

## 代码

- `backend/internal/agent/context.go`：`windowMessages`、`buildContext`、`protectByTarget`、`mentionsTarget`、`extractFacts`、`contextFacts.promptBlock`；阈值常量 `maxWindowMessages`/`maxWindowChars`/`maxProtectedMessages`，`defaultContextBudget`。
- `backend/internal/agent/service.go`：`Handle` 用 `buildContext` 替换全量历史、按截断与否注入事实块；`systemPrompt` 增加可选 `facts` 参数（事实块不进入模板常量，故不影响 prompt 指纹）。
- 守卫仍使用全量历史（`customerTexts(history)`）：聚焦订单与退款安全不随窗口变化。

## 规则

- 截断只降级体验（模型可能请顾客重申），不会造成资金事故：退款校验每次重查 DB 与 `conversation_targets`。
- 事实块不含消息原文，只含订单号、意图枚举与条数。
- 阈值变更必须同步 `docs/plans/agent-hardening/spec.md` §3.2 与本文件。

## 测试

- `backend/internal/agent/context_test.go`：条数/字符预算、最新一条超预算仍保留、轮次整对、保护带（大小写、候选订单、上限 5、无聚焦不保护）、`buildContext` 合并、事实块抽取与渲染。
- `backend/internal/agent/service_test.go`：20 轮询单（40+ 消息）后窗口约束与事实块注入、长会话退款全流程与短会话一致；短会话不注入事实块。

## Spec / Ticket / 文档

- `docs/plans/agent-hardening/spec.md` §3.2、AC3–AC5；ticket `docs/plans/agent-hardening/issues/02-context-window.md`；`GLOSSARY.md`「上下文窗口」「事实块」。
