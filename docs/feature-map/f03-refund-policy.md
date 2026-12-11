# F03 退款政策咨询

## 目标

回答「退款政策/退款规则」类问题，说明仅「已支付且未发货」订单可全额仅退款，且需人工审批。

## 入口

- 用户：聊天页，意图 `refund_policy`。
- 工具：`refund_policy`（无参数）。

## 代码

- `backend/internal/agent/tools.go`：`refundPolicyText`、`refund_policy` handler。
- `backend/internal/agent/mock.go`：政策关键词识别。

## 规则

- 政策文案是唯一来源，改规则时同步更新 `refundPolicyText` 与 `GLOSSARY.md`。
- 不承诺到账时间；不涉及资金操作。

## 测试

- `backend/internal/agent/service_test.go`、`backend/internal/api/e2e_test.go`（AC3）。

## Spec / Ticket / 文档

- spec §3.2、§4.1；ticket 04；`docs/api.md`。