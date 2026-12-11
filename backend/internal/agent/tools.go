package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

const refundPolicyText = "退款政策：仅支持「已支付且未发货」订单的**全额仅退款**，不支持部分退款与退货退款。" +
	"申请时需填写退款理由，并提交人工客服审批：审批通过后订单状态变为已退款，驳回则订单保持不变。"

type toolFunc func(ctx context.Context, customerID int64, args json.RawMessage) string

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
			Name:        "create_refund",
			Description: "为订单发起全额仅退款申请（仅 paid 订单可用，提交后等待人工审批）。",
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
		"query_order": func(ctx context.Context, customerID int64, args json.RawMessage) string {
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
			order, err := repo.GetOrderByNo(ctx, in.OrderNo)
			if errors.Is(err, store.ErrNotFound) {
				return errorJSON("未找到订单 " + strings.TrimSpace(in.OrderNo))
			}
			if err != nil {
				return errorJSON("订单查询失败，请稍后重试")
			}
			if order.CustomerID != customerID {
				return errorJSON("该订单不属于当前顾客")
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

		"list_orders": func(ctx context.Context, customerID int64, _ json.RawMessage) string {
			orders, err := repo.ListOrdersByCustomer(ctx, customerID)
			if err != nil {
				return errorJSON("订单查询失败，请稍后重试")
			}
			out := make([]orderBrief, 0, len(orders))
			for _, o := range orders {
				out = append(out, orderBrief{OrderNo: o.OrderNo, Status: string(o.Status), TotalCents: o.TotalCents})
			}
			return mustJSON(map[string]any{"orders": out})
		},

		"query_product": func(ctx context.Context, _ int64, args json.RawMessage) string {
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

		"refund_policy": func(context.Context, int64, json.RawMessage) string {
			return mustJSON(map[string]any{"policy": refundPolicyText})
		},

		"create_refund": func(ctx context.Context, customerID int64, args json.RawMessage) string {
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
			order, err := repo.GetOrderByNo(ctx, in.OrderNo)
			if errors.Is(err, store.ErrNotFound) {
				return errorJSON("未找到订单 " + in.OrderNo)
			}
			if err != nil {
				return errorJSON("订单查询失败，请稍后重试")
			}
			if order.CustomerID != customerID {
				return errorJSON("该订单不属于当前顾客")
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
