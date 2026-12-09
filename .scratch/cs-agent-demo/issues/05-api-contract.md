# Ticket 05 — HTTP API 与前后端接口契约

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 03, 04

## 目标
暴露 REST + SSE API，并输出前后端接口契约文档，供前端依赖开发。

## 范围
`backend/internal/api` + `docs/api.md`：
- chi 路由与端点：
  - `GET /api/customers`（身份选择器用）
  - `POST /api/conversations`、`GET /api/conversations`、`GET /api/conversations/{id}`
  - `POST /api/conversations/{id}/messages`（SSE 流式回复）
  - `GET /api/orders?customer_id=`、`GET /api/products`
  - `GET /api/refunds`、`POST /api/refunds/{id}/approve`、`POST /api/refunds/{id}/reject`
- CORS、统一错误结构、健康检查。
- 输出 `docs/api.md` 契约（端点、请求/响应结构、SSE 事件格式）。

## 模块
`backend/internal/api`、`docs/api.md`。

## 依赖
03（repository）、04（agent）。

## 验收标准
- 所有端点可按契约文档调用；发消息端点 SSE 流式返回。
- `go test`（handler 测试）通过；契约文档与实现一致。

## 测试要求
httptest handler 测试 + SSE 端点冒烟。

## Comments
