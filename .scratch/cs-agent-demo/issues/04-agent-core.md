# Ticket 04 — Agent 核心（LLM 客户端 + 意图识别 + 工具调用 + SSE）

- Status: `ready-for-agent`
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
