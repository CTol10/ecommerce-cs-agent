# F03 会话、消息与 SSE 流式回复

维护会话与消息持久化，并通过 SSE 把 Agent 回复逐片推给前端。

## 目标

- 顾客消息与 Agent 回复成对落库，形成会话历史。
- SSE 流式把 Agent 回复增量推给前端，避免长时间等待。

## 入口

- HTTP：`POST /api/conversations`、`GET /api/conversations`、`GET /api/conversations/{id}`、`POST /api/conversations/{id}/messages`（SSE）。
- 页面：聊天页发送消息。

## 代码

- `backend/internal/api/api.go`：路由；`handlers.go`：会话/消息 handler；`sse.go`：SSE 写出；`dto.go`：DTO。
- `backend/internal/agent/service.go`：`Handle`（持久化顾客消息、调用 LLM、执行工具、落库回复）。
- `backend/internal/store/repo.go`：`CreateConversation`、`GetConversation`、`ListMessages`、`AddMessage`。
- `frontend/src/api.ts`：`sendMessage` 解析 `data:` 事件。

## 规则

- SSE 事件：`delta`（增量）、`done`（完整文本）、`error`（错误），客户端据此渲染。
- 顾客消息先落库；流中断时 `persistPartial` 落库已生成部分，避免会话只有顾客消息。
- 空消息返回 `ErrEmptyMessage`；会话不存在返回 `ErrNotFound`。

## 测试

- `backend/internal/store/store_test.go`、`backend/internal/agent/service_test.go`、`backend/internal/api/api_test.go`、`api/e2e_test.go`。

## Spec / Ticket / 文档

- spec §4.1；ticket 04、05；`docs/api.md`。