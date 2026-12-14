package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// MockClient 是零成本规则客户端：关键词→意图→工具调用→模板回复，分片模拟流式。
type MockClient struct{}

// NewMockClient 创建 Mock 客户端。
func NewMockClient() *MockClient { return &MockClient{} }

var (
	policyKeywords = []string{
		"退款政策", "退款规则", "退款规定", "退款流程", "售后政策", "售后规则",
		"退款理由是什么", "退款理由有哪些", "什么理由",
	}
	refundKeywords  = []string{"退款", "退钱", "申请退", "不想要", "拍错", "商品问题", "退货"}
	orderKeywords   = []string{"订单", "物流", "快递", "发货", "到哪", "单号", "签收"}
	productKeywords = []string{
		"商品", "产品", "价格", "多少钱", "库存", "有货", "规格", "尺码", "颜色", "材质",
		"sku", "t恤", "夹克", "跑鞋", "水杯", "双肩包", "背包",
	}
)

// ClassifyIntent 用关键词把用户输入归类到 5 种意图之一。
func ClassifyIntent(text string) Intent {
	lower := strings.ToLower(text)
	has := func(keywords []string) bool {
		for _, kw := range keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				return true
			}
		}
		return false
	}
	switch {
	case has(policyKeywords):
		return IntentRefundPolicy
	case has(refundKeywords):
		return IntentRefund
	case has(orderKeywords):
		return IntentQueryOrder
	case has(productKeywords):
		return IntentQueryProduct
	default:
		return IntentChat
	}
}

// Chat 根据对话历史决定发起工具调用还是直接模板回复。
func (m *MockClient) Chat(ctx context.Context, messages []Message, _ []Tool) (Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(messages) == 0 {
		return newSliceStream(splitText("您好！我可以帮您查询订单、商品与退款政策，也可以协助提交仅退款申请。", 12)), nil
	}

	last := messages[len(messages)-1]
	// set_refund_target 的执行结果不直接回复，而是继续退款流程（追问理由或建单）。
	targetJustSet := last.Role == RoleTool && last.Name == "set_refund_target"
	if last.Role == RoleTool && !targetJustSet {
		return newSliceStream(splitText(renderToolResult(last.Name, last.Content), 12)), nil
	}

	intent := currentIntent(messages)

	switch intent {
	case IntentQueryOrder:
		if orderNo := latestOrderNo(messages); orderNo != "" {
			return toolCallStream("query_order", map[string]string{"order_no": orderNo}), nil
		}
		return toolCallStream("list_orders", map[string]string{}), nil

	case IntentQueryProduct:
		query := productQueryFrom(messages)
		if query == "" {
			return newSliceStream(splitText("请告诉我商品名称或 SKU，例如「跑鞋」「SKU-TS-001」。", 12)), nil
		}
		return toolCallStream("query_product", map[string]string{"query": query}), nil

	case IntentRefundPolicy:
		return toolCallStream("refund_policy", map[string]string{}), nil

	case IntentRefund:
		orderNo := latestOrderNo(messages)
		if orderNo == "" {
			return newSliceStream(splitText("请提供需要退款的订单号（例如 ORD-1001）。", 12)), nil
		}
		// 顾客本轮点名订单号时，先登记聚焦订单，再继续退款流程。
		if !targetJustSet && strings.Contains(strings.ToUpper(lastUserText(messages)), strings.ToUpper(orderNo)) {
			return toolCallStream("set_refund_target", map[string]string{"order_no": orderNo}), nil
		}
		reason := extractReason(lastUserText(messages), pendingQuestionOf(messages) == questionReason)
		if reason == "" {
			return newSliceStream(splitText("请说明退款理由，例如：商品问题 / 拍错 / 不想要 / 其他。", 12)), nil
		}
		return toolCallStream("create_refund", map[string]string{"order_no": orderNo, "reason": reason}), nil

	default:
		return newSliceStream(splitText(
			"您好！我可以帮您查询订单状态、商品信息与退款政策，也可以协助提交仅退款申请。请告诉我您的订单号或想了解的商品。", 12)), nil
	}
}

func toolCallStream(name string, args map[string]string) *sliceStream {
	raw, _ := json.Marshal(args)
	return newSliceStream([]Chunk{{
		ToolCalls: []ToolCall{{ID: "call_1", Name: name, Arguments: string(raw)}},
	}})
}

func lastUserText(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == RoleUser {
			return messages[i].Content
		}
	}
	return ""
}

type pendingQuestion int

const (
	questionNone pendingQuestion = iota
	questionOrder
	questionReason
	questionProduct
)

// pendingQuestionOf 识别上一条 Agent 消息是否是 Mock 的追问模板。
// 只匹配 Mock 自己生成的固定话术，避免把普通回复里的“SKU/订单号”误当成追问。
func pendingQuestionOf(messages []Message) pendingQuestion {
	var lastAssistant string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == RoleAssistant {
			lastAssistant = messages[i].Content
			break
		}
	}
	switch {
	case strings.Contains(lastAssistant, "请说明退款理由"):
		return questionReason
	case strings.Contains(lastAssistant, "请提供需要退款的订单号"):
		return questionOrder
	case strings.Contains(lastAssistant, "请告诉我商品名称"):
		return questionProduct
	default:
		return questionNone
	}
}

// currentIntent 优先用最后一条用户消息分类；当上一条 Agent 消息在追问信息时，
// 继承上一轮的意图（用户可能只回复了一个订单号或退款理由）。
func currentIntent(messages []Message) Intent {
	lastUser := lastUserText(messages)
	intent := ClassifyIntent(lastUser)
	switch pendingQuestionOf(messages) {
	case questionReason:
		// 等待退款理由时，把自由文本当理由；但明确的新请求（查订单/查政策/问商品）要放行。
		switch intent {
		case IntentQueryOrder, IntentRefundPolicy, IntentRefund:
			return intent
		case IntentQueryProduct:
			if hasProductRequestCue(lastUser) {
				return IntentQueryProduct
			}
		}
		return IntentRefund
	case questionOrder, questionProduct:
		if intent == IntentChat {
			return previousIntent(messages)
		}
	}
	return intent
}

// hasProductRequestCue 区分「想买/多少钱」之类的商品请求与「商品质量问题」这类退款理由。
func hasProductRequestCue(text string) bool {
	for _, cue := range []string{
		"买", "多少钱", "价格", "库存", "有货", "规格", "尺码", "颜色", "材质",
		"sku", "推荐", "看看", "查一下",
	} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(cue)) {
			return true
		}
	}
	return false
}

// previousIntent 返回最后一条用户消息之前最近的明确意图。
func previousIntent(messages []Message) Intent {
	skippedLast := false
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != RoleUser {
			continue
		}
		if !skippedLast {
			skippedLast = true
			continue
		}
		if intent := ClassifyIntent(messages[i].Content); intent != IntentChat {
			return intent
		}
	}
	return IntentChat
}

// latestOrderNo 取对话中最近一次出现的订单号，避免旧订单号覆盖新一轮输入。
func latestOrderNo(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != RoleUser {
			continue
		}
		matches := orderNoPattern.FindAllString(messages[i].Content, -1)
		if len(matches) > 0 {
			return strings.ToUpper(matches[len(matches)-1])
		}
	}
	return ""
}

// extractReason 提取退款理由：优先规范枚举；若上一轮在追问理由，
// 接受当前消息的自由文本，但拒绝问句。
func extractReason(text string, reasonPending bool) string {
	text = strings.TrimSpace(text)
	for _, reason := range []string{"商品问题", "拍错", "不想要", "其他"} {
		if strings.Contains(text, reason) {
			return reason
		}
	}
	if idx := strings.Index(text, "理由"); idx >= 0 {
		rest := strings.TrimSpace(text[idx+len("理由"):])
		rest = strings.TrimLeft(rest, "：:是 ")
		if rest != "" && !isQuestion(rest) {
			return rest
		}
		return ""
	}
	if reasonPending && text != "" && !isQuestion(text) {
		return text
	}
	return ""
}

func isQuestion(text string) bool {
	if strings.ContainsAny(text, "?？") {
		return true
	}
	for _, kw := range []string{"什么", "哪些", "怎么", "吗"} {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

// productQueryFrom 从最近的用户消息中抽取商品检索词。
func productQueryFrom(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != RoleUser {
			continue
		}
		if q := extractProductQuery(messages[i].Content); q != "" {
			return q
		}
	}
	return ""
}

var productNoise = strings.NewReplacer(
	"请问", "", "帮我", "", "麻烦", "", "我想", "", "我要", "",
	"想买", "", "要买", "", "买", "", "入手", "",
	"查一下", "", "查询", "", "查查", "", "看一下", "", "看看", "",
	"多少钱", "", "价格", "", "库存", "", "有货吗", "", "有货", "",
	"规格", "", "尺码", "", "颜色", "", "材质", "", "怎么样", "",
	"什么", "", "这个", "", "那个", "", "一下", "",
	"商品", "", "产品", "", "多少", "", "钱", "",
	"的", "", "吗", "", "呢", "", "？", "", "?", "", "，", "", ",", "", "。", "", " ", "",
)

func extractProductQuery(text string) string {
	return strings.TrimSpace(productNoise.Replace(text))
}

func statusLabel(status string) string {
	switch status {
	case "pending":
		return "待支付"
	case "paid":
		return "已支付"
	case "shipped":
		return "已发货"
	case "delivered":
		return "已收货"
	case "completed":
		return "已完成"
	case "refunded":
		return "已退款"
	default:
		return status
	}
}

func money(cents int64) string {
	return fmt.Sprintf("¥%.2f", float64(cents)/100)
}

// renderToolResult 把工具返回的 JSON 渲染成面向顾客的中文回复。
func renderToolResult(name, content string) string {
	switch name {
	case "query_order":
		var payload struct {
			Order *struct {
				OrderNo    string `json:"order_no"`
				Status     string `json:"status"`
				TotalCents int64  `json:"total_cents"`
				Items      []struct {
					ProductName    string `json:"product_name"`
					Qty            int    `json:"qty"`
					UnitPriceCents int64  `json:"unit_price_cents"`
				} `json:"items"`
			} `json:"order"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return "暂时无法查询该订单，请稍后重试。"
		}
		if payload.Error != "" {
			return "暂时无法查询该订单：" + payload.Error
		}
		if payload.Order == nil {
			return "暂时无法查询该订单，请稍后重试。"
		}
		o := payload.Order
		var b strings.Builder
		fmt.Fprintf(&b, "订单 %s 当前状态：%s，金额 %s。", o.OrderNo, statusLabel(o.Status), money(o.TotalCents))
		if len(o.Items) == 0 {
			b.WriteString("该订单暂无商品明细。")
		} else {
			b.WriteString("商品：")
			for i, item := range o.Items {
				if i > 0 {
					b.WriteString("；")
				}
				fmt.Fprintf(&b, "%s ×%d（%s）", item.ProductName, item.Qty, money(item.UnitPriceCents))
			}
			b.WriteString("。")
		}
		return b.String()

	case "list_orders":
		var payload struct {
			Orders []struct {
				OrderNo    string `json:"order_no"`
				Status     string `json:"status"`
				TotalCents int64  `json:"total_cents"`
			} `json:"orders"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return "暂时无法查询订单，请稍后重试。"
		}
		if payload.Error != "" {
			return "暂时无法查询订单：" + payload.Error
		}
		if len(payload.Orders) == 0 {
			return "您名下暂无订单。"
		}
		var parts []string
		for _, o := range payload.Orders {
			parts = append(parts, fmt.Sprintf("%s（%s，%s）", o.OrderNo, statusLabel(o.Status), money(o.TotalCents)))
		}
		return fmt.Sprintf("您名下共有 %d 笔订单：%s。", len(payload.Orders), strings.Join(parts, "、"))

	case "query_product":
		var payload struct {
			Products []struct {
				SKU         string `json:"sku"`
				Name        string `json:"name"`
				Description string `json:"description"`
				PriceCents  int64  `json:"price_cents"`
				Stock       int    `json:"stock"`
				Spec        string `json:"spec"`
			} `json:"products"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return "暂时无法查询商品，请稍后重试。"
		}
		if payload.Error != "" {
			return "暂时无法查询商品：" + payload.Error
		}
		if len(payload.Products) == 0 {
			return "没有找到匹配的商品，请提供更准确的商品名称或 SKU。"
		}
		var lines []string
		for _, p := range payload.Products {
			lines = append(lines, fmt.Sprintf("%s %s：%s，库存 %d 件，规格 %s。%s",
				p.SKU, p.Name, money(p.PriceCents), p.Stock, p.Spec, p.Description))
		}
		return strings.Join(lines, "\n")

	case "refund_policy":
		var payload struct {
			Policy string `json:"policy"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return "暂时无法获取退款政策，请稍后重试。"
		}
		if payload.Error != "" {
			return "暂时无法获取退款政策：" + payload.Error
		}
		if payload.Policy == "" {
			return "暂时无法获取退款政策，请稍后重试。"
		}
		return payload.Policy

	case "create_refund":
		var payload struct {
			Refund *struct {
				ID      int64  `json:"id"`
				OrderNo string `json:"order_no"`
				Reason  string `json:"reason"`
				Status  string `json:"status"`
			} `json:"refund"`
			Created bool   `json:"created"`
			Error   string `json:"error"`
		}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return "退款申请暂时无法处理，请稍后重试。"
		}
		if payload.Error != "" {
			return "无法提交退款：" + payload.Error
		}
		if payload.Refund == nil {
			return "退款申请暂时无法处理，请稍后重试。"
		}
		if payload.Created {
			return fmt.Sprintf("已为您提交退款申请（退款单 #%d），当前状态：待审批。客服将在后台人工审核，请留意后续通知。", payload.Refund.ID)
		}
		return fmt.Sprintf("该订单已有待审批的退款申请（退款单 #%d），无需重复提交。", payload.Refund.ID)

	default:
		return "抱歉，我暂时无法处理该请求。"
	}
}
