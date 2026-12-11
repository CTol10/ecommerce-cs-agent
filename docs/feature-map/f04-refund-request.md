# F04 退款申请与聚焦订单

## 目标

顾客表达退款意愿时，Agent 校验可退条件、收集理由、生成 `pending_approval` 退款单；退款只能作用于**当前聚焦订单（target）**，不得被对话引导静默替换。

## 入口

- 用户：聊天页，意图 `refund`。
- 工具：`set_refund_target`（设定/切换聚焦订单）、`create_refund`（建单）。
- HTTP：无直接建单接口；结果经 `GET /api/refunds` 在后台展示。

## 代码

- `backend/internal/agent/service.go`：`Handle`（加载/应用 target）、`systemPrompt`（聚焦订单与切换规则）、`runTool`。
- `backend/internal/agent/tools.go`：`set_refund_target`、`create_refund`、`loadOwnedOrder`。
- `backend/internal/agent/guard.go`：`checkRefundTarget`、`applyPendingTarget`、`isAffirmative`、`looksLikeQuestion`、`mentionsOtherOrder`、`customerTexts`。
- `backend/internal/domain/refund.go`：`ValidateRefund`、`RequestRefund`。
- `backend/internal/store/repo.go`：`CreateRefund`、`GetConversationTarget`、`SaveConversationTarget`；表 `conversation_targets`（`store/store.go`）。
- `backend/internal/agent/mock.go`：Mock 先调 `set_refund_target`，再追问理由/建单。

## 规则

- 仅 `paid` 订单可全额仅退款；不支持部分退款/退货退款；理由必填。
- 幂等：同一订单最多一张 `pending_approval`，重复申请返回已有单。
- 聚焦订单：
  - `create_refund.order_no` 必须等于 `target_order_no`；
  - 顾客本轮消息点名订单号且**不是询问** → 可直接设定/切换；
  - 顾客只说「最贵的/那个」等未点名场景 → 只登记 `pending_order_no`，顾客明确肯定（「可以」「确认」「退吧」等短肯定语）后才生效；
  - 泛化语句（如「那你帮我进行退款申请吧」）不触发切换；顾客点名另一订单时作废 pending；
  - `pending` 在任何非肯定回复后过期。
- 审计日志前缀 `agent:`：`target set/pending/confirmed/expired`、`refund attempt ... allowed=`。

## 已知限制

- 退款理由是否由顾客提供**未校验**，真实 LLM 可能生成占位理由（见 `docs/e2e-checklist.md` §九）。

## 测试

- `backend/internal/domain/refund_test.go`（TDD）。
- `backend/internal/agent/service_test.go`、`service_target_test.go`、`guard_test.go`。
- `backend/internal/store/store_test.go`（target 往返/UPSERT）。
- `backend/internal/api/e2e_test.go`（AC4/AC5/AC6）。

## Spec / Ticket / 文档

- spec §3.2、§4.2；ticket 02、04、09；`GLOSSARY.md`（聚焦订单）、`docs/e2e-checklist.md` §十。

## 最近变更

- ticket 09：新增聚焦订单 target/pending、`set_refund_target`、切换确认与审计日志；`create_refund` 绑定 target。