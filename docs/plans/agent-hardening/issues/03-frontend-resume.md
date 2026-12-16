# Ticket 03 — 会话恢复（服务端最近会话 + URL 路由）

- Status: `ready-for-human`
- Type: `task`
- Blocked by: 02

## 目标

按主流平台的「会话状态在服务端」模型：前端按 URL 或服务端「最近会话」恢复指定会话，刷新/重开不再丢失对话；会话身份由后端决定，localStorage 仅记住当前顾客。

## 范围

- 后端：
  - `api/api.go`：新增路由 `GET /api/conversations/latest?customer_id=`。
  - `api/handlers.go`：handler 解析 `customer_id` → 查询该顾客最近会话（`ORDER BY id DESC LIMIT 1`），无则 404 `not_found`；有则 `200 {"conversation":{...}}`。契约写入 `docs/api.md`。
  - `store/repo.go`：新增 `GetLatestConversation(ctx, customerID)`（可复用 `scanConversation`，无结果返回 `ErrNotFound`）。
  - `api/api_test.go`：最新会话端点用例（有/无会话、非法 customer_id）。
- 前端（`frontend/src`）：
  - `App.tsx`：手写路由解析 `/chat/:conversationId`（沿用现有 pathname 判断），把 id 传入 `ChatPage`。
  - `ChatPage.tsx`：
    - 有 `conversationId` → 调 `getConversation(id)` 渲染历史，身份跟随该会话所属顾客（`setSelectedId` ）并写入 localStorage；404 → 回 `/`。
    - 无 `conversationId`（`/`）→ 有 localStorage `customerId` 则调 `getLatestConversation`：200 → 更新历史 `history.replaceState` 到 `/chat/:id`；404 → `createConversation` 后跳 `/chat/:id`。无 `customerId` 则走现有身份选择 → 创建 → 跳转。
    - 切换身份 → 定位该顾客最近会话（无则创建）→ 跳转 `/chat/:id`。
  - `api.ts`：新增 `getLatestConversation(customerId)`。
  - localStorage 仅存 `customerId`。
- `docs/e2e-checklist.md`：补充「刷新恢复 / 直达 `/chat/:id` / 切换身份续聊」验收步骤。

## 模块

`backend/internal/api`、`backend/internal/store`、`frontend/src`。

## 依赖

02（后端窗口稳定后再上恢复，二者都影响会话呈现）；cs-agent 首期。

## 验收标准

- `GET /api/conversations/latest?customer_id=` 返回该顾客最近会话；无会话 404；实现与 `docs/api.md` 契约一致。
- 刷新聊天页恢复原会话历史（气泡与聚焦订单可见）；不产生新会话。
- 直达 `/chat/:id` 正确渲染该会话，身份切到所属顾客；id 不存在时回 `/`；切换身份跳到对应顾客最近会话。
- localStorage 无会话 ID（仅 customerId 持久化）。
- `go test ./...`、`npm run lint`、`npm run build` 通过；首期 e2e 不回归。

## 测试要求

- 后端：`api_test.go` 覆盖 latest 端点三种情形；`store_test.go` 覆盖 `GetLatestConversation`（多会话取最新、无会话返回 `ErrNotFound`）。
- 前端：无自动化框架，按 F04 惯例 `npm run lint` + `npm run build` + 人工按 `docs/e2e-checklist.md` 验收。

## Comments

- 分支：`feat/03-frontend-resume`（stacked on `feat/02-context-window`）。
- 2026-12-14：Gate 2/3 人工确认通过，置 `ready-for-agent`。
- 契约变更说明：新增 `/conversations/latest`，属 WORKFLOW「后端契约先行」，`docs/api.md` 随本票更新；不新增「新对话」按钮、不做会话侧边栏（设计上为单店铺单线程，见 spec §2.2/§3.3）。
- 2026-12-15：独立两轴 review（Standards / Spec）完成，修复：
  - 高危：StrictMode 下 `bootedKeyRef` + `cancelled` 会让首屏永远停在加载中——改为「守卫保证只启动一次、不取消已启动的引导」。
  - 中：身份快速切换的响应竞态——加请求序号守卫，只接受最后一次结果。
  - 低：`/chat/:id` 非 404 失败时补「重试」入口；e2e 步骤标为 `AH-AC7` 以区别于首期 AC7。
  - Standards：抽 `queryCustomerID` 复用（`latest` 与 `orders`）；前端合并 `applyConversation`、删除纯转发的 `loadConversation`；补齐新增文件尾换行。
  - 判断性保留：repo 中三处相同 SELECT 列清单（沿用既有逐方法风格）、测试内匿名结构体解码（沿用既有风格）；`CLAUDE.md` 前端入口描述未含 `/chat/:id`，留待文档票统一修订。
- 2026-12-15：PR [#24](https://github.com/CTol10/ecommerce-cs-agent/pull/24) 已创建（stacked on #23），测试与两轴 review 通过，置 `ready-for-human` 等待人工审批合并。
- 2026-12-16：PR #24 已由人类合并入 `main`（#23 合并后已 rebase 并改 base 为 `main`），Phase 8 归档完成；review 留项的 `CLAUDE.md` 前端入口描述已在归档 PR 统一修订。