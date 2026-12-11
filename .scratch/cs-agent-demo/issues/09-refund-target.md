# Ticket 09 — 退款聚焦订单（target）与切换确认

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 08

## 目标

修复真实 LLM 验收中出现的「退款对象被对话引导静默替换」问题：在会话中维护显式的**聚焦订单（target）**，退款只作用于当前聚焦订单；聚焦对象变更必须由顾客主动点名或明确确认后生效，不要求顾客复述订单号。

## 范围

- `backend/internal/store`：新增 `conversation_targets` 表与读写方法（`GetConversationTarget` / `SaveConversationTarget`）。
- `backend/internal/agent`：
  - 新增 `set_refund_target` 工具，用于设定/切换聚焦订单；模型发起的切换只登记 pending，不立即生效。
  - `create_refund` 增加 target 绑定校验。
  - `Handle` 在进入 LLM 前处理 pending 的顾客确认。
  - 系统提示词写入当前聚焦订单与切换规则。
  - 审计日志：target set / pending / confirmed / expired / refund attempt。
- 文档：`GLOSSARY.md`、`README.md`、`docs/e2e-checklist.md`。
- 新增 ticket 09 的 TDD 测试。

## 不做

- 不校验退款理由是否由顾客提供（模型编造理由问题挂起）。
- 不改前端、API 契约、domain 退款规则。
- 不引入第三方依赖。

## 依赖

08（stacked 在 `feat/08-integration-e2e` 之上）。

## 验收标准

- AC1 会话维护当前聚焦订单；`create_refund` 只能作用于该订单。
- AC2 无聚焦订单时，若顾客消息中出现该订单号，可自动设定并建单（Mock 与直接点名流程不受影响）。
- AC3 顾客未在本轮点名订单号时（包括初始设定与切换聚焦订单），模型只能登记 `pending`；顾客确认前 `create_refund` 被拒绝，退款单不产生。
- AC4 顾客回复明确肯定语（如「可以」「确认」）后，pending 生效；泛化语句（如「那你帮我进行退款申请吧」）不触发切换。
- AC5 顾客直接点名另一订单（如「那退 ORD-1001」）时，视为顾客主动切换，立即生效，无需二次确认。
- AC6 target 状态与退款尝试有审计日志，可区分 allowed/rejected。
- AC7 现有 Mock 流程、API e2e、domain 测试全部通过；新增测试先红后绿。

## 测试要求

TDD 先行。覆盖：肯定语识别、订单号匹配、target 读写、事故复盘三步流程、顾客主动切换、Mock 回归。

## Comments