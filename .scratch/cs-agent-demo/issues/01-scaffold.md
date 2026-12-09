# Ticket 01 — 仓库与开发环境脚手架

- Status: `ready-for-agent`
- Type: `task`
- Blocked by: 无

## 目标
建立后端（Go）与前端（React）的可运行骨架，以及仓库级工程文件。

## 范围
- `backend/`：`go.mod`（module 名 `ecommerce-cs-agent/backend`）、最小 `main.go`（启动即响应健康检查 `/healthz`）。
- `frontend/`：Vite + React + TypeScript 骨架（`npm create vite` 等价结构），`npm run dev` 可启动。
- 根目录：`.gitignore`（忽略 `node_modules/`、`dist/`、`.env`、`bin/`、`*.db`、`*.sqlite`）；`.env.example`（`DEEPSEEK_API_KEY=`、`DEEPSEEK_BASE_URL=https://api.deepseek.com`、`DEEPSEEK_MODEL=deepseek-flash`）；`README.md` 占位。

## 模块
根目录、`backend/`、`frontend/`。

## 验收标准
- `backend` 下 `go build ./...` 通过，启动后 `/healthz` 返回 200。
- `frontend` 下 `npm run dev` 可启动，`npm run build` 通过。
- `.gitignore` 覆盖所有生成物与 `.env`；`.env.example` 存在且含上述三项。

## 测试要求
无单测；以构建/启动验证为准。

## Comments
