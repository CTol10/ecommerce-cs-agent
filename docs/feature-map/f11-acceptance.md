# F11 端到端验收与文档

## 目标

证明 spec §6 的 AC1–AC10 可复现；提供自动化门禁与人工验收清单。

## 入口

- 自动化：`backend/internal/api/e2e_test.go`。
- 人工：`docs/e2e-checklist.md`。

## 代码 / 文档

- `backend/internal/api/e2e_test.go`：
  - `TestEndToEndMockInquiryAndRefundApprove`（AC1/2/3/4/5/6）；
  - `TestEndToEndMockRefundReject`（AC5 驳回）；
  - `TestEndToEndMockNonRefundableRefund`（AC4 负分支）。
- `docs/e2e-checklist.md`：Mock 手动冒烟、真实 LLM 可选步骤、ticket 09 聚焦订单回归、已知限制。
- `README.md`：启动、配置、种子数据、重置、故障排查。

## 门禁命令

```bash
cd backend
go test ./... -skip TestDeepSeekClientLive -count=1
go vet ./...
go build ./...
go test ./internal/api -run 'TestEndToEndMock' -v -count=1

cd ../frontend
npm run lint
npm run build
```

## 规则

- 真实 LLM 为可选验收（AC8），无 key 时如实记录未执行。
- 人工验收前先重置数据库，避免已审批状态影响断言。
- 未验证项必须如实标注，不伪造通过。

## Spec / Ticket / 文档

- spec §6；ticket 08、09；`README.md`、`docs/e2e-checklist.md`。