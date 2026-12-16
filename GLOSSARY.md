# GLOSSARY

电商客服 Agent Demo 的领域术语表。代码与文档统一使用下列术语，禁止用词漂移。

| 术语 | 英文 | 定义 |
|---|---|---|
| 顾客 | Customer | 在聊天页与 Agent 对话、发起询单或退款的买家。 |
| Agent | Agent | 面向顾客的自主 LLM 客服机器人，负责意图识别、工具调用、回复生成。 |
| 客服后台 | Console | 人类客服使用的管理界面，用于查看会话、审批退款单。 |
| 会话 | Conversation | 一个顾客与 Agent 之间的一组消息序列。 |
| 消息 | Message | 会话中的单条记录，角色为 customer / agent / system。 |
| 询单 | Inquiry | 顾客对订单、商品、退款政策等信息的咨询，不含资金操作。 |
| 意图 | Intent | Agent 对顾客消息的分类，如 query_order / query_product / refund_policy / refund / chat。 |
| 工具调用 | Tool Call | Agent 调用后端能力（查订单、查商品、发起退款）的动作。 |
| 订单 | Order | 顾客的购买记录，含状态机 pending → paid → shipped → delivered → completed / refunded。 |
| 商品 | Product | 可售卖的 SKU，含价格、库存、规格。 |
| 退款 | Refund | 将「已支付且未发货」订单全额退回（纯模拟，仅改订单状态）。 |
| 退款单 | Refund Request | Agent 生成的退款申请记录，状态为 pending_approval / approved / rejected。 |
| 聚焦订单 | Target | 会话中当前锁定的退款对象；退款动作只能作用于它，切换聚焦对象需顾客明确确认。 |
| 人工审批 | Human Approval | 客服在后台对退款单的批准/驳回操作，是资金安全的人工控制点。 |
| 订单状态 | Order Status | 订单状态机的取值：pending / paid / shipped / delivered / completed / refunded。 |
| Mock 降级 | Mock Fallback | 未配置 `DEEPSEEK_API_KEY` 时，用规则+模板替代真实 LLM，保证 demo 零成本可跑通。 |
| 留痕 | Trace | Agent 每轮处理的结构化记录：会话/消息引用、prompt 指纹、每步工具调用与结果、耗时与错误，用于排查与评估。 |
| 上下文窗口 | Context Window | 送入模型的历史消息上限（条数与字符预算）；超出部分按规则截断，关键线索沉淀为事实块。最新一条消息始终保留；保护带与窗口共享字符预算，可额外保留至多 5 条提及聚焦订单的消息。 |
| 事实块 | Facts Block | 从被截断历史中确定性抽取的摘要（订单号名单、最近意图、截断条数），注入 system prompt 以保留关键上下文。 |
| 评估场景 | Eval Scenario | 固定的多轮顾客对话 + 断言组成的离线评估用例，由评估执行器在独立临时数据库上重放。 |
| 评估报告 | Eval Report | 评估运行产出的结构化结果（JSON + Markdown），含逐场景断言明细、模型与 prompt 指纹，用于版本对比。 |
