# F04 前端页面（聊天页 / 客服后台）

两个页面：`/` 顾客聊天页，`/console` 客服后台。

## 聊天页（/）

- 目标：顾客选择身份、创建会话、发送消息并实时看到流式回复。
- 代码：`frontend/src/ChatPage.tsx`（身份选择、会话创建、消息列表、SSE 渲染、输入与中止）；`frontend/src/api.ts`（`listCustomers`、`createConversation`、`getConversation`、`sendMessage`）；`frontend/src/App.tsx`（路由与外壳）；`vite.config.ts`（`/api` 代理 8080）。
- 规则：首次进入自动创建/恢复会话；切换顾客重建会话；流式失败显示错误气泡、可重试；卸载/中止时取消请求；React StrictMode 下可能产生重复空会话（dev-only）。

## 客服后台（/console）

- 目标：客服查看会话与退款单，执行批准/驳回。
- 代码：`frontend/src/ConsolePage.tsx`（会话列表/详情、退款单列表、批准/驳回）；`frontend/src/api.ts`（`listConversations`、`getConversation`、`listRefunds`、`approveRefund`、`rejectRefund`）；后端审批接口见 F02。
- 规则：列表页面加载时拉取；审批后刷新退款列表；**不轮询**，跨标签页手动刷新；后台只展示退款单状态，不展示订单状态（订单 `refunded` 需通过聊天或 `GET /api/orders` 核对）；`decided_by` 为前端常量（演示用途）。

## 测试

- 无前端自动化；`npm run lint`、`npm run build`；人工按 `docs/e2e-checklist.md` 验收。

## Spec / Ticket / 文档

- ticket 06、07；`README.md`、`docs/api.md`、`docs/e2e-checklist.md`。