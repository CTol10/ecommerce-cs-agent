# Ticket 03 — SQLite 建库、种子数据与 repository 层

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 02

## 目标
建 SQLite 数据库与表结构，灌入种子数据，提供 repository 读写层。

## 范围
`backend/internal/store`：
- 建表 SQL（对应 spec §5.3）：`customers`、`products`、`orders`、`order_items`、`conversations`、`messages`、`refunds`。
- 种子数据：≥3 个测试顾客、≥5 个商品、覆盖不同 `OrderStatus` 的订单（含至少 1 个 `paid` 用于退款演示）。
- Repository 接口 + SQLite 实现：查商品、查订单（按订单号/顾客）、创建会话/消息、创建退款单（幂等校验）、更新退款单状态/订单状态。

## 模块
`backend/internal/store`。

## 依赖
02（复用领域类型）。

## 验收标准
- 启动建库建表并灌入种子数据，重复启动不重复灌（幂等）。
- 各 repository 方法可正确读写；`go test` 通过。

## 测试要求
repository 集成测试（临时 SQLite 文件）：CRUD、退款单幂等、状态更新。

## Comments
