# Ticket 06 — 顾客聊天页

- Status: `ready-for-human`
- Type: `task`
- Blocked by: 05

## 目标
实现顾客与 Agent 的多轮对话界面。

## 范围
`frontend/src`：
- 身份选择器（拉取 `/api/customers`，选择预置测试顾客）。
- 聊天窗口：消息气泡、输入框、发送。
- 通过 SSE 接收 Agent 流式回复并渲染。
- 按契约调用后端端点。

## 模块
`frontend/src`。

## 依赖
05（接口契约）。

## 验收标准
- 选择顾客后可发起对话；mock 模式下询单/退款消息得到正确流式回复。
- `npm run build` 通过；与后端契约一致。

## 测试要求
构建通过 + 手动联调（后续在 08 统一端到端验收）。

## Comments

- 2026-12-10：聊天页完成，分支 `feat/06-frontend-chat`（stacked on `feat/05-api-contract`，commits `3f26718`、`6c62a25`）。
  - 实现：顾客身份选择器（`GET /api/customers`）→ 自动创建会话；消息气泡与流式渲染；`fetch` + `ReadableStream` 解析 SSE（`delta`/`done`/`error`）；Vite `/api` 代理到 `:8080`；加载失败可重试；中文输入法 Enter 不误提交；流式期间可取消；接近底部才自动滚动。
  - 验收：`npm run build`、`npm run lint` 通过（无警告）；本地同时启动后端与 Vite 后，经 `:5173/api` 代理验证顾客加载、建会话、SSE 商品查询回复。
  - 独立 review（medium）：1 important（无 `done` 事件被当作成功）+ 8 nit，除 CLAUDE.md（用户未提交文件）与范围备注外全部修复；范围备注：commit `3f26718` 携带了 ticket 05 漏提交的 `service_test.go`（仅测试、无行为变更），统一 review 时请知悉。
  - 状态：stacked 推进，等待全部 ticket 完成后统一人工审查与 merge。
- GitHub: issue #6, PR #14
