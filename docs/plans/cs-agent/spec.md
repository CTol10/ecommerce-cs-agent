# Spec：电商客服 Agent Demo（MVP）

- Feature：`cs-agent`
- 状态：`ready-for-human`（Gate 2 已于 2026-12-10 人工确认；JEV 方案已评估并暂缓；实现与独立 review 完成，PR #19 待人工合并到 main）
- 创建日期：2026-12-10

## 1. 需求背景与目标

构建一个电商客服 Agent 的演示应用，展示**面向顾客的自主 LLM 客服**如何接管常规客服工作。demo 先覆盖两条业务线：

1. **询单（Inquiry）**：订单状态查询、商品信息（价格/库存/规格）、退款政策咨询。
2. **退款（Refund）**：仅退款（不退货物），全流程含人工审批闭环。

目标是演示 Agent 的意图识别、工具调用、多轮对话能力，以及退款这类资金操作的 **human-in-the-loop** 审批机制。纯 demo，无真实资金与真实支付凭证。

## 2. 功能范围

### 2.1 范围内

- **顾客聊天页**：顾客与 Agent 多轮对话，回复流式输出（SSE）。
- **询单能力**：
  - 订单状态查询（按订单号 / 按顾客名下订单）。
  - 商品信息查询（价格、库存、规格）。
  - 退款政策咨询（规则说明）。
- **退款能力**：仅「已支付且未发货」订单可申请**全额**退款。
  - Agent 校验可退条件 → 收集退款理由 → 生成退款单（`pending_approval`）。
  - 客服在后台**批准/驳回**退款单；批准后订单状态变 `refunded`，驳回后订单不变。
- **客服后台**：会话列表、会话详情、退款单列表与审批操作。
- **身份**：顾客端「身份选择器」选择预置测试顾客；客服端预置测试客服，无真实登录鉴权。
- **LLM 接入**：DeepSeek API（模型 `deepseek-flash`），无 `DEEPSEEK_API_KEY` 时 **mock 降级**（规则+模板），保证零成本可跑通全流程。

### 2.2 范围外（非目标）

- 售前推荐 / 商品对比。
- 退货退款（涉及退货物流）。
- 部分退款 / 金额调整。
- 真实登录 / 注册 / 鉴权 / 会话安全。
- 真实支付网关与资金流转。
- 多租户 / 多店铺。
- 通知（邮件/短信）、Webhook、消息队列。

## 3. 核心业务规则

### 3.1 订单状态机

```
pending(待支付) → paid(已支付) → shipped(已发货) → delivered(已收货) → completed(已完成)
                                          └─ paid → refunded(已退款)
```

- 退款仅从 `paid` 状态派生：`paid → refunded`（批准后）。
- `pending / shipped / delivered / completed / refunded` 均不可申请退款。

### 3.2 退款规则

- **可退条件**：订单 `status = paid`（已支付且未发货）。
- **金额**：全额退款，不支持部分退款。
- **幂等**：同一订单同一时间最多存在一张 `pending_approval` 退款单；重复申请返回已有退款单。
- **审批**：客服批准 → 退款单 `approved`，订单 `refunded`；客服驳回（附理由）→ 退款单 `rejected`，订单不变。
- 退款理由必填（Agent 向顾客收集，可为「商品问题 / 拍错 / 不想要 / 其他」之一或自由文本）。

### 3.3 询单规则

- 订单查询需定位到顾客（来自身份选择器）或提供订单号。
- 商品查询按商品 ID / 名称 / SKU 匹配。
- 敏感信息脱敏：仅返回订单号、金额、状态、商品信息；不返回任何支付凭证类字段。

## 4. 关键交互与流程

### 4.1 询单流程

```
顾客发消息 → Agent 意图识别 → (需工具则调用工具: 查订单/查商品/查政策)
          → 组装回复 → SSE 流式返回顾客
```

意图分类：`query_order` / `query_product` / `refund_policy` / `refund` / `chat`（闲聊）。

### 4.2 退款流程

```
顾客表达退款意愿 → Agent 定位订单并校验可退条件
  ├─ 不满足 → 说明原因，不生成退款单
  └─ 满足   → 收集退款理由 → 生成退款单(pending_approval)
        → 客服后台审批
          ├─ 批准 → 订单 refunded，Agent 告知顾客已退款
          └─ 驳回 → 退款单 rejected，Agent 告知顾客驳回理由
```

## 5. 技术方案

### 5.1 后端（Go）

- Web 框架：`chi`（路由 + 中间件）。
- 通信：REST + SSE（Agent 回复流式输出）。
- 数据库：SQLite，驱动 `modernc.org/sqlite`（纯 Go，无 CGO，Windows 免 gcc）。
- LLM：DeepSeek OpenAI 兼容 API；`LLMClient` 接口 + `DeepSeekClient` / `MockClient` 两个实现，按是否配置 `DEEPSEEK_API_KEY` 选择。模型默认 `deepseek-flash`（可配）。

### 5.2 前端（React）

- 工具链：Vite + React + TypeScript。
- 页面：
  - `/`（顾客聊天页）：身份选择器 + 聊天窗口 + SSE 流式接收。
  - `/console`（客服后台）：会话列表、会话详情、退款单列表与批准/驳回。

### 5.3 数据模型（SQLite 表）

| 表 | 关键字段 |
|---|---|
| `customers` | id, name, email, phone |
| `products` | id, sku, name, description, price_cents, stock, spec |
| `orders` | id, order_no, customer_id, status, total_cents, created_at |
| `order_items` | id, order_id, product_id, qty, unit_price_cents |
| `conversations` | id, customer_id, status, created_at |
| `messages` | id, conversation_id, role(customer/agent/system), content, created_at |
| `refunds` | id, order_id, customer_id, reason, status(pending_approval/approved/rejected), reject_reason, decided_by, created_at, decided_at |

### 5.4 目录结构（规划）

```
/backend          Go 服务
/frontend         React 应用
/docs/plans       spec / tickets
/docs/adr         架构决策
/GLOSSARY.md      领域术语
```

## 6. 验收标准（可验证）

- **AC1** 顾客选择测试身份后可多轮对话，Agent 正确识别并回答订单状态查询。
- **AC2** Agent 能查询并返回商品信息（价格/库存/规格）。
- **AC3** Agent 能回答退款政策咨询。
- **AC4** 顾客表达退款意愿时：`status=paid` 订单生成退款单（`pending_approval`）；非 `paid` 订单被拒绝并说明原因。
- **AC5** 客服后台可见退款单列表；批准后订单 `refunded`，驳回后退款单 `rejected` 且订单不变。
- **AC6** 同一订单不产生多张 `pending_approval` 退款单（幂等）。
- **AC7** 无 `DEEPSEEK_API_KEY` 时，mock 模式跑通询单 + 退款全流程。
- **AC8** 配置 `DEEPSEEK_API_KEY` 后，Agent 使用真实 LLM。
- **AC9** 退款校验核心逻辑有单元测试（TDD），全部通过。
- **AC10** 前后端接口契约一致，联调通过。

## 7. 非功能要求

- 本机可运行：后端 `:8080`、前端 `:5173`，无 Docker 依赖。
- 公开仓库**不含任何密钥**：`DEEPSEEK_API_KEY` 仅走 `.env`（提供 `.env.example`）。
- SQLite 持久化，重启不丢数据。
- SSE 流式回复，避免长等待。

## 8. 安全与约束（对齐 WORKFLOW.md）

- 退款为资金安全相关操作：核心校验逻辑（可退条件、幂等、状态流转）**TDD 先行**。
- 退款最终由**人工审批**，Agent 不自动放行资金操作。
- 不接真实支付、不存真实 PII（预置数据为虚构种子数据）。
