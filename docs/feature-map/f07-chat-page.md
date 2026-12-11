# F07 顾客聊天页

## 目标

顾客选择身份、创建会话、发送消息并实时看到流式回复。

## 入口

- 页面：`/`。

## 代码

- `frontend/src/ChatPage.tsx`：身份选择、会话创建、消息列表、SSE 渲染、输入与中止。
- `frontend/src/api.ts`：`listCustomers`、`createConversation`、`getConversation`、`sendMessage`。
- `frontend/src/App.tsx`：路由与页面外壳；`vite.config.ts`：`/api` 代理到 `127.0.0.1:8080`。

## 规则

- 首次进入自动创建/恢复会话；切换顾客重建会话。
- 流式失败时显示错误气泡，可重试；组件卸载/中止时取消请求。
- React StrictMode 下可能产生重复空会话，属 dev-only。

## 测试

- 无前端自动化；`npm run lint`、`npm run build`；人工按 `docs/e2e-checklist.md` 验收。

## Spec / Ticket / 文档

- ticket 06；`README.md`、`docs/e2e-checklist.md`。