# API 契约（后端 ↔ 前端）

- Base URL：`http://localhost:8080`
- 数据格式：JSON（UTF-8）；金额字段均为**分**（`price_cents`、`total_cents`）
- 时间字段：RFC3339 字符串（UTC），如 `2026-12-10T08:00:00Z`
- CORS：允许 `http://localhost:5173` 与 `http://127.0.0.1:5173`

## 统一错误结构

非 2xx 响应：

```json
{
  "error": {
    "code": "bad_request",
    "message": "customer_id 必填"
  }
}
```

| HTTP | code | 含义 |
|---|---|---|
| 400 | `bad_request` | 参数缺失/非法 |
| 404 | `not_found` | 资源或接口不存在 |
| 405 | `method_not_allowed` | HTTP 方法不允许 |
| 409 | `conflict` | 当前状态不允许该操作（如重复审批） |
| 500 | `internal_error` | 服务器内部错误 |

## 健康检查

`GET /healthz` → `200`，纯文本 `ok`。

## 顾客

### `GET /api/customers`

响应：

```json
{
  "customers": [
    { "id": 1, "name": "张小满", "email": "xiaoman@example.com", "phone": "13800000001" }
  ]
}
```

## 会话与消息

### `POST /api/conversations`

请求：

```json
{ "customer_id": 1 }
```

响应 `201`：

```json
{
  "conversation": {
    "id": 1,
    "customer_id": 1,
    "customer_name": "张小满",
    "status": "open",
    "created_at": "2026-12-10T08:00:00Z"
  }
}
```

### `GET /api/conversations/latest?customer_id=<id>`

返回该顾客最近一次会话（`ORDER BY id DESC LIMIT 1`），供聊天页刷新/重开时恢复。

响应 `200`：

```json
{ "conversation": { "id": 3, "customer_id": 1, "customer_name": "张小满", "status": "open", "created_at": "..." } }
```

无会话返回 `404`（`{"error":{"code":"not_found",...}}`）；`customer_id` 缺失或非法返回 `400`。

### `GET /api/conversations`

响应：

```json
{ "conversations": [ { "id": 1, "customer_id": 1, "customer_name": "张小满", "status": "open", "created_at": "..." } ] }
```

无数据时返回 `[]`（不会是 `null`）。

### `GET /api/conversations/{id}`

响应：

```json
{
  "conversation": { "id": 1, "customer_id": 1, "customer_name": "张小满", "status": "open", "created_at": "..." },
  "messages": [
    { "id": 1, "conversation_id": 1, "role": "customer", "content": "我的订单到哪了", "created_at": "..." },
    { "id": 2, "conversation_id": 1, "role": "agent", "content": "订单 ORD-1001 当前状态：已支付。", "created_at": "..." }
  ]
}
```

`role` ∈ `customer` | `agent` | `system`。

### `POST /api/conversations/{id}/messages`（SSE）

请求：

```json
{ "content": "我的订单 ORD-1001 到哪了" }
```

响应：`200`，`Content-Type: text/event-stream`。每个事件为一行 `data: <json>`，事件之间空行分隔：

```text
data: {"type":"delta","content":"订单 ORD-1001 "}

data: {"type":"delta","content":"当前状态：已支付。"}

data: {"type":"done","content":"订单 ORD-1001 当前状态：已支付。"}

```

事件类型：

| type | 字段 | 说明 |
|---|---|---|
| `delta` | `content` | 回复增量，前端追加渲染 |
| `done` | `content` | 完整回复，流结束 |
| `error` | `message` | 处理失败，流结束 |

## 订单

### `GET /api/orders?customer_id=1`

响应：

```json
{
  "orders": [
    { "id": 1001, "order_no": "ORD-1001", "customer_id": 1, "status": "paid", "total_cents": 9900 }
  ]
}
```

`status` ∈ `pending` | `paid` | `shipped` | `delivered` | `completed` | `refunded`。

`customer_id` 必填；顾客不存在时返回 `404`。

## 商品

### `GET /api/products?q=跑鞋`

`q` 可选：空则返回全部；支持商品 ID、SKU（忽略大小写）、名称模糊匹配。

响应：

```json
{
  "products": [
    {
      "id": 3,
      "sku": "SKU-SN-003",
      "name": "透气跑鞋",
      "description": "轻量缓震，适合日常慢跑。",
      "price_cents": 45900,
      "stock": 25,
      "spec": "灰白/42"
    }
  ]
}
```

## 退款单（客服后台）

### `GET /api/refunds`

响应：

```json
{
  "refunds": [
    {
      "id": 1,
      "order_id": 1001,
      "order_no": "ORD-1001",
      "customer_id": 1,
      "customer_name": "张小满",
      "reason": "不想要",
      "status": "pending_approval",
      "reject_reason": "",
      "decided_by": "",
      "created_at": "2026-12-10T08:05:00Z",
      "decided_at": null
    }
  ]
}
```

`status` ∈ `pending_approval` | `approved` | `rejected`。

### `POST /api/refunds/{id}/approve`

请求：

```json
{ "decided_by": "客服-01" }
```

响应 `200`（退款单联表视图，含刚写入的 `decided_at`）：

```json
{
  "refund": {
    "id": 1,
    "order_id": 1001,
    "order_no": "ORD-1001",
    "customer_id": 1,
    "customer_name": "张小满",
    "reason": "不想要",
    "status": "approved",
    "reject_reason": "",
    "decided_by": "客服-01",
    "created_at": "2026-12-10T08:05:00Z",
    "decided_at": "2026-12-10T08:10:00Z"
  }
}
```

副作用：订单状态变为 `refunded`。对非 `pending_approval` 退款单再次审批返回 `409`。

### `POST /api/refunds/{id}/reject`

请求：

```json
{ "decided_by": "客服-01", "reject_reason": "理由不充分" }
```

响应 `200`：退款单 `status = rejected`，订单状态不变；响应体结构与批准一致（含联表视图字段）。`decided_by` 与 `reject_reason` 均为必填。
