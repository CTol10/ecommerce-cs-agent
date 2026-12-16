# Feature Map

按功能检索上下文的索引。一个功能一个文档；`WORKFLOW.md` 启动时先读本页，再按需加载对应 `fXX` 文档，不整仓通读。

## 按任务找上下文

| 任务 | 先读 | 再按需 |
|---|---|---|
| 改询单 / 意图识别 / 政策文案 | [F01 询单](f01-inquiry.md) | `agent/tools.go`、`agent/mock.go`、spec §3.3/§4.1 |
| 改退款规则 / 资金安全 / 审批 | [F02 退款](f02-refund.md) | `domain/refund.go`、`agent/guard.go`、spec §3.2、ticket 02/05/09 |
| 改会话 / 消息 / SSE / API 契约 | [F03 会话与流式](f03-conversation-sse.md) | `api/sse.go`、`agent/service.go`、`docs/api.md` |
| 改聊天页 / 客服后台 | [F04 前端页面](f04-frontend-pages.md) | `frontend/src/*.tsx`、`frontend/src/api.ts` |
| 接真实 LLM / 改种子 / 跑验收 | [F05 平台与验收](f05-platform-acceptance.md) | `agent/deepseek.go`、`store/store.go`、`api/e2e_test.go` |
| 排查某轮 Agent 处理 / 改 prompt 效果对比 | [F06 Agent 留痕](f06-agent-trace.md) | `agent/trace.go`、`agent_traces` 表、agent-hardening spec §3.1 |
| 改上下文窗口 / 长会话截断 / 事实块 | [F07 上下文窗口](f07-context-window.md) | `agent/context.go`、`agent/service.go` 的 `Handle`、agent-hardening spec §3.2 |
| 改聊天页恢复 / 路由 / 最近会话 | [F08 会话恢复](f08-frontend-resume.md) | `frontend/src/App.tsx`、`ChatPage.tsx`、`store/repo.go` 的 `GetLatestConversation`、agent-hardening spec §3.3 |

## 功能索引

| ID | 功能 | 文档 |
|---|---|---|
| F01 | 询单：订单 / 商品 / 退款政策 | [f01-inquiry.md](f01-inquiry.md) |
| F02 | 退款：申请 + 聚焦订单 + 人工审批 | [f02-refund.md](f02-refund.md) |
| F03 | 会话、消息与 SSE 流式回复 | [f03-conversation-sse.md](f03-conversation-sse.md) |
| F04 | 前端页面：聊天页 / 客服后台 | [f04-frontend-pages.md](f04-frontend-pages.md) |
| F05 | 平台与验收：LLM / 数据种子 / 端到端 | [f05-platform-acceptance.md](f05-platform-acceptance.md) |
| F06 | Agent 留痕：每轮处理 trace 落库 | [f06-agent-trace.md](f06-agent-trace.md) |
| F07 | 上下文窗口：规则截断 + 事实块 | [f07-context-window.md](f07-context-window.md) |
| F08 | 会话恢复：最近会话 + URL 路由 | [f08-frontend-resume.md](f08-frontend-resume.md) |

## 共享上下文

- 领域术语：`GLOSSARY.md`
- 需求与验收：`docs/plans/cs-agent/spec.md`（§3 业务规则、§4 流程、§6 AC）；二期加固 `docs/plans/agent-hardening/spec.md`
- API 契约：`docs/api.md`
- 人工验收：`docs/e2e-checklist.md`
- 启动与配置：`README.md`

## 维护

- 功能入口、契约、表结构、状态机、配置或测试变化时，更新对应 `fXX` 文档；新增/删除功能时更新本索引。
- 文档控制在一屏内，细节用路径链接，不复制实现。
- 交付前按 `WORKFLOW.md` Phase 8 归档：更新对应文档并登记变更；纯重构且功能地图未变时，注明「map 无需变更」。

## 归档记录

| 日期 | Feature | Ticket / PR | 变更 |
|---|---|---|---|
| 2026-12-14 | cs-agent | tickets 01–09 / PR #19 | 首期交付：询单 + 退款闭环（聚焦订单、人工审批）、SSE 流式、Mock/DeepSeek 降级 |
| 2026-12-16 | agent-hardening | tickets 01–03 / PR #22–#24 | 二期加固：结构化 trace 留痕、上下文窗口 + 事实块、前端会话恢复（F06–F08） |