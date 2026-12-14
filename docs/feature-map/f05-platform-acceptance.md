# F05 平台与验收（LLM 模式 / 数据种子 / 端到端验收）

非用户功能的横切层：LLM 接入与降级、SQLite 持久化与种子数据、验收门禁。

## LLM 模式（Mock / DeepSeek）

- 目标：未配置 key 用规则+模板零成本跑通；配置 key 后用 OpenAI 兼容端点做真实 function calling。
- 入口：环境变量 / `.env`（`ADDR`、`DB_PATH`、`DEEPSEEK_API_KEY` 空=Mock、`DEEPSEEK_BASE_URL`、`DEEPSEEK_MODEL`）；模板 `.env.example`。
- 代码：`backend/main.go`（按配置选 `MockClient`/`DeepSeekClient`）；`backend/internal/agent/config.go`（加载 `.env`，向上查找、不覆盖进程变量）；`client.go`（`LLMClient`/`Stream`/`Message`/`ToolCall` 抽象与 `newSliceStream`）；`deepseek.go`（`POST {base}/chat/completions`、Bearer、流式 SSE、tool calls）；`mock.go`（关键词→意图→工具→模板，与真实工具路径一致）；`tools.go`（向模型暴露 6 个工具，见 F01/F02）。
- 测试：`config_test.go`、`mock_test.go`、`deepseek_test.go`（httptest SSE）；真实 key 会触发 live，离线 `-skip TestDeepSeekClientLive`。

## 数据与种子（SQLite）

- 目标：启动建表、幂等灌入演示数据；为询单/退款/会话提供持久化。
- 入口：`store.Open`（`backend/main.go` 调用）；`DB_PATH` 控制文件位置。
- 代码：`backend/internal/store/store.go`（`Open`/`migrate`/`seed`）、`repo.go`、`models.go`（`Customer`/`Product`/`Order`/`Message`/`Conversation`/`ConversationTarget` 等）、`store_test.go`。
- 表：`customers`、`products`、`orders`、`order_items`、`conversations`、`messages`、`refunds`、`conversation_targets`（ticket 09 新增，会话级聚焦订单 + 待确认切换）。
- 规则：建表与种子幂等；种子**不**回滚已审批/驳回的订单状态；重置：停后端 → 删 `backend/data.db`（或 `DB_PATH` 指向文件）→ 重启。

## 端到端验收

- 目标：证明 spec §6 的 AC1–AC10 可复现。
- 自动化：`backend/internal/api/e2e_test.go`（`TestEndToEndMockInquiryAndRefundApprove`、`TestEndToEndMockRefundReject`、`TestEndToEndMockNonRefundableRefund`）。
- 人工：`docs/e2e-checklist.md`（Mock 冒烟、真实 LLM 可选、票据 09 聚焦订单回归、已知限制）。
- 门禁命令：

```bash
cd backend
go test ./... -skip TestDeepSeekClientLive -count=1
go vet ./...
go build ./...
go test ./internal/api -run 'TestEndToEndMock' -v -count=1

cd ../frontend
npm run lint
npm run build
```

- 规则：真实 LLM 为可选验收（AC8），无 key 如实记录；人工验收前先重置数据库；未验证项如实标注，不伪造通过。

## Spec / Ticket / 文档

- spec §5.1、§5.3、§6；ticket 01、03、04、08、09；`README.md`、`docs/e2e-checklist.md`、`.env.example`。