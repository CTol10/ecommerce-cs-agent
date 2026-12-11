package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

const refundPolicyText = "退款政策：仅支持「已支付且未发货」订单的**全额仅退款**，不支持部分退款与退货退款。" +
	"申请时需填写退款理由，并提交人工客服审批：审批通过后订单状态变为已退款，驳回则订单保持不变。"

// toolContext 是工具执行时可用的会话上下文。
type toolContext struct {
	CustomerID       int64
	ConversationID   int64
	CustomerMessages []string
}

type toolFunc func(ctx context.Context, tc toolContext, args json.RawMessage) string

func toolDefinitions() []Tool {
	return []Tool{
		{
			Name:        "query_order",
			Description: "按订单号查询订单状态、金额与商品明细。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"order_no": {"type": "string", "description": "订单号，例如 ORD-1001"}
				},
				"required": ["order_no"]
			}`),
		},
		{
			Name:        "list_orders",
			Description: "查询当前顾客名下的全部订单。",
			Parameters:  json.RawMessage(`{"type": "object", "properties": {}}`),
		},
		{
			Name:        "query_product",
			Description: "按商品 ID、SKU 或名称查询商品价格、库存与规格。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "商品 ID、SKU 或名称关键词"}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "refund_policy",
			Description: "查询店铺的退款政策。",
			Parameters:  json.RawMessage(`{"type": "object", "properties": {}}`),
		},
		{
			Name:        "set_refund_target",
			Description: "设定当前聚焦订单。顾客未点名订单号时只登记待确认的候选订单，不会立即生效；顾客确认前不得调用 create_refund。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"order_no": {"type": "string", "description": "要聚焦或切换到的订单号，例如 ORD-1001"}
				},
				"required": ["order_no"]
			}`),
		},
		{
			Name:        "create_refund",
			Description: "为当前聚焦订单发起全额仅退款申请（仅 paid 订单可用，提交后等待人工审批）。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"order_no": {"type": "string", "description": "订单号，例如 ORD-1001"},
					"reason": {"type": "string", "description": "退款理由"}
				},
				"required": ["order_no", "reason"]
			}`),
		},
	}
}

func newToolset(repo *store.Store) map[string]toolFunc {
	return map[string]toolFunc{
		"query_order": func(ctx context.Context, tc toolContext, args json.RawMessage) string {
			var in struct {
				OrderNo string `json:"order_no"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return errorJSON("参数格式错误")
			}
			in.OrderNo = strings.ToUpper(strings.TrimSpace(in.OrderNo))
			if in.OrderNo == "" {
				return errorJSON("缺少订单号")
			}
			order, err := loadOwnedOrder(ctx, repo, tc, in.OrderNo)
			if err != nil {
				return errorJSON(err.Error())
			}

			items, err := repo.ListOrderItems(ctx, order.ID)
			if err != nil {
				return errorJSON("订单明细查询失败，请稍后重试")
			}
			out := make([]orderItemOut, 0, len(items))
			for _, it := range items {
				name := fmt.Sprintf("商品 #%d", it.ProductID)
				if p, err := repo.GetProduct(ctx, it.ProductID); err == nil {
					name = p.Name
				}
				out = append(out, orderItemOut{
					ProductName:    name,
					Qty:            it.Qty,
					UnitPriceCents: it.UnitPriceCents,
				})
			}
			return mustJSON(map[string]any{
				"order": orderOut{
					OrderNo:    order.OrderNo,
					Status:     string(order.Status),
					TotalCents: order.TotalCents,
					Items:      out,
				},
			})
		},

		"list_orders": func(ctx context.Context, tc toolContext, _ json.RawMessage) string {
			orders, err := repo.ListOrdersByCustomer(ctx, tc.CustomerID)
			if err != nil {
				return errorJSON("订单查询失败，请稍后重试")
			}
			out := make([]orderBrief, 0, len(orders))
			for _, o := range orders {
				out = append(out, orderBrief{OrderNo: o.OrderNo, Status: string(o.Status), TotalCents: o.TotalCents})
			}
			return mustJSON(map[string]any{"orders": out})
		},

		"query_product": func(ctx context.Context, _ toolContext, args json.RawMessage) string {
			var in struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(args, &in); err != nil || strings.TrimSpace(in.Query) == "" {
				return errorJSON("缺少商品名称或 SKU")
			}
			products, err := repo.FindProducts(ctx, in.Query)
			if err != nil {
				return errorJSON("商品查询失败，请稍后重试")
			}
			out := make([]productOut, 0, len(products))
			for _, p := range products {
				out = append(out, productOut{
					SKU:         p.SKU,
					Name:        p.Name,
					Description: p.Description,
					PriceCents:  p.PriceCents,
					Stock:       p.Stock,
					Spec:        p.Spec,
				})
			}
			return mustJSON(map[string]any{"products": out})
		},

		"refund_policy": func(context.Context, toolContext, json.RawMessage) string {
			return mustJSON(map[string]any{"policy": refundPolicyText})
		},

		"set_refund_target": func(ctx context.Context, tc toolContext, args json.RawMessage) string {
			orderNo, parseErr := decodeTargetArgs(args)
			if parseErr != nil {
				return errorJSON(parseErr.Error())
			}
			if _, err := loadOwnedOrder(ctx, repo, tc, orderNo); err != nil {
				return errorJSON(err.Error())
			}

			target, err := repo.GetConversationTarget(ctx, tc.ConversationID)
			if err != nil {
				return errorJSON("读取聚焦订单失败，请稍后重试")
			}
			if target.OrderNo == orderNo {
				if err := repo.SaveConversationTarget(ctx, tc.ConversationID, orderNo, ""); err != nil {
					return errorJSON("保存聚焦订单失败，请稍后重试")
				}
				log.Printf("agent: target set conversation=%d order=%s", tc.ConversationID, orderNo)
				return mustJSON(map[string]any{"target": orderNo, "pending": ""})
			}
			latest := lastCustomerMessage(tc.CustomerMessages)
			if orderMentioned([]string{latest}, orderNo) && !looksLikeQuestion(latest) {
				// 顾客本轮明确点名要退该订单（不是询问），视为顾客主动设定/切换，无需二次确认。
				if err := repo.SaveConversationTarget(ctx, tc.ConversationID, orderNo, ""); err != nil {
					return errorJSON("保存聚焦订单失败，请稍后重试")
				}
				log.Printf("agent: target switched by customer conversation=%d from=%s to=%s", tc.ConversationID, target.OrderNo, orderNo)
				return mustJSON(map[string]any{"target": orderNo, "pending": ""})
			}
			// 顾客没有点名订单号（例如只说「最贵的」）：只能登记待确认，不能直接生效。
			if err := repo.SaveConversationTarget(ctx, tc.ConversationID, target.OrderNo, orderNo); err != nil {
				return errorJSON("保存聚焦订单失败，请稍后重试")
			}
			log.Printf("agent: target pending conversation=%d current=%s proposed=%s", tc.ConversationID, target.OrderNo, orderNo)
			return mustJSON(map[string]any{
				"target":  target.OrderNo,
				"pending": orderNo,
				"message": "已记录待确认的聚焦订单，尚未生效。请向顾客说明候选订单是 " + orderNo +
					"（订单号、金额与状态），并请顾客明确回复确认；不要在确认前调用 create_refund。",
			})
		},

		"create_refund": func(ctx context.Context, tc toolContext, args json.RawMessage) string {
			var in struct {
				OrderNo string `json:"order_no"`
				Reason  string `json:"reason"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return errorJSON("参数格式错误")
			}
			in.OrderNo = strings.ToUpper(strings.TrimSpace(in.OrderNo))
			in.Reason = strings.TrimSpace(in.Reason)
			if in.OrderNo == "" {
				return errorJSON("缺少订单号")
			}
			if in.Reason == "" {
				return errorJSON("请提供退款理由")
			}
			order, err := loadOwnedOrder(ctx, repo, tc, in.OrderNo)
			if err != nil {
				return errorJSON(err.Error())
			}
			if err := checkRefundTarget(ctx, repo, tc, in.OrderNo); err != nil {
				return errorJSON(err.Error())
			}

			refund, created, err := repo.CreateRefund(ctx, order.ID, domain.RefundReason(in.Reason))
			if err != nil {
				return errorJSON(refundErrorMessage(err))
			}
			return mustJSON(map[string]any{
				"refund": refundOut{
					ID:      refund.ID,
					OrderNo: order.OrderNo,
					Reason:  string(refund.Reason),
					Status:  string(refund.Status),
				},
				"created": created,
			})
		},
	}
}

type orderItemOut struct {
	ProductName    string `json:"product_name"`
	Qty            int    `json:"qty"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type orderOut struct {
	OrderNo    string         `json:"order_no"`
	Status     string         `json:"status"`
	TotalCents int64          `json:"total_cents"`
	Items      []orderItemOut `json:"items"`
}

type orderBrief struct {
	OrderNo    string `json:"order_no"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
}

type productOut struct {
	SKU         string `json:"sku"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Stock       int    `json:"stock"`
	Spec        string `json:"spec"`
}

type refundOut struct {
	ID      int64  `json:"id"`
	OrderNo string `json:"order_no"`
	Reason  string `json:"reason"`
	Status  string `json:"status"`
}

// loadOwnedOrder 查询订单并校验归属，复用各工具的错误文案。
func loadOwnedOrder(ctx context.Context, repo *store.Store, tc toolContext, orderNo string) (domain.Order, error) {
	order, err := repo.GetOrderByNo(ctx, orderNo)
	if errors.Is(err, store.ErrNotFound) {
		return domain.Order{}, fmt.Errorf("未找到订单 %s", orderNo)
	}
	if err != nil {
		return domain.Order{}, errors.New("订单查询失败，请稍后重试")
	}
	if order.CustomerID != tc.CustomerID {
		return domain.Order{}, errors.New("该订单不属于当前顾客")
	}
	return order, nil
}

func errorJSON(msg string) string {
	return mustJSON(map[string]string{"error": msg})
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"内部序列化失败"}`
	}
	return string(b)
}

func refundErrorMessage(err error) string {
	switch {
	case errors.Is(err, domain.ErrOrderNotRefundable):
		if msg := detailAfterColon(err.Error()); msg != "" {
			return msg
		}
		return "订单当前状态不支持退款"
	case errors.Is(err, domain.ErrReasonRequired):
		return "请提供退款理由"
	case errors.Is(err, store.ErrNotFound):
		return "未找到订单"
	default:
		return "退款申请失败，请稍后重试"
	}
}

func detailAfterColon(s string) string {
	if i := strings.Index(s, ": "); i >= 0 {
		return s[i+2:]
	}
	return ""
}
