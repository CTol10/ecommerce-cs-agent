# F09 LLM 模式（Mock / DeepSeek）

## 目标

未配置 key 时用规则+模板零成本跑通；配置 key 后用 OpenAI 兼容端点做真实 function calling。

## 入口

- 启动配置：环境变量 / `.env`。

## 代码

- `backend/main.go`：根据配置选择 `MockClient` 或 `DeepSeekClient`。
- `backend/internal/agent/config.go`：加载 `.env`（向上查找、不覆盖进程变量）、默认值。
- `backend/internal/agent/client.go`：`LLMClient` / `Stream` / `Message` / `ToolCall` 抽象与 `newSliceStream`。
- `backend/internal/agent/deepseek.go`：`POST {base}/chat/completions`、Bearer、流式 SSE、tool calls。
- `backend/internal/agent/mock.go`：关键词→意图→工具→模板；与真实工具路径保持行为一致。
- `backend/internal/agent/tools.go`：向模型暴露 6 个工具（见 F04/F01/F02/F03）。

## 配置

`ADDR`、`DB_PATH`、`DEEPSEEK_API_KEY`（空 = Mock）、`DEEPSEEK_BASE_URL`、`DEEPSEEK_MODEL`。模板 `.env.example`；说明 `README.md`。

## 测试

- `config_test.go`、`mock_test.go`、`deepseek_test.go`（httptest SSE）；有真实 key 时 `go test ./...` 会触发 live，离线用 `-skip TestDeepSeekClientLive`。

## Spec / Ticket / 文档

- spec §5.1；ticket 01、04；`README.md`、`.env.example`。