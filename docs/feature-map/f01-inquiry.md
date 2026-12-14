# F01 询单（订单 / 商品 / 退款政策）

顾客问询（不涉及资金与状态变更）的三条路径：查订单、查商品、问退款政策。

## 目标

- 订单询单（`query_order`）：返回订单状态/金额/明细，仅限本人订单。
- 商品询单（`query_product`）：按名称/SKU/ID 检索价格、库存、规格。
- 政策咨询（`refund_policy`）：说明仅「已支付且未发货」订单可全额仅退款，且需人工审批。

## 入口

- 用户：聊天页，意图 `query_order` / `query_product` / `refund_policy`。
- HTTP：`GET /api/orders?customer_id=`、`GET /api/products?q=`。
- 工具：`refund_policy`（无参数）。

## 代码

- `backend/internal/agent/tools.go`：`query_order`、`list_orders`、`query_product`、`refundPolicyText`、`refund_policy` handler。
- `backend/internal/agent/mock.go`：三个意图的关键词识别与模板回复。
- `backend/internal/api/handlers.go`：`handleOrders`、`handleProducts`；`dto.go`：`toOrderDTO`、`toProductDTO`。
- `backend/internal/store/repo.go`：`GetOrderByNo`、`ListOrdersByCustomer`、`ListOrderItems`、`FindProducts`、`GetProduct`。

## 规则

- 订单归属校验：`order.CustomerID == tc.CustomerID`，否则返回「该订单不属于当前顾客」。
- 订单状态机见 F02；金额以分为单位存储，响应中转为元。
- 商品查询为空返回错误提示；结果按 SKU/名称模糊匹配；商品信息只读，不参与退款金额计算（退款按订单总额全额退）。
- 政策文案是唯一来源，改规则时同步 `refundPolicyText` 与 `GLOSSARY.md`；不承诺到账时间。

## 测试

- `backend/internal/api/api_test.go`、`api/e2e_test.go`（AC1/AC2/AC3）、`backend/internal/store/store_test.go`、`backend/internal/agent/service_test.go`。

## Spec / Ticket / 文档

- spec §3.2、§3.3、§4.1；ticket 04、05；`docs/api.md`。