# Ticket 03 — SQLite 建库、种子数据与 repository 层

- Status: `ready-for-human`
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

- 2026-12-10：Agent 实现完成，分支 `feat/03-db-repos`（stacked on `feat/02-refund-domain`，commits `cdd7afb`、`68e98b0`）。
  - 实现：`modernc.org/sqlite`（纯 Go）建库；7 张表 + `pending_approval` 部分唯一索引；3 顾客 / 5 商品 / 7 订单覆盖全部 6 种状态（含 paid 可退单）；`Open` 幂等建表灌种子。
  - Repository：顾客/商品（ID/SKU/名称）、订单（号/顾客/明细）、会话与消息、退款单（幂等创建、列表联表、事务性批准/驳回）。
  - 验收结果：`go test ./...`（domain + store 集成，临时 SQLite 文件）全绿；`go vet`、`go build`、`gofmt -l` 干净；`go mod tidy` 后提交。
  - 独立 review（medium）：7 项（排序稳定性、nil slice→null、go.mod tidy、订单号大小写、数字商品查询、LIKE 通配符转义、死分支），全部修复并补测试。
  - low 复审：无发现。
  - 按用户指示 stacked 推进，等待全部 ticket 完成后统一人工审查与 merge。
- GitHub: issue #3, PR #11
