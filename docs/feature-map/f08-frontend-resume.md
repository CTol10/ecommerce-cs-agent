# F08 会话恢复（服务端最近会话 + URL 路由）

刷新/重开聊天页不再丢失对话：会话身份由服务端决定，前端用 `/chat/:conversationId` 与 `GET /api/conversations/latest` 定位已有会话；单店铺单顾客 = 单条持续对话，不做多会话管理。

## 目标

- `/chat/:id` 按 ID 恢复会话，顾客身份跟随会话所属顾客。
- `/` 落地：按 localStorage 记住的 `customerId` 查最近会话并重定向 `/chat/:id`；无会话则创建。
- 身份切换：定位该顾客最近会话（无则创建）并跳转。
- localStorage 仅保存 `cs-agent.customerId`，不存会话 ID 或消息内容。

## 入口

- 页面：`/`、`/chat/:conversationId`；`/console` 不受影响。
- HTTP：`GET /api/conversations/latest?customer_id=<id>` → `200 {"conversation":{...}}` | `404 not_found` | `400 bad_request`。

## 代码

- `backend/internal/store/repo.go`：`GetLatestConversation`（联表顾客名，`ORDER BY id DESC LIMIT 1`，无则 `ErrNotFound`）。
- `backend/internal/api/api.go`：`GET /conversations/latest`；`handlers.go`：`handleLatestConversation`。
- `frontend/src/App.tsx`：手写路由解析 `/chat/(\d+)`，传入 `ChatPage`。
- `frontend/src/ChatPage.tsx`：`resumeConversation`（latest → getConversation，404 → createConversation）、`applyConversation`、`replaceChatUrl`（`history.replaceState`）、StrictMode 下 `bootedKeyRef` 防重复建会话、记住顾客校验回落。
- `frontend/src/api.ts`：`getLatestConversation`、`ApiError`（保留 HTTP 状态码以便区分 404）。

## 规则

- 会话不存在/已删除：`/chat/:id` 收到 404 → `window.location.replace('/')` 重新定位。
- 记住的 `customerId` 不在顾客列表中（库重置等）→ 回落到第一位顾客。
- URL 与会话身份不一致时以 URL 为准，并更新顾客选择器与 localStorage。
- 无「新对话」按钮、无会话侧边栏：同一顾客的持续对话即唯一会话（spec §2.2）。

## 测试

- `backend/internal/store/store_test.go`：`GetLatestConversation` 多会话取最新、无会话 `ErrNotFound`。
- `backend/internal/api/api_test.go`：latest 端点 200/404/400 三种情形。
- 前端无自动化框架：`npm run lint` + `npm run build`，人工按 `docs/e2e-checklist.md` 步骤 11–13 验收。

## Spec / Ticket / 文档

- `docs/plans/agent-hardening/spec.md` §3.3、AC6/AC7；ticket `docs/plans/agent-hardening/issues/03-frontend-resume.md`；`docs/api.md`。
