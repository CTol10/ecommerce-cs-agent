# F02 询单：商品价格/库存/规格

## 目标

顾客询问商品价格、库存、规格时，Agent 按名称/SKU/ID 检索并返回结构化信息。

## 入口

- 用户：聊天页，意图 `query_product`（如「这个跑鞋多少钱」）。
- HTTP：`GET /api/products?q=`。

## 代码

- `backend/internal/agent/tools.go`：`query_product`。
- `backend/internal/api/handlers.go`：`handleProducts`；`dto.go`：`toProductDTO`。
- `backend/internal/store/repo.go`：`FindProducts`、`GetProduct`。

## 规则

- 查询为空时返回错误提示；结果按 SKU/名称模糊匹配。
- 商品信息只读，不参与退款金额计算（退款按订单总额全额退）。

## 测试

- `backend/internal/api/api_test.go`、`backend/internal/api/e2e_test.go`（AC2）、`backend/internal/store/store_test.go`。

## Spec / Ticket / 文档

- spec §3.3、§4.1；ticket 04、05；`docs/api.md`。