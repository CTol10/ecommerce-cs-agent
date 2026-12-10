# Ticket 01 — 仓库与开发环境脚手架

- Status: `ready-for-human`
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

- 2026-12-10：Agent 实现完成，分支 `feat/01-scaffold`（commits `f8070ef`、`e2c8bf9`、`605f644`）。
  - 验收结果：`go build ./...`、`go vet ./...` 通过；`go run .` 后 GET/HEAD `/healthz` 返回 200，POST 返回 405 且带 `Allow: GET, HEAD`；`npm run build`、`npm run lint` 通过；`npm run dev` 后 GET `/` 返回 200。
  - 独立 review：medium 审查发现 1 important + 7 nit，已修复或记录；low 复审无发现。
  - 环境备注：Go 1.27.4 已全局安装；`E:\.svn` 已移至 `C:\Users\TJ2202\svn-backup-E-root-2022`，修复 Go 多重 VCS 报错。
  - 尚未合并，等待人工审批。
- GitHub: issue #1, PR #9
