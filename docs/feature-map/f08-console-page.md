# F08 客服后台

## 目标

客服查看会话与退款单，并执行批准/驳回。

## 入口

- 页面：`/console`。

## 代码

- `frontend/src/ConsolePage.tsx`：会话列表/详情、退款单列表、批准/驳回。
- `frontend/src/api.ts`：`listConversations`、`getConversation`、`listRefunds`、`approveRefund`、`rejectRefund`。
- 后端：F05 的 `GET /api/refunds`、`POST /api/refunds/{id}/approve|reject`。

## 规则

- 列表在页面加载时拉取；审批后刷新退款列表；**不轮询**，跨标签页需手动刷新。
- 后台只展示退款单状态，不展示订单状态；订单 `refunded` 需通过聊天或 `GET /api/orders` 核对。
- `decided_by` 为前端常量（演示用途）。

## 测试

- 无前端自动化；`npm run lint`、`npm run build`；人工按 `docs/e2e-checklist.md` 验收。

## Spec / Ticket / 文档

- ticket 07；`README.md`、`docs/e2e-checklist.md`。