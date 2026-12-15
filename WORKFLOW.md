# Agentic Engineering Workflow

> 本文件定义项目中所有 Coding Agent 必须遵守的研发流程。核心原则：先确认需求、再创建 spec 与 ticket、最后才能 Coding。未满足阶段准入条件时，禁止进入下一阶段。

---

## 1. Coding 前置基线（强制执行）

开始 Coding 前，以下任一不满足即禁止 Coding：① 没有对应 spec ② 没有对应 ticket ③ 未切换到 ticket 对应开发分支 ④ ticket 缺明确任务范围和验收标准 ⑤ 存在未确认的关键需求或业务规则 ⑥ 存在未解决的前置依赖 ⑦ 架构/数据结构/核心业务规则/权限变更未获确认。

**Coding 准入检查**（每次 Coding 前 MUST 检查）：对应 spec 已创建；对应 ticket 已创建并关联 spec；ticket 有明确任务描述和验收标准；ticket 依赖已确认；当前分支与 ticket 对应；已读开发规范及代码上下文；无未解决阻断。**只有全部满足才能进入 Coding。**

**文档变更的票务要求：**

- 流程与协作文档（`WORKFLOW.md`、`docs/agents/`、`CLAUDE.md`、`docs/feature-map/`）的修改**不需要** spec/ticket：由人类指令直接发起，仍在 feature 分支提交并创建 PR 由人类合并。
- `AGENTS.md`（Agent 行为宪法）的修改**必须**先有 ticket（写明动机、影响范围、回滚方式），经人类确认后才能实施；ticket 按 Phase 3/7 约定发布为 GitHub Issue 并走 PR。宪法定义 agent 的安全边界，不得以「文档小改」绕过。

---

## 2. 标准研发流程

所有需求必须按以下流程执行，不允许跳过关键节点。

**总流程：** 需求澄清 -> 创建 spec 并发布 issue -> 拆分 ticket 并发布 issue -> 分支与 Coding -> 测试验证 -> 独立代码审查 -> 更新 Feature Map -> 推送分支与创建 PR（关联 issue）-> 人工审查与 Merge -> 归档 Feature Map

### Phase 1：需求澄清（Requirement）

接收 PRD / 功能需求 -> 注入上下文：先读 `docs/feature-map/README.md`，按「按任务找上下文」定位本次需求可能受影响的功能与代码范围（只读 README 索引与命中的 `fXX` 文档，不整仓通读）-> 在开始讨论前，把定位到的上下文范围同步给人类 -> `/grill-with-docs` 深度讨论并确认：业务目标与场景、功能范围与非目标、核心业务规则、异常场景与边界、验收标准 -> 逐项确认不明点 -> 用户确认后进入下一阶段。领域术语沉淀到 `GLOSSARY.md`，不可逆架构决策记 `docs/adr/`（懒加载：仅在出现新术语或决策时创建）。

**Gate 1：需求确认** — 需求目标、功能范围、核心业务规则、验收标准明确，且受影响的功能与代码范围已定位并同步给人类；无影响开发的关键歧义。未通过禁止创建任务并 Coding。

### Phase 2：创建 spec（Spec）

调用 `/to-spec`，基于已确认需求生成结构化 spec 并发布到 issue tracker（本地 `spec.md` + GitHub Issue），须含：需求背景与目标、功能范围、业务规则、关键交互与流程、验收标准、非功能要求 -> 发布 spec issue（`spec` + triage 标签，正文与本地 `spec.md` 一致，本地回填 `Issue: #N`）-> 链接返回用户确认。

**Gate 2：spec 确认** — spec 与已确认需求一致，验收标准可验证，已成功发布到 GitHub Issues 且信息完整，本地已回填 `Issue: #N`。

### Phase 3：任务拆解（Task Planning）

调用 `/to-tickets`，按 spec 拆分可执行 tickets，每个 ticket 须含：任务目标、任务范围、涉及模块、前置依赖、验收标准、测试要求 -> 关联 spec -> 明确前后端及其他任务依赖 -> 逐票发布为 GitHub Issue（`ticket` + triage 标签，`Blocked by: NN` 映射为对应 issue 编号，本地回填 `Issue: #N`）-> 检查可独立开发和验证。

**Gate 3：开发计划确认** — tickets 已创建且关联 spec，边界清晰无职责冲突，依赖明确，每任务有验收标准，每票已发布为 GitHub Issue 并回填编号。未通过禁止进入 Coding。

### Phase 4：分支创建与 Coding（Implementation）

按 ticket 创建/切换开发分支（命名遵循 Git 规范并关联 ticket）-> 阅读 WORKFLOW.md / 开发规范 / `docs/feature-map/README.md` 与对应 `fXX-*.md` / spec / ticket / 相关代码（按 map 按需加载，不整仓通读）-> 再次执行准入检查 -> `/implement`、`/tdd` 前先切 Plan Mode 出计划并人工确认 -> `/implement` 按 ticket 范围实施，不擅自扩大 -> 记录变更与实现说明。

**上下文加载：** 先用 `docs/feature-map/README.md` 的「按任务找上下文」定位功能文档，只读对应 `fXX-*.md` 与最小代码上下文；实现完成后，若功能入口、契约、表结构、状态机、配置或测试发生变化，同步更新对应功能文档（新增/删除功能时更新 README 索引）。

**Coding 期间约束：** 核心数值计算/交易/资金安全/评分拦截代码必须 `/tdd` 测试先行，禁止 `/implement` 跳过测试；多 ticket 按 `Blocked by:` 顺序一次只 implement 一个；命名遵循 `GLOSSARY.md` 术语禁止用词漂移；违反已有 ADR 必须显式提示（如 `Contradicts ADR-xxx`）禁止静默覆盖；不得处理 ticket 范围外需求；不得擅改未授权公共接口/业务规则；发现歧义或方案冲突停止并反馈；需新增任务先创建/更新 ticket。

### Phase 5：测试验证（Testing）

按 ticket 验收标准执行 Lint / Type Check / Unit Test；接口变更跑 API / Integration Test；前后端协作检查接口契约及联调结果 -> 输出测试结果（已执行、通过/失败、未覆盖、遗留问题）。失败返回 Coding 修复后重测。同时核对 `docs/feature-map/` 中引用的路径与测试命令是否仍然有效。

**Gate 4：测试通过** — 必须测试已完成，无阻断性失败，结果真实可追溯。

### Phase 6：独立代码审查（Code Review）

Coding Agent 提交实际 Git Diff -> 调用 `/mattpocock-skills:code-review`（独立 Review Agent），以当前分支相对固定点（如 `main` 或上一 ticket 分支）的 diff 为对象，沿两轴并行审查：**Standards**（是否符合仓库开发规范 `AGENTS.md`/`CLAUDE.md` + Fowler 味道基线）与 **Spec**（是否忠实实现对应 spec/ticket，查需求缺失、越界范围、实现错误）。审查参考 spec/ticket、验收标准、开发规范、`docs/feature-map/`、Git Diff、测试结果，以及 GitHub Issue 上的讨论与标签状态 -> 输出两轴并肩报告（不合并、不重排），有问题返回 Coding Agent 修复后重测重审。

**Gate 5：Review 通过** — Standards 轴的硬违反已修复、判断性味道已处理或记录；Spec 轴的缺失/越界/实现错误已修复；两轴结论与变更一致，已重新验证。

### Phase 7：推送、PR 与交付（Delivery）

**Code Review 通过后，Agent 的交付动作不是“停在本地”，而是“可审查的远端分支 + PR”。** 每个 ticket 必须依次完成：

1. 提交实现与 ticket 更新到对应 feature 分支。
2. `git push -u origin <feature-branch>` 推送分支；推送失败必须停止并反馈，不算交付。
3. 创建 PR（关联 ticket），base 规则：
   - 首个 ticket：`main`
   - 其余 ticket：上一个 ticket 的分支（stacked PR）；上游合并后由人类或 Agent 按需 rebase 并调整 base。
   - stacked PR 的 `Closes #N` 在首次合并时不触发，保留在最终 PR，落入 `main` 后确认对应 issue 已关闭。
4. PR 描述必须含：实现内容、关联 issue（`Part of #<spec>`、`Closes #<ticket>`）、测试结果、Review 结果、遗留问题、回滚方式。
5. 把 PR 链接回填到本地 ticket 的 `## Comments`，状态置为 `ready-for-human`；同时在 GitHub ticket issue 评论 PR 链接并把标签同步为 `ready-for-human`。
6. 检查 CI / Pipeline，把结果同步到 PR。
7. 更新 `docs/feature-map/` 对应功能文档与 README 索引（功能入口/契约/表结构/状态机/配置/测试有变化时）并随 PR 提交；若确认无需变更，在 PR 描述中注明原因。

人类最终审查 -> 人工批准后 Merge -> 更新 ticket 状态交付 -> 归档 Feature Map -> 调用 `/handoff` 导出总结，下个需求开新会话窗口（一需求一窗口）。

**最终 Merge 必须由人类审批，不允许 Agent 擅自合并；强制推送、改写已推送历史、直接推 `main` 等危险操作见 `AGENTS.md`，默认先请求批准。**

### Phase 8：归档 Feature Map（Archive）

人类 merge 后执行：

1. 确认本次变更已写入 `docs/feature-map/` 对应 `fXX-*.md`；新增/删除功能时更新 `README.md` 索引。
2. 在对应功能文档的「最近变更」与 `docs/feature-map/README.md` 的「归档记录」登记日期、feature、ticket/PR。
3. 确认对应 GitHub Issue 已关闭（`Closes` 未触发时手动关闭），标签最终化，本地 ticket 与 issue 编号对应一致。
4. 不另存快照：`docs/feature-map/` 即长期归档；文档保持一屏内，细节链接代码与 spec。
5. 若本次交付未改变功能地图（纯重构/文档），在 PR 中注明「map 无需变更」。

---

## 3. 多 Agent 协作规范

需多个 Agent 协作时，必须先明确任务边界和交付契约。

**前后端协作：** 后端先按 spec 和 ticket 完成接口设计并输出 API Schema / OpenAPI -> 确认接口契约后前端才能依赖开发 -> 前端按契约实现 -> 联调测试 -> 分别代码审查 -> 汇总进入 MR 流程。

**基本要求：** 每个 Agent 有明确 ticket；禁止多 Agent 未协调同时改同一范围；必须传递可验证交付物，不以口头描述代替接口契约；边界冲突时停止冲突部分由主 Agent 协调。

---

## 4. 安全与权限约束（金融反欺诈）

禁止：① 生产敏感数据直接进模型上下文 ② 访问未授权库/服务/系统 ③ 擅改核心风险判定/评分/拦截规则 ④ 未经审批的生产数据写入/删除/迁移 ⑤ 违反账户/权限/交易/案件数据的脱敏与最小权限 ⑥ 未经人工确认改动安全边界及核心业务规则。测试优先用 Mock 或脱敏数据。

---

## 5. 全局禁止事项（MUST NOT）

- 没有 spec / ticket，不得 Coding。
- 不在 ticket 对应分支，不得 Coding。
- 没有明确验收标准，不得 Coding。
- 未确认关键业务规则，不得自行假设实现。
- 未完成测试，不得进入最终 Review。
- 未完成独立 Review，不得申请最终合并。
- 核心数值计算/交易/资金安全/评分拦截代码未走 TDD，不得进入最终 Review。
- 未经人工批准，不得执行最终 Merge。
- 不得伪造测试/Review/CI 结果，不得绕过流程门禁。

---

## 6. 异常处理与停止机制

遇以下情况须停止受影响操作并反馈：需求歧义、ticket 信息缺失/冲突、分支与 ticket 不匹配、涉及未经批准的变更、接口契约冲突、测试无法通过或环境不可用、发现安全/数据/权限风险。

反馈须含：当前阶段、已完成内容、阻断原因、需确认问题、建议处理方式。未经解决，不允许跳过门禁继续推进。

---

## 7. 最终执行原则

```text
PRD / 需求输入 -> /grill-with-docs 讨论并澄清需求 -> 人类确认需求 -> /to-spec 生成 spec 并发布 GitHub Issue -> /to-tickets 拆分 tickets 并逐票发布 GitHub Issue -> 检查 ticket / 验收标准 / 依赖 -> 创建并切换 ticket 对应分支 -> 按 docs/feature-map 加载上下文 -> /implement Coding -> Testing -> /mattpocock-skills:code-review 独立审查 -> 更新 docs/feature-map -> commit + push + 创建 PR（关联 issue）/ CI -> 人工审查与批准 -> Merge（关闭 ticket issue）-> 归档 docs/feature-map / 完成交付
```

**核心约束：spec 与 ticket 是 Coding 的任务依据，分支是 Coding 的执行边界，测试和 Review 是交付门禁，人工审批是最终控制点。**

---

## 8. 定期架构审查

定期（每迭代/每季度）调用 `/improve-codebase-architecture` 做架构健康度审查，输出 HTML 报告（写系统临时目录、不入库）并自动打开浏览器；发现的架构问题或 Multi-Context 拆分建议需人工确认后落地。
