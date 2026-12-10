# Ticket 05 — HTTP API 与前后端接口契约

- Status: `ready-for-human`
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

- 2026-12-10：API 与契约完成，分支 `feat/05-api-contract`（stacked on `feat/04-agent-core`，commits `5754807`、`1f34757`、最终修复）。
  - 实现：chi 路由 + CORS + 统一错误结构；顾客/会话/消息/订单/商品/退款列表/批准/驳回端点；`POST /messages` SSE（`delta` / `done` / `error` 事件）；`docs/api.md` 契约；`main.go` 接入 SQLite + Agent，`DB_PATH`/`ADDR` 支持 `.env`。
  - 验收结果：handler 测试覆盖全部端点、校验、404/409/405、CORS 预检、SSE 流式；`go test ./...`、`go vet`、`go build` 通过。
  - 端到端冒烟：真实启动服务后验证 `/healthz`、顾客、建会话、SSE 询单（返回已支付/商品）、退款创建、后台批准 → 订单 `refunded`。
  - 独立 review（medium）：1 important（审批响应缺 `decided_at`）+ 6 nit，全部修复（含 SSE 断开时持久化部分回复、SSE 写超时、JSON 404/405、未知顾客 404、DB_PATH 文档）。
  - low 复审：1 important（审批后补查失败把成功变成 500）+ 1 nit（`Vary: Origin`），已修复并复测。
  - 状态：stacked 推进，等待全部 ticket 完成后统一人工审查与 merge。
- GitHub: issue #5, PR #13
