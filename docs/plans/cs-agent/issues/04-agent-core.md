# Ticket 04 — Agent 核心（LLM 客户端 + 意图识别 + 工具调用 + SSE）

- Status: `ready-for-human`
- Type: `task`
- Blocked by: 02, 03

## 目标
实现 Agent 的智能层：LLM 客户端抽象、意图识别、工具调用编排与流式回复。

## 范围
`backend/internal/agent`：
- `LLMClient` 接口（`Chat(messages, tools) (stream)`）。
- `DeepSeekClient`：OpenAI 兼容调用 DeepSeek API（base_url/model 读 env，默认 `deepseek-flash`），支持 function calling。
- `MockClient`：规则+模板（关键词→意图→查工具→预置回复），无 key 时启用；回复分片模拟流式。
- 意图识别：`query_order` / `query_product` / `refund_policy` / `refund` / `chat`。
- 工具调用编排：查订单、查商品、查退款政策、发起退款（校验 + 生成退款单）。

## 模块
`backend/internal/agent`。

## 依赖
02（退款校验）、03（repository）。

## 验收标准
- Mock 客户端能完成询单（订单/商品/政策）与退款（发起）全流程，SSE 流式可输出。
- 配置 `DEEPSEEK_API_KEY` 后 DeepSeek 客户端可用；未配置时自动回落 Mock。
- `go test` 通过。

## 测试要求
Mock 客户端单测（意图分类、工具调用、流式分片）；DeepSeek 客户端测试在无 key 时 `t.Skip`。

## Comments

- 2026-12-10（来自 ticket 01 review）：后端从 `backend/` 启动，当前不会加载仓库根 `.env`。本 ticket 实现 env 读取时需显式加载 `.env`（如 `godotenv.Load("../.env")`）或调整启动方式，否则 `DEEPSEEK_API_KEY` 不生效，AC8 会静默失败。
- 2026-12-10：Agent 实现完成，分支 `feat/04-agent-core`（stacked on `feat/03-db-repos`，commits `30a9c1c`、`59282e1`、`ca258c1`、`a33af4d`、最终 nit 修复）。
  - 实现：`LLMClient`/`Stream` 抽象；`MockClient`（关键词意图 + 工具调用 + 分片流式）；`DeepSeekClient`（OpenAI 兼容 function calling、SSE 解析、工具调用碎片聚合）；`Service` 编排（持久化消息、工具循环、流式 emit）；5 个工具（订单/订单列表/商品/政策/发起退款）；env 配置向上查找 `.env`、默认 `deepseek-flash`、空 key 自动 Mock。
  - 验收结果：`go test ./...` 全绿（意图分类、Mock 工具与分片、Service 退款/询单/幂等/非 paid 拒绝、DeepSeek httptest 流式与工具聚合；无 key 时 live 测试 skip）；`go vet`、`go build`、`gofmt -l` 干净。
  - 独立 review（medium）：5 important + 4 nit（退款问句误触发、旧订单号复用、自由文本理由失败、追问误判、.env 行内注释、空响应、步数耗尽等），全部修复。
  - low 复审两轮：修复 1 important（工具错误渲染成空结果）+ 3 nit、再修 3 important（追问状态吞噬新请求、购买动词、兜底误报）；最终仅 2 nit（空环境变量、订单号规范化）已修复。
  - 状态：stacked 推进，等待全部 ticket 完成后统一人工审查与 merge。
- GitHub: issue #4, PR #12
