# Ticket 03 — CLI 入口、基线报告与文档

- Issue: #30
- Status: `ready-for-human`
- Type: `task`
- Blocked by: 02

## 目标

提供 `go run ./cmd/eval` 命令行入口（run / compare），产出并提交 Mock 基线报告，补齐使用文档与 Feature Map F09，使评估可被任何人按文档复现。

## 范围

- `backend/cmd/eval/main.go`（新文件）：
  - `run --mode mock|live [--out <dir>]`：默认 mock、默认 `--out ../docs/eval/reports`（相对 `backend/` 工作目录）；加载嵌入场景 → 按模式构造客户端（mock：`agent.NewMockClient()`；live：`agent.NewClient(agent.LoadConfig(), nil)`，缺 `DEEPSEEK_API_KEY` 时在任何场景运行前报错、退出码 1、不写报告）→ 执行 → 写 JSON+Markdown 报告 → stdout 打印汇总表；退出码 0 = 无失败，1 = 有失败 / 配置或加载错误。
  - `compare --base <json> --head <json> [--out <md>]`：默认打印 Markdown 到 stdout，`--out` 写文件；输入不可读或 `schema_version` 不符退出码 1。
  - 参数解析可单测（薄 `main` + 可测 `run(args, stdout, stderr) int`）。
- `docs/eval/reports/`：执行 `go run ./cmd/eval run --mode mock` 生成的基线报告（`.json` + `.md` 同名）并提交。
- `docs/eval/README.md`：用途、两条命令用法、报告命名与目录约定、如何 compare 两个版本、何时重跑、live 模式费用与 key 说明、种子场景增改约定。
- `docs/feature-map/f09-agent-eval.md`：目标 / 入口 / 代码 / 规则 / 测试 / 关联 spec；`docs/feature-map/README.md` 增加「按任务找上下文」行、功能索引 F09、共享上下文提及 `docs/eval/`。
- `README.md`：常用命令 / 验收段补一句 CLI 用法（保持简短）。

## 模块

`backend/cmd/eval`、`docs/eval`、`docs/feature-map`、`README.md`。

## 依赖

02（种子场景与嵌入加载）；01（内核库）。

## 验收标准

- 在 `backend/` 执行 `go run ./cmd/eval run --mode mock`：退出码 0，stdout 汇总与报告一致，默认目录生成 `.json` 与 `.md` 报告，报告含 model / prompt_fingerprint / 逐场景断言明细；对当前 main 的 Mock 实现 0 失败（spec AC1 / AC3）。
- `go run ./cmd/eval compare --base <基线.json> --head <基线.json>` 输出无变化；对两份不同报告正确列出回归 / 修复 / 元数据差异（手造最小报告验证，spec AC6）。
- 显式空 key（`DEEPSEEK_API_KEY= go run ./cmd/eval run --mode live`）报错退出码 1 且未写出报告（spec AC5）；真实 live 运行由人工确认后执行，报告记录真实模型名与 fingerprint。
- `go vet ./...`、`go test ./...` 通过，业务代码与前端未改动（spec AC7）。
- 文档齐备且命令可直接照抄执行（spec AC8）。

## 测试要求

- CLI 参数解析 / 退出码 / 缺 key 分支单测（不触发真实网络）。
- 验收以实际命令执行为准，并在 PR / 评论记录输出摘要；基线报告随 PR 提交。

## Comments

- 分支：待建（基于 ticket 02 分支或 main，见前序 ticket 合并后调整）。
- 2026-12-16：Gate 3 待人工确认（tickets 已拆分并发布为 issue）。
