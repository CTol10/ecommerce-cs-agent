# Ticket 06 — 顾客聊天页

- Status: `ready-for-agent`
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
