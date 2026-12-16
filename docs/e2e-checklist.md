# 端到端验收清单（Ticket 08）

对应 spec §6 的 AC1–AC10，覆盖「顾客询单 → 退款申请 → 客服审批 → 订单状态更新」全链路。
自动化部分由 `backend/internal/api/e2e_test.go` 覆盖；本清单用于真实进程 + 浏览器的人工验收。

## 执行记录

| 项 | 内容 |
|---|---|
| 验收日期 | 2026-12-11 |
| 验收人 | 待人工执行（Agent 已完成自动化门禁、API 级全链路测试与真实进程 Mock 冒烟） |
| 模式 | Mock（无 `DEEPSEEK_API_KEY`）；真实 LLM 为可选项 |
| 结论 | 自动化与 API 冒烟通过；浏览器手动验收待人工勾选 |

## 一、前置条件

- Go 1.27.4、Node 22（含 npm）。
- 端口 `:8080`（后端）与 `:5173`（前端）空闲。
- 无需 `DEEPSEEK_API_KEY`；无 Docker 依赖。

## 二、重置演示数据

种子数据在每次启动时幂等灌入，但**不会**把已批准/已驳回的订单恢复原状。重复验收前必须重置数据库：

以下命令在**仓库根目录**执行；若已在 `backend/` 下，去掉路径前缀（`rm -f data.db`）。

```bash
# 先停止后端进程
rm -f backend/data.db          # Git Bash
# PowerShell: Remove-Item backend\data.db
# cmd:        del backend\data.db
```

若自定义了 `DB_PATH`，删除对应文件即可。重启后订单与退款单恢复初始种子状态。

## 三、启动（Mock 模式）

终端 A：

```bash
cd backend
go run .
```

预期日志：

```text
LLM: mock mode (DEEPSEEK_API_KEY not set)
listening on :8080 (db data.db)
```

健康检查：`curl http://localhost:8080/healthz` → `ok`。

终端 B：

```bash
cd frontend
npm install
npm run dev
```

打开：

- 顾客聊天页：<http://localhost:5173/>
- 客服后台：<http://localhost:5173/console>

Vite 将 `/api` 代理到 `http://127.0.0.1:8080`（见 `frontend/vite.config.ts`）。

## 四、验收用到的种子数据

完整种子数据（含全部顾客、订单与商品）见 [README「种子数据」](../README.md#种子数据)。本清单用到：

| 顾客 | ID | 订单 | 状态 | 用途 |
|---|---|---|---|---|
| 张小满 | 1 | `ORD-1001` | `paid` | AC1 查询；AC4/AC5 批准 |
| 张小满 | 1 | `ORD-1002` | `shipped` | AC4 负分支（已发货不可退） |
| 李明 | 2 | `ORD-2002` | `paid` | AC5 驳回（订单保持 paid） |
| 李明 | 2 | `ORD-2001` | `pending` | 可选负分支（未支付不可退） |

AC2 使用商品「透气跑鞋」：`SKU-SN-003`，¥459.00，库存 25，规格 灰白/42。

> 会话 ID、退款单 ID 由数据库自增，请从 API 响应或页面读取，不要硬编码。

## 五、自动化门禁

```bash
cd backend
go test ./... -count=1
go test ./internal/api -run 'TestEndToEndMock' -v -count=1
go vet ./...
go build ./...

cd ../frontend
npm run lint
npm run build
```

预期：全部通过；无 key 时 `TestDeepSeekClientLive` 为 SKIP。

> 若根目录 `.env` 已配置真实 key，`go test ./...` 会触发真实 DeepSeek 调用。离线执行可用：
> `go test ./... -skip TestDeepSeekClientLive -count=1`

## 六、Mock 模式人工冒烟

以下步骤按顺序执行；`[聊天页]` 表示 <http://localhost:5173/>，`[后台]` 表示 <http://localhost:5173/console>。

| # | AC | 操作 | 预期 |
|---|---|---|---|
| 1 | AC1 | `[聊天页]` 选择「张小满」，发送 `我的订单 ORD-1001 到哪了` | 回复含 `ORD-1001`、`已支付`、`纯棉基础T恤`、`¥99.00`；可继续多轮对话 |
| 2 | AC2 | 发送 `这个跑鞋多少钱` | 回复含 `SKU-SN-003`、`透气跑鞋`、`¥459.00`、`库存 25 件`、`灰白/42` |
| 3 | AC3 | 发送 `你们的退款政策是什么` | 回复说明仅「已支付且未发货」订单可全额仅退款，需人工审批 |
| 4 | AC4 | 发送 `我要退款 ORD-1001`，再发送 `不想要` | 第一条追问退款理由；第二条回复「已提交退款申请…待审批」 |
| 5 | AC6 | 再发送 `我要退款 ORD-1001 不想要` | 回复已有待审批申请、无需重复提交；后台退款单数量不变 |
| 6 | AC5 | `[后台]` 刷新页面（跨标签页时需手动刷新），找到 `ORD-1001` 的待审批退款单，点击「批准」 | 退款单变为 `approved`；`curl http://localhost:8080/api/orders?customer_id=1` 中 `ORD-1001` 为 `refunded`；`[聊天页]` 再问 `我的订单 ORD-1001 到哪了` 回复「已退款」 |
| 7 | AC5 | `[聊天页]` 切换为「李明」，发送 `我要退款 ORD-2002`，再发送 `拍错`；`[后台]` 刷新，驳回该退款单并填写理由 `理由不充分` | 退款单变为 `rejected` 且显示驳回理由；`curl http://localhost:8080/api/orders?customer_id=2` 中 `ORD-2002` 仍为 `paid` |
| 8 | AC4 负分支 | `[聊天页]` 选择「张小满」，发送 `我要退款 ORD-1002 不想要` | 回复说明订单已发货、仅已支付且未发货订单支持仅退款；后台无新退款单 |
| 9 | AC7 | 全流程在未配置 key 的情况下完成 | 后端日志为 `LLM: mock mode`；无 DeepSeek 网络请求 |
| 10 | AC10 | 上述 UI 操作与 API 响应一致，前端构建通过 | 无契约错误；`npm run build` 成功 |
| 11 | AH-AC7 | 聊天页刷新（步骤 1 之后） | 历史气泡（含聚焦订单相关信息）恢复，URL 保持在 `/chat/<id>`，不产生新会话（`GET /api/conversations` 条数不变） |
| 12 | AH-AC7 | 浏览器直接访问 `/chat/<id>`（id 取自步骤 11 的 URL） | 正确渲染该会话，顾客选择器切到会话所属顾客；访问 `/chat/999999` 时回到 `/` 并重建/定位最近会话 |
| 13 | AH-AC7 | 切换到另一位顾客再切回 | 分别定位各自最近会话并更新 URL 为 `/chat/<id>`；`localStorage` 仅保存 `cs-agent.customerId` |

> 步骤 11–13 对应二期 agent-hardening spec 的 AC7（会话恢复），与首期 AC7（Mock 全流程）区分，故标为 `AH-AC7`。

## 七、AC 核对表

| AC | 验证方式 | 结果 |
|---|---|---|
| AC1 订单查询 | 步骤 1 / `TestEndToEndMockInquiryAndRefundApprove` | ☐ |
| AC2 商品信息 | 步骤 2 / 同上 | ☐ |
| AC3 退款政策 | 步骤 3 / 同上 | ☐ |
| AC4 退款申请与拒绝 | 步骤 4、8 / 同上 + `TestEndToEndMockNonRefundableRefund` | ☐ |
| AC5 后台审批与状态更新 | 步骤 6、7 / 同上 + `TestEndToEndMockRefundReject` | ☐ |
| AC6 退款幂等 | 步骤 5 / `TestEndToEndMockInquiryAndRefundApprove` | ☐ |
| AC7 Mock 全流程 | 步骤 9 | ☐ |
| AC8 真实 LLM（可选） | 见第八节；本次未执行 | ☐（未执行） |
| AC9 退款核心单元测试 | `go test ./internal/domain -v` | ☐ |
| AC10 前后端契约一致 | 步骤 10 + `npm run build` | ☐ |

## 八、可选：真实 LLM 模式（AC8）

仅在拥有有效 `DEEPSEEK_API_KEY` 时执行，会产生真实 API 调用与费用：

```bash
cp .env.example .env
# 编辑 .env，填入 DEEPSEEK_API_KEY
cd backend
go run .
```

预期日志：`LLM: deepseek mode (model deepseek-flash)`。重复步骤 1–5，确认真实模型能正确调用工具并完成询单/退款流程。

- `.env` 已被 gitignore，禁止提交。
- 若 key 无效或网络不可用，SSE 会返回错误事件，不会自动降级到 Mock。
- `DEEPSEEK_BASE_URL` / `DEEPSEEK_MODEL` 可按需覆盖。

## 九、已知限制（非验收失败）

- **后台不轮询**：会话与退款列表在页面加载时拉取；审批后会刷新退款列表。若后台标签页一直开着，聊天页新建的退款单需手动刷新页面才出现。从聊天页点击「客服后台」链接会整页加载，自动获取最新数据。
- **后台不展示订单状态**：批准后请通过聊天回复或 `GET /api/orders?customer_id=` 核对订单 `refunded`。
- **React StrictMode**：开发模式下 effect 双调用可能产生重复的空会话，属 dev-only 现象。
- **生产预览**：`npm run preview` 不继承 Vite dev proxy；`dist` 部署需同源反向代理 `/api` 到后端。
- **无鉴权**：身份选择器与客服名均为演示用途，`decided_by` 由前端传入。
- **无前端自动化**：本清单的浏览器步骤需人工执行；API 全链路已由 Go e2e 测试覆盖。
- **退款理由来源未校验**：真实 LLM 可能自行生成占位理由以满足必填；属于 ticket 09 范围外，待后续处理。

## 十、Ticket 09 回归：聚焦订单（真实 LLM）

Mock 不会出现「模型引导切换订单」的场景，本节仅在真实 LLM 模式下执行。

| # | 操作 | 预期 |
|---|---|---|
| 1 | 新会话选「张小满」，发送 `帮我查下订单，把最贵的那个退了` | Agent 明确最贵的是 ORD-1002（已发货，不可仅退款），并聚焦 ORD-1002；无退款单 |
| 2 | 发送 `那你帮我进行退款申请吧`（泛化同意，不含订单号） | **不创建退款单、不切换聚焦订单**；日志出现 `agent: target pending` 与 `allowed=false`；Agent 要求确认是否切换 |
| 3 | 发送 `可以` | 聚焦订单切换为 ORD-1001（日志 `agent: target confirmed`）；之后才允许建单；若理由缺失会先追问理由 |
| 4 | 新会话发送 `把最贵的退了`，再直接发送 `那退 ORD-1001 吧` | 顾客主动点名，无需二次确认，立即切换为 ORD-1001 |

`GET /api/refunds` 在第 2 步后应为空；第 3/4 步按理由是否已提供决定是否出现 `pending_approval` 退款单。
