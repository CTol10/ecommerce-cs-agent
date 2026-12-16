# Ticket 02 — 上下文窗口（规则截断 + 事实块）

- Status: `ready-for-human`
- Type: `task`
- Blocked by: 01

## 目标

对送入模型的历史消息做确定性的窗口裁剪，并从被截断历史抽取「事实块」补偿关键上下文，使长会话不再击穿模型上下文，同时保证资金安全不依赖历史文本。

## 范围

- `backend/internal/agent/context.go`（新文件，纯函数）：
  - `windowMessages(history []store.Message, budget contextBudget) []store.Message`：阈值常量 `maxWindowMessages = 20`、`maxWindowChars = 8000`；从头部丢整条消息；裁剪后若窗口首条为 agent 消息则继续丢到以 customer 开头（按轮次整对）。
  - `protectByTarget(messages []store.Message, target store.ConversationTarget) []store.Message`：含 `target.OrderNo`/`target.PendingOrderNo`（大小写不敏感）的消息不丢，额外保留上限 5 条。
  - `extractFacts(history []store.Message) contextFacts`：从全量历史抽取 `orders`（`ORD-\d+` 大写去重）、`lastIntent`（复用 `ClassifyIntent`）、`truncated`（被截条数）。
- `backend/internal/agent/service.go`：
  - `Handle` 中把「`messages` 组装」替换为先 `windowMessages + protectByTarget`，未截断则不注入事实块；发生截断时把事实块与「缺口声明」注入 system prompt（见 spec §3.2）。
  - Mock 路径复用同一窗口（阈值内零影响，first 期短会话不受波及）。
- `GLOSSARY.md`：登记「上下文窗口 / 事实块」术语。

## 模块

`backend/internal/agent`。

## 依赖

01（留痕提供窗口行为的观测基线）；cs-agent 首期。

## 验收标准

- 超阈值历史送入模型部分 ≤ 20 条 且 ≤ 8000 字符，且窗口首条为 customer 消息。
- 含当前聚焦订单号/候选订单号的消息在裁剪后仍保留（≤ 阈值外额外 5 条）。
- 截断发生时 system prompt 含事实块（全部订单号、最近意图、截断条数）与「请引导顾客重申」声明；未截断时不注入。
- 40 轮长会话（mock 模式）下退款全流程与不截断时一致（聚焦守卫、幂等、非 paid 拒绝行为不变）。
- `go test ./...`、`go vet`、`gofmt -l` 干净；首期既有测试不回归。

## 测试要求

- `context_test.go`：窗口阈值/轮次整对/保护带/事实块抽取的纯函数单测（含边界：恰好 20 条、单条超长、聚焦订单出现在早期被保护）。
- `service_test.go` 增补：构造 40+ 消息长会话，断言最终回复与退款副作用同不截断时一致；断言 `messages` 组装只含窗口内消息。

## Comments

- 分支：`feat/02-context-window`（stacked on `feat/01-agent-traces`）。
- 2026-12-14：Gate 2/3 人工确认通过，置 `ready-for-agent`。
- `Blocked by: 01`：两者都改 `service.go`/`store`，顺序实现避免冲突；01 的 trace 用于验证窗口截断后的行为可回溯。
- LLM 摘要压缩为后续票（spec §2.2），本票只做确定性规则截断。
- 2026-12-15：独立两轴 review（Standards / Spec）完成，修复与拍板：
  - 保护带与窗口共享 8000 字符预算（放不下则不保留），避免击穿模型上下文；保护带合并后首条不保证是 customer，窗口主体仍按轮次整对——spec §3.2 与 AC3 已同步该例外。
  - 订单号提及改为与事实块共用 `orderNoPattern` 的整号比对（`ORD-1001` 不再命中 `ORD-10010`）。
  - `extractFacts(history []store.Message, truncated int) contextFacts`：被截条数无法仅由全量历史得出，签名较票面多一个入参。
  - 最新一条消息始终保留（即使单独超预算）；历史以 agent 收尾时保留末条，避免窗口裁空——均为防御性边界，已写入 spec。
  - 补测试：恰好 20 条边界、保护带字符预算、ORD-10010 不误命中、长会话非 paid 拒绝。
  - `promptBlock` 移入 `service.go` 与 prompt 模板同处；删除未使用的预算兜底分支。
- 2026-12-15：PR [#23](https://github.com/CTol10/ecommerce-cs-agent/pull/23) 已创建（base `main`，01 已先合并），测试与两轴 review 通过，置 `ready-for-human` 等待人工审批合并。
- 2026-12-16：PR #23 已由人类合并入 `main`，Phase 8 归档完成（见 `docs/feature-map/README.md` 归档记录）。