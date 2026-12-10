# 电商客服 Agent Demo

面向顾客的自主 LLM 客服演示应用：覆盖询单（订单/商品/退款政策查询）与退款（仅退款，含人工审批闭环）。详见 `.scratch/cs-agent-demo/spec.md`。

## 运行

后端（`backend/`，监听 `:8080`）：

```bash
cd backend
go run .
# 健康检查：GET http://localhost:8080/healthz
```

前端（`frontend/`，监听 `:5173`）：

```bash
cd frontend
npm install
npm run dev
```

## 环境变量

配置模板见 `.env.example`。当前后端仅读取进程环境变量 `ADDR`（默认 `:8080`）；`DEEPSEEK_*` 的 `.env` 加载将在 ticket 04 接入。`DEEPSEEK_API_KEY` 为空时自动使用 Mock 客户端，零成本跑通全流程。

## 文档

- 研发流程：`WORKFLOW.md`
- 领域术语：`GLOSSARY.md`
- Spec 与 tickets：`.scratch/cs-agent-demo/`
