# 电商客服 Agent Demo

面向顾客的自主 LLM 客服演示应用，覆盖两条业务线：

- **询单**：订单状态与明细、商品价格/库存/规格、退款政策咨询。
- **退款**：仅「已支付且未发货」订单可申请全额退款，必须经客服后台人工审批；批准后订单变为 `refunded`，驳回则订单不变。
  退款流程会锁定**当前聚焦订单（target）**：Agent 不得对其它订单建单；改退另一笔订单必须由顾客主动点名或明确确认，不会静默替换。

后端 Go + SQLite，前端 React。未配置 `DEEPSEEK_API_KEY` 时自动使用 **Mock 客户端**（规则 + 模板），零成本跑通全流程；配置 key 后使用 DeepSeek 真实 LLM。完整需求见 `.scratch/cs-agent-demo/spec.md`。

## 技术栈

- 后端：Go 1.27.4、[chi](https://github.com/go-chi/chi)、SQLite（`modernc.org/sqlite`，纯 Go，无 CGO，Windows 无需 gcc）。
- 前端：React 19、Vite 8、TypeScript。
- 通信：REST + SSE 流式回复。

## 前置条件

- Go **1.27.4**（以 `backend/go.mod` 为准）。
- Node **22** 与 npm。
- 端口 `:8080`（后端）与 `:5173`（前端）空闲。
- 无 Docker 依赖。

## 快速启动（Mock 模式，零成本）

### 1. 启动后端

```bash
cd backend
go run .
```

首次启动会自动创建并灌入 SQLite 种子数据（默认 `backend/data.db`）。预期日志：

```text
LLM: mock mode (DEEPSEEK_API_KEY not set)
listening on :8080 (db data.db)
```

健康检查：

```bash
curl http://localhost:8080/healthz   # ok
```

### 2. 启动前端

另开一个终端：

```bash
cd frontend
npm install
npm run dev
```

打开：

- 顾客聊天页：<http://localhost:5173/>
- 客服后台：<http://localhost:5173/console>

Vite 开发服务器把 `/api` 代理到 `http://127.0.0.1:8080`（见 `frontend/vite.config.ts`），因此浏览器端使用相对路径即可。

### 3. 走一遍主流程

1. 聊天页选择「张小满」，发送 `我的订单 ORD-1001 到哪了`。
2. 发送 `我要退款 ORD-1001`，再回复理由 `不想要`。
3. 打开（或刷新）客服后台，对 `ORD-1001` 的退款单点击「批准」。
4. 回到聊天页询问订单状态，回复应显示「已退款」。

完整验收步骤见 [`docs/e2e-checklist.md`](docs/e2e-checklist.md)。

## 环境变量

配置模板见 `.env.example`。后端启动时会从当前工作目录向上查找 `.env`（最多 5 层，到仓库根为止），**已设置的进程环境变量优先**。

| 变量 | 默认值 | 说明 |
|---|---|---|
| `ADDR` | `:8080` | 后端监听地址。 |
| `DB_PATH` | `data.db` | SQLite 文件路径，相对**后端进程的工作目录**，不是 `.env` 所在目录。 |
| `DEEPSEEK_API_KEY` | 空 | 为空时使用 Mock 客户端；非空时使用 DeepSeek。 |
| `DEEPSEEK_BASE_URL` | `https://api.deepseek.com` | OpenAI 兼容 API 地址。 |
| `DEEPSEEK_MODEL` | `deepseek-flash` | 模型名。 |

`.env` 中的空值会被忽略。若 `.env` 已配置 key 但想临时强制 Mock，可用显式空进程变量启动（不会被 `.env` 覆盖）：

```bash
DEEPSEEK_API_KEY= go run .
```

## 两种 LLM 模式

### Mock 模式（默认）

- 关键词 → 意图 → 工具调用 → 模板回复，分片模拟流式输出。
- 意图：`query_order` / `query_product` / `refund_policy` / `refund` / `chat`。
- 确定性行为，自动化测试全部使用 Mock。
- 无需网络与密钥，适合演示与验收（AC7）。

### DeepSeek 模式（可选，真实 LLM）

```bash
cp .env.example .env
# 编辑 .env，填入 DEEPSEEK_API_KEY
cd backend
go run .
```

预期日志变为：

```text
LLM: deepseek mode (model deepseek-flash)
```

注意事项：

- `.env` 已被 gitignore，**禁止提交密钥**。
- 真实模式会产生 API 调用与费用；key 无效或网络不可用时会返回 SSE 错误，不会自动降级到 Mock。
- `DEEPSEEK_BASE_URL` / `DEEPSEEK_MODEL` 可按需覆盖。
- AC8（真实 LLM）为可选手工验收项，见验收清单第八节。

## 种子数据

### 顾客与订单

| 顾客 | ID | 订单 | 状态 | 金额 | 可退款 |
|---|---|---|---|---|---|
| 张小满 | 1 | `ORD-1001` | `paid` | ¥99.00（纯棉基础T恤） | ✅ |
| 张小满 | 1 | `ORD-1002` | `shipped` | ¥299.00（轻量防风夹克） | ❌ |
| 李明 | 2 | `ORD-2001` | `pending` | ¥459.00（透气跑鞋） | ❌ |
| 李明 | 2 | `ORD-2002` | `paid` | ¥189.00（通勤双肩包） | ✅ |
| 王芳 | 3 | `ORD-3001` | `completed` | ¥79.00（保温水杯） | ❌ |
| 王芳 | 3 | `ORD-3002` | `delivered` | ¥268.00（双肩包 + 水杯） | ❌ |
| 王芳 | 3 | `ORD-3003` | `refunded` | ¥99.00（纯棉基础T恤） | ❌ |

### 商品

| SKU | 名称 | 价格 | 库存 | 规格 |
|---|---|---|---|---|
| `SKU-TS-001` | 纯棉基础T恤 | ¥99.00 | 120 | 白色/M |
| `SKU-JK-002` | 轻量防风夹克 | ¥299.00 | 40 | 黑色/L |
| `SKU-SN-003` | 透气跑鞋 | ¥459.00 | 25 | 灰白/42 |
| `SKU-BG-004` | 通勤双肩包 | ¥189.00 | 60 | 深蓝/20L |
| `SKU-CP-005` | 保温水杯 | ¥79.00 | 200 | 米白/500ml |

## 常用命令

### 后端（`backend/`）

```bash
go build ./...
go vet ./...
go test ./... -count=1
go test ./internal/api -run 'TestEndToEndMock' -v -count=1   # 全链路 e2e
go test ./internal/domain -v                                 # 退款核心逻辑 TDD
go run .
```

若 `.env` 配置了真实 key，`go test ./...` 会执行 `TestDeepSeekClientLive` 并产生真实网络调用；离线执行：

```bash
go test ./... -skip TestDeepSeekClientLive -count=1
```

### 前端（`frontend/`）

```bash
npm install        # 或 npm ci
npm run dev        # 开发服务器 :5173
npm run lint
npm run build      # tsc -b && vite build（前端验收门槛）
```

## 重置演示数据

种子灌入是幂等的，但**不会**回滚已批准/已驳回的订单状态。需要重新验收时：

1. 停止后端进程。
2. 删除数据库文件（默认 `backend/data.db`，或 `DB_PATH` 指向的文件）。命令在仓库根目录执行；若已在 `backend/` 下，删除 `data.db` 即可。
3. 重新 `go run .`，种子数据会重新创建。

## 客服后台说明

- 会话与退款列表在页面加载时拉取；批准/驳回后会刷新退款列表。
- 后台**不轮询**：若后台标签页一直打开，聊天页新建的退款单需手动刷新页面才出现。从聊天页点击「客服后台」链接会整页加载，自动获取最新数据。
- 后台只展示退款单状态，不展示订单状态；批准后可通过聊天回复或 `GET /api/orders?customer_id=` 核对订单已变为 `refunded`。

## 故障排查（Windows）

- **端口占用**：`:8080` 或 `:5173` 被占用时，后端可改 `ADDR`；前端 Vite 会自动顺延端口，但 `/api` 代理目标固定为 `127.0.0.1:8080`，改后端端口时需同步修改 `frontend/vite.config.ts`。
- **聊天页提示无法加载顾客**：确认后端已启动且 `curl http://localhost:8080/healthz` 返回 `ok`。
- **仍是真实 LLM / 仍是 Mock**：检查当前 shell 与 `.env` 中的 `DEEPSEEK_API_KEY`；显式空值可强制 Mock。
- **数据库位置不对**：`DB_PATH` 相对后端进程工作目录解析；确认在 `backend/` 下启动。
- **Git Bash 下 curl 中文/JSON**：使用单引号包裹 JSON，按需对查询参数做 URL 编码。
- **重复的空会话**：React 开发模式 StrictMode 会双调用 effect，可能产生重复空会话，属 dev-only 现象。
- **`npm run preview` 请求失败**：预览服务器不继承 dev proxy；生产部署需同源反向代理 `/api` 到后端，或直接使用 `npm run dev` 演示。

## 相关文档

- Spec 与 tickets：`.scratch/cs-agent-demo/`
- API 契约：`docs/api.md`
- 端到端验收清单：`docs/e2e-checklist.md`
- 研发流程：`WORKFLOW.md`
- Agent 行为宪法：`AGENTS.md`
- 领域术语：`GLOSSARY.md`
