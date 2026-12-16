# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

> Agent 行为宪法见 `AGENTS.md`：强推、改写已推送历史、直接改 `main`、删除数据等危险操作，默认先请求人类当场批准。

## 项目概述

电商客服 Agent Demo：面向顾客的自主 LLM 客服，覆盖**询单**（订单/商品/退款政策查询）与**退款**（仅退款，含人工审批闭环）。后端 Go，前端 React，SQLite 持久化，DeepSeek API + mock 降级。

这是一个 **spec-first** 仓库：需求先落 spec，再拆 ticket，最后才 Coding。需求文档在 `docs/plans/<feature>/`（`spec.md` + `issues/NN-*.md`），实现顺序由 ticket 的 `Blocked by:` 依赖决定；仓库已脚手架化（`backend/` + `frontend/`），功能检索见 `docs/feature-map/README.md`。

## 研发流程（强制，详见 `WORKFLOW.md`）

任何 Coding 前必须同时满足：**已有 spec、已有对应 ticket、当前分支与 ticket 对应、ticket 有明确范围与验收标准**。缺一不可 Coding。

标准流程：需求澄清 → spec → tickets → 分支持续 → 实现 → 测试 → 独立 code review → MR → **人工审批 Merge**。

关键约束：

- 多 ticket 按 `Blocked by:` 顺序**一次只实现一个**，不擅自扩大 ticket 范围。
- **退款/资金/状态流转等核心逻辑必须 TDD 先行**（`/tdd`），不得用 `/implement` 跳过测试。
- 遇到需求歧义、接口契约冲突、ticket 信息缺失、测试无法通过时必须**停止并反馈**，不得跳过门禁。
- 最终 Merge 必须由人类批准，Agent 不得自行合并。
- 修改 `AGENTS.md`（Agent 行为宪法）必须先有 ticket 并经人类确认；`WORKFLOW.md`、`docs/agents/`、`docs/feature-map/` 等流程/协作文档的变更不需要 ticket，直接走分支 + PR。
- 违反已有 ADR 时必须显式标注 `Contradicts ADR-xxx`，禁止静默覆盖。

## 常用命令

> 这些命令对应 ticket 规划的结构；首次脚手架后按实际生成的脚本调整。

后端（在 `backend/` 下）：

```bash
go build ./...                 # 构建
go test ./...                  # 全部测试
go test ./internal/domain/ -run TestValidateRefund -v   # 单个测试
go run .                       # 启动，监听 :8080，健康检查 GET /healthz
```

前端（在 `frontend/` 下）：

```bash
npm install
npm run dev                    # 开发服务器，监听 :5173
npm run build                  # 生产构建（也是前端验收门槛）
```

环境变量（仅 `.env`，提供 `.env.example`；**禁止提交密钥**）：

```text
DEEPSEEK_API_KEY=            # 为空时自动使用 MockClient（规则+模板），demo 零成本跑通
DEEPSEEK_BASE_URL=https://api.deepseek.com
DEEPSEEK_MODEL=deepseek-flash
```

## 架构（规划，见 `docs/plans/cs-agent/spec.md` §5）

后端分层（`backend/`，module `ecommerce-cs-agent/backend`）：

- `internal/domain` — 纯领域类型与订单/退款状态机，退款校验 `ValidateRefund`、`ApproveRefund`、`RejectRefund`。**无 I/O，TDD 覆盖**。
- `internal/store` — SQLite（`modernc.org/sqlite`，纯 Go 无 CGO，Windows 免 gcc）建表、种子数据、repository（含退款单幂等）。
- `internal/agent` — `LLMClient` 接口 + `DeepSeekClient`（OpenAI 兼容、function calling）与 `MockClient`（关键词→意图→工具→模板）。意图：`query_order` / `query_product` / `refund_policy` / `refund` / `chat`；编排查询与发起退款工具。
- `internal/api` — chi 路由、CORS、统一错误结构、SSE 流式回复；对外契约以 `docs/api.md` 为准。

前端（`frontend/`，Vite + React + TypeScript）：`/` 与 `/chat/:id` 顾客聊天页（身份选择 + SSE 流式对话 + 会话恢复），`/console` 客服后台（会话、退款单审批）。

**前后端协作**：后端先输出 `docs/api.md` 契约，前端确认契约后才能依赖开发；契约变更须同步文档与实现。

### 核心业务不变量

- 订单状态机：`pending → paid → shipped → delivered → completed`；退款仅 `paid → refunded`。
- **只有 `status = paid` 可申请全额退款**；部分退款、退货退款均不在范围内。
- 审批：批准 → 退款单 `approved` + 订单 `refunded`；驳回 → `rejected` 且订单不变。
- 幂等：同一订单最多一张 `pending_approval` 退款单，重复申请返回已有单。
- 敏感数据脱敏：不在模型上下文或 API 中暴露支付凭证类字段。

## 领域约定

- 代码与文档统一使用 `GLOSSARY.md` 的术语（如「会话/消息/询单/退款单/人工审批」），**禁止用词漂移**。
- 单上下文布局：根 `GLOSSARY.md` + `docs/adr/`；新术语或不可逆架构决策按需落地到这两处，不要提前创建空目录/空文件。
- 退款等资金安全相关改动需遵循 `WORKFLOW.md` §4 安全约束，测试使用 Mock 或脱敏数据。

## Agent skills

### Issue tracker

Issues and specs live as markdown files under `docs/plans/<feature>/`（agent 可读的权威源），并**逐票发布为 GitHub Issue**（`spec`/`ticket` + triage 标签，本地回填 `Issue: #N`）。约定：`spec.md`；tickets 为 `issues/NN-<slug>.md`（从 `01` 起，一票一文件）；triage 状态写在文件顶部 `Status:` 行并同步为 GitHub 标签；讨论追加到 `## Comments`，GitHub 上的评审结论须回写本地。详见 `docs/agents/issue-tracker.md`。

### Triage labels

五个规范角色 1:1 映射：`needs-triage`、`needs-info`、`ready-for-agent`、`ready-for-human`、`wontfix`，发布时同步为 GitHub Issue 标签。详见 `docs/agents/triage-labels.md`。

### Domain docs

单上下文布局：根 `GLOSSARY.md` + `docs/adr/`。详见 `docs/agents/domain.md`。
