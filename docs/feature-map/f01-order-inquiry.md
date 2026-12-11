# F01 询单：订单状态与明细

## 目标

顾客询问订单状态、金额、商品明细时，Agent 返回准确信息；只允许查询本人订单。

## 入口

- 用户：聊天页，意图 `query_order`（如「我的订单 ORD-1001 到哪了」）。
- HTTP：`GET /api/orders?customer_id=`。

## 代码

- `backend/internal/agent/tools.go`：`query_order`、`list_orders`。
- `backend/internal/agent/mock.go`：意图识别与模板回复。
- `backend/internal/api/handlers.go`：`handleOrders`；`dto.go`：`toOrderDTO`。
- `backend/internal/store/repo.go`：`GetOrderByNo`、`ListOrdersByCustomer`、`ListOrderItems`。

## 规则

- 订单归属校验：`order.CustomerID == tc.CustomerID`，否则返回「该订单不属于当前顾客」。
- 订单状态机见 F04/F05；金额以分为单位存储，响应中转为元。

## 测试

- `backend/internal/api/api_test.go`、`backend/internal/api/e2e_test.go`（AC1）、`backend/internal/store/store_test.go`。

## Spec / Ticket / 文档

- spec §3.3、§4.1；ticket 04、05；`docs/api.md`。