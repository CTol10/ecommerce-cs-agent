# Feature Map

按功能检索上下文的索引。一个功能一个文档；`WORKFLOW.md` 启动时先读本页，再按需加载对应 `fXX` 文档，不整仓通读。

## 按任务找上下文

| 任务 | 先读 | 再按需 |
|---|---|---|
| 改退款规则 / 资金安全 | [F04 退款申请](f04-refund-request.md)、[F05 审批](f05-refund-approval.md)、`backend/internal/domain/refund.go` | spec §3.2、ticket 02/09 |
| 改 Agent 对话 / 工具 / 提示词 | [F04 退款申请](f04-refund-request.md)、[F09 LLM 模式](f09-llm-modes.md) | `agent/service.go`、`tools.go`、`guard.go` |
| 改 HTTP API / 契约 | [F06 会话与 SSE](f06-conversation-sse.md)、`docs/api.md` | `api/handlers.go`、`api/dto.go`、`frontend/src/api.ts` |
| 改顾客聊天页 | [F07 聊天页](f07-chat-page.md) | `frontend/src/ChatPage.tsx`、`api.ts` |
| 改客服后台 | [F08 客服后台](f08-console-page.md) | `frontend/src/ConsolePage.tsx` |
| 接真实 LLM / 改配置 | [F09 LLM 模式](f09-llm-modes.md) | `agent/config.go`、`deepseek.go`、`.env.example` |
| 改种子数据 / 表结构 | [F10 数据与种子](f10-data-seed.md) | `store/store.go`、`repo.go` |
| 跑验收 / 回归 | [F11 验收](f11-acceptance.md)、`docs/e2e-checklist.md` | `api/e2e_test.go` |

## 功能索引

| ID | 功能 | 文档 |
|---|---|---|
| F01 | 询单：订单状态与明细 | [f01-order-inquiry.md](f01-order-inquiry.md) |
| F02 | 询单：商品价格/库存/规格 | [f02-product-inquiry.md](f02-product-inquiry.md) |
| F03 | 退款政策咨询 | [f03-refund-policy.md](f03-refund-policy.md) |
| F04 | 退款申请与聚焦订单 | [f04-refund-request.md](f04-refund-request.md) |
| F05 | 客服审批（批准/驳回） | [f05-refund-approval.md](f05-refund-approval.md) |
| F06 | 会话、消息与 SSE 流式回复 | [f06-conversation-sse.md](f06-conversation-sse.md) |
| F07 | 顾客聊天页 | [f07-chat-page.md](f07-chat-page.md) |
| F08 | 客服后台 | [f08-console-page.md](f08-console-page.md) |
| F09 | LLM 模式（Mock / DeepSeek） | [f09-llm-modes.md](f09-llm-modes.md) |
| F10 | SQLite、种子数据与持久化 | [f10-data-seed.md](f10-data-seed.md) |
| F11 | 端到端验收与文档 | [f11-acceptance.md](f11-acceptance.md) |

## 共享上下文

- 领域术语：`GLOSSARY.md`
- 需求与验收：`.scratch/cs-agent-demo/spec.md`（§3 业务规则、§4 流程、§6 AC）
- API 契约：`docs/api.md`
- 人工验收：`docs/e2e-checklist.md`
- 启动与配置：`README.md`

## 维护

- 功能入口、契约、表结构、状态机、配置或测试变化时，更新对应 `fXX` 文档；新增/删除功能时更新本索引。
- 文档控制在一屏内，细节用路径链接，不复制实现。
- 交付前按 `WORKFLOW.md` Phase 8 归档：更新对应文档并登记变更；纯重构且功能地图未变时，注明「map 无需变更」。

## 归档记录

| 日期 | Feature | Ticket / PR | 变更 |
|---|---|---|---|
| 待首次交付归档 | — | — | — |