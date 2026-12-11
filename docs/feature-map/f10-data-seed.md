# F10 SQLite、种子数据与持久化

## 目标

启动时建表、幂等灌入演示数据；为询单、退款、会话提供持久化。

## 入口

- `store.Open`（`backend/main.go` 调用）；`DB_PATH` 控制文件位置。

## 代码

- `backend/internal/store/store.go`：`Open`、`migrate`、`seed`；schema 列表。
- `backend/internal/store/repo.go`：各 repository 方法（订单/商品/会话/消息/退款/聚焦订单）。
- `backend/internal/store/models.go`：`Customer`、`Product`、`Order`、`Message`、`Conversation`、`ConversationTarget` 等。
- `backend/internal/store/store_test.go`：种子幂等、查询、退款、target 往返。

## 表

`customers`、`products`、`orders`、`order_items`、`conversations`、`messages`、`refunds`、`conversation_targets`（ticket 09 新增，会话级聚焦订单 + 待确认切换）。

## 规则

- 建表与种子幂等；种子**不会**回滚已审批/已驳回的订单状态。
- 重置演示数据：停后端 → 删除 `backend/data.db`（或 `DB_PATH` 指向的文件）→ 重启。
- `refunds` 有唯一索引保证同一订单最多一张 `pending_approval`。

## Spec / Ticket / 文档

- spec §5.3；ticket 03；`README.md`（种子数据表、重置步骤）。