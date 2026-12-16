# Spec：Agent 运行时加固（cs-agent 二期）

- Feature：`agent-hardening`
- 状态：`ready-for-human`（Gate 2/3 已于 2026-12-14 人工确认；三个 ticket 均已实现并提 PR，等待人工合并）
- 创建日期：2026-12-14

## 1. 需求背景与目标

cs-agent 首期（PR #19）已跑通询单 + 退款闭环，但成熟度审核暴露出三条结构性短板：**不可观测**（无留痕/无 tracing，自进化无原料）、**上下文无治理**（全量裸灌历史，长会话必爆模型上下文）、**断点不可恢复**（前端刷新即新建会话，已持久化的会话能力浪费在 UI 层）。

本期目标：在不改首期业务范围的前提下，补齐这三条腿，把 Agent 从「原型级」推进到「可观测、抗长对话、可断点续聊」的准生产级。三个能力互相支撑：留痕提供验证上下文治理的观测基线，上下文治理保证长对话可用，会话恢复把已有持久化能力对用户可见。

## 2. 功能范围

### 2.1 范围内

- **留痕（Agent Trace）**：每次 `Handle` 处理一轮顾客消息，结构化落库本次处理的关键事实，供人工排查与未来评估数据集使用。
- **上下文窗口（Context Window）**：按规则截断送入模型的历史消息，并从被截断历史确定性抽取「事实块」补偿关键上下文。
- **会话恢复（Resume）**：前端按 URL 或服务端「最近会话」恢复指定会话，刷新/重开不再丢失对话。

### 2.2 范围外（非目标）

- LLM 摘要压缩（超窗时调用模型生成语义摘要）——列为本 spec 后续独立 ticket。
- 结构化日志/分布式追踪（`slog` + traceID 贯穿 HTTP→Agent→DB、OpenTelemetry）——本期留痕不引入，后续票。
- 会话侧边栏、多会话管理、手动「新对话」按钮——电商客服为「单店铺 ↔ 单顾客 = 单条持续对话」，无多会话概念。
- 鉴权、限流、客服后台展示留痕数据（留痕仅落 SQLite，不暴露 API/UI）。
- 原始 DeepSeek 请求/响应 payload 落库。

## 3. 核心业务规则

### 3.1 留痕

- 每轮（每次 `Handle`）一条 trace；每轮内每次工具调用一条 step。
- trace 内容：`trace_id`、`conversation_id`、触发 `customer_message_id`、`prompt_fingerprint`、`model`、`reply_message_id`（可空）、`error`（可空）、`started_at`/`ended_at`/`duration_ms`。
- step 内容：`step_no`、`tool_name`、`tool_args`、`tool_result`、`duration_ms`。
- **prompt 指纹**：对「静态 system prompt 模板 + 工具定义 schema」的短哈希（FNV-1a 64，取 16 位十六进制）。**不包含**每轮动态值（顾客名、聚焦订单号），保证同一模板跨轮稳定，模板/工具定义变更即指纹变更——用于未来「改 prompt 前后效果对比」。
- trace 在进入 LLM 循环前开启，**错误路径也强制落库**（LLM 调用失败、流中断、emit 失败等，`error` 字段记录原因）。
- 敏感数据约束与首期一致：本系统本就没有支付凭证字段；trace 只引用消息 ID，不复制消息原文。

### 3.2 上下文窗口

- 阈值（常量，非魔法数字）：**最近 20 条消息** 且 **累计 ≤ 8000 字符**，取更严者。最新一条消息始终保留（即使其单独超出字符预算，否则模型收不到顾客本轮问题）。
- 截断规则：从窗口头部丢整条消息；裁剪后若窗口以 agent 消息开头，继续舍弃该条与之前的 agent 消息，保证**窗口以 customer 消息起、按轮次整对**（窗口只剩一条时保留该条，避免历史以 agent 收尾时裁空）。
- **保护带**：包含「当前聚焦订单号」或「待确认候选订单号」的消息**不丢弃**（对照 `conversation_targets` 的结构化值），额外保留上限 5 条防极端。保护带**与窗口共享 8000 字符预算**，预算放不下时不保留；订单号按整号比对（`ORD-1001` 不匹配 `ORD-10010`）。保护带可能插回更早的 agent 消息，因此合并后首条不保证是 customer 消息，窗口主体仍按轮次整对。
- **事实块**：从**全量历史**（含被丢弃部分）确定性抽取——所见订单号集合（`ORD-\d+` 大写去重）、最近顾客意图（复用 `ClassifyIntent`）、被截断条数。事实块注入 system prompt。
- **缺口声明**：发生截断时，system prompt 追加「更早历史已截断 N 条，需要信息时请引导顾客重申」。
- 资金安全不依赖历史文本：聚焦订单守卫、幂等、领域校验每次都重查结构化状态（DB/`conversation_targets`），截断只可能造成体验降级（多问一句），不会造成资金事故。

### 3.3 会话恢复

- 会话身份由**服务端**决定：`GET /api/conversations/latest?customer_id=` 返回该顾客最近一次会话（`ORDER BY id DESC LIMIT 1`），无则 `404 not_found`。
- 前端路由：`/chat/:conversationId` 按 ID 恢复（会话所属顾客跟随会话，作为当前身份）；`/` 落地时按 localStorage 记住的 `customerId` 定位最近会话并重定向 `/chat/:id`。
- 身份切换：选择另一顾客 → 定位该顾客最近会话 → 跳转其 `/chat/:id`；无会话则创建后跳转。
- localStorage 仅存 `customerId`（等同平台登录态），**不存会话 ID、不存会话内容**。
- 越权/不存在：`/chat/:id` 指向不存在的会话 → 重定向 `/`；会话与当前选中身份不一致时以 URL 为准并更新身份。

## 4. 关键交互与流程

```
【留痕】
Handle 开始 → 校验通过 → 生成 trace(fingerprint, started_at)
  → LLM 循环(每步: 记录 tool_name/args/result/duration)
  → 结束: reply_message_id + error + duration 落库（含错误路径）

【上下文窗口】
ListMessages(全量) → 窗口截断(阈值+保护带) → 事实块抽取
  → system prompt(模板 + 聚焦订单 + 事实块 + 缺口声明)
  → LLM 循环

【会话恢复】
进入 / (有 customerId) → GET /conversations/latest?customer_id
  ├─ 200 → 跳 /chat/:id → GET /conversations/:id → 渲染历史
  └─ 404 → POST /conversations → 跳 /chat/:新id
进入 /chat/:id → GET /conversations/:id → 渲染历史，身份跟随会话
```

## 5. 技术方案

### 5.1 数据模型新增（SQLite，`backend/internal/store`）

```sql
CREATE TABLE IF NOT EXISTS agent_traces (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  trace_id TEXT NOT NULL UNIQUE,
  conversation_id INTEGER NOT NULL REFERENCES conversations(id),
  customer_message_id INTEGER NOT NULL REFERENCES messages(id),
  prompt_fingerprint TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  reply_message_id INTEGER,
  error TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL,
  ended_at TEXT NOT NULL,
  duration_ms INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS agent_trace_steps (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  trace_id INTEGER NOT NULL REFERENCES agent_traces(id),
  step_no INTEGER NOT NULL,
  tool_name TEXT NOT NULL,
  tool_args TEXT NOT NULL,
  tool_result TEXT NOT NULL,
  duration_ms INTEGER NOT NULL DEFAULT 0
);
```

（当前业务无需迁移历史数据；`CREATE TABLE IF NOT EXISTS` 幂等建表，沿用 `store.Open` 的 `migrate()`。）

### 5.2 接口新增（契约以 `docs/api.md` 为准）

- `GET /api/conversations/latest?customer_id=<id>` → `200 {"conversation": {...}}` | `404 {"error":{"code":"not_found",...}}`。

### 5.3 代码

- 留痕：`agent/service.go`（`Handle` 内插桩、`persistPartial` 改为返回落库消息以便记录 `reply_message_id`）；`store/models.go`/`store.go`/`repo.go`（新表与 repository）。
- 上下文：`agent/context.go`（新文件，纯函数窗口 + 事实块）；`agent/service.go`（替换现 `messages` 组装与 system prompt 注入）。
- 恢复：`api/api.go`/`handlers.go`/`dto.go`（latest 端点）；`frontend/src/App.tsx`（`/chat/:id` 解析）、`ChatPage.tsx`、`api.ts`。

## 6. 验收标准（可验证）

- **AC1** 一轮退款/询单处理后，`agent_traces` 存在 1 条 trace 且 `agent_trace_steps` 的步骤与工具调用一一对应；`prompt_fingerprint` 非空，同一模板两次对话指纹一致，改动工具定义后指纹变化。
- **AC2** LLM 调用失败/流中断/emit 失败的轮次，trace 仍落库且 `error` 非空、`duration_ms` ≥ 0。
- **AC3** 超过阈值的会话，送入模型的历史（含保护带）≤ 8000 字符；条数 ≤ 20 且保护带最多额外 5 条；窗口主体（不含保护带）以 customer 消息开头；含聚焦订单号的消息在保护带内不被截掉（受字符预算约束）；最新一条消息始终保留。
- **AC4** 截断发生时事实块含历史出现的全部订单号（大写去重）、最近意图与截断条数，并随 system prompt 注入。
- **AC5** 40 轮长会话（mock 模式）下，退款全流程行为与不截断时一致（聚焦守卫、幂等、非 paid 拒绝均不变）。
- **AC6** `GET /api/conversations/latest?customer_id=` 返回该顾客最近会话；无会话返回 404；契约与 `docs/api.md` 一致。
- **AC7** 刷新聊天页后恢复原会话历史；直接访问 `/chat/:id` 能正确渲染该会话并把身份切到所属顾客；`/chat/:id` 无效时回 `/`；切换身份跳到对应顾客最近会话。
- **AC8** 首期既有验收（`go test ./...`、`npm run build`、mock 全流程）不回归。

## 7. 非功能要求

- 纯规则、确定性、可 TDD：窗口截断与事实块为纯函数。
- 不引入新运行时依赖（不引入 ORM/otel/日志框架）。
- 留痕写入不阻塞 SSE 流式主路径（best-effort，写失败仅告警不影响回复）。
- 沿用 SQLite 单连接串行化，不加并发复杂度。

## 8. 安全与约束（对齐 WORKFLOW.md）

- 本 spec 不含退款规则/资金状态流转变更，不触发「资金安全 TDD 先行」的强制门禁；但仍以 TDD 覆盖窗口截断与留痕纯逻辑。
- 留痕只引用消息 ID，不复制原文，不引入新的敏感字段。
- 后端接口契约新增（`/conversations/latest`）遵循 WORKFLOW「后端契约先行」，`docs/api.md` 随 ticket 03 更新。
- 新术语「留痕 / 上下文窗口 / 事实块」落地 `GLOSSARY.md`。