package agent

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestClassifyIntent(t *testing.T) {
	cases := []struct {
		text string
		want Intent
	}{
		{"我的订单 ORD-1001 到哪了", IntentQueryOrder},
		{"我有哪些订单", IntentQueryOrder},
		{"退款政策是什么", IntentRefundPolicy},
		{"退款规定能说一下吗", IntentRefundPolicy},
		{"我要退款", IntentRefund},
		{"这个跑鞋多少钱", IntentQueryProduct},
		{"SKU-TS-001 有货吗", IntentQueryProduct},
		{"你好呀", IntentChat},
	}
	for _, c := range cases {
		if got := ClassifyIntent(c.text); got != c.want {
			t.Errorf("ClassifyIntent(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

func drain(t *testing.T, stream Stream) (string, []ToolCall) {
	t.Helper()
	var text string
	var calls []ToolCall
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		text += chunk.Content
		calls = append(calls, chunk.ToolCalls...)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return text, calls
}

func TestMockCallsQueryOrderTool(t *testing.T) {
	mock := NewMockClient()
	stream, err := mock.Chat(context.Background(), []Message{
		{Role: RoleSystem, Content: "system"},
		{Role: RoleUser, Content: "我的订单 ORD-1001 到哪了"},
	}, nil)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "query_order" {
		t.Fatalf("expected query_order tool call, got %+v", calls)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].Arguments), &args); err != nil || args["order_no"] != "ORD-1001" {
		t.Fatalf("unexpected args: %s err=%v", calls[0].Arguments, err)
	}
}

func TestMockRefundReasonQuestionDoesNotCreateRefund(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "ORD-1001 退款理由是什么"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "refund_policy" {
		t.Fatalf("expected refund_policy for a question, got %+v", calls)
	}
}

func TestMockReasonQuestionDoesNotSwallowNewRequest(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "我要退款 ORD-1001"},
		{Role: RoleAssistant, Content: "请说明退款理由，例如：商品问题 / 拍错 / 不想要 / 其他。"},
		{Role: RoleUser, Content: "查一下订单 ORD-1002"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "query_order" {
		t.Fatalf("expected query_order, got %+v", calls)
	}
}

func TestMockProductQueryStripsBuyVerb(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "我想买跑鞋"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "query_product" {
		t.Fatalf("expected query_product, got %+v", calls)
	}
	var args map[string]string
	_ = json.Unmarshal([]byte(calls[0].Arguments), &args)
	if args["query"] != "跑鞋" {
		t.Fatalf("expected query 跑鞋, got %q", args["query"])
	}
}

func TestToolResultFailed(t *testing.T) {
	if !toolResultFailed(`{"error":"boom"}`) {
		t.Fatal("expected error payload to be a failure")
	}
	if toolResultFailed(`{"orders":[]}`) {
		t.Fatal("expected business payload to be a success")
	}
	if !toolResultFailed("not json") {
		t.Fatal("expected malformed payload to be a failure")
	}
}

func TestMockUsesLatestOrderNo(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "我的订单 ORD-1001 到哪了"},
		{Role: RoleAssistant, Content: "订单 ORD-1001 当前状态：已支付。"},
		{Role: RoleUser, Content: "ORD-1002 到哪了"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "query_order" {
		t.Fatalf("expected query_order, got %+v", calls)
	}
	var args map[string]string
	_ = json.Unmarshal([]byte(calls[0].Arguments), &args)
	if args["order_no"] != "ORD-1002" {
		t.Fatalf("expected latest order ORD-1002, got %q", args["order_no"])
	}
}

func TestMockAcceptsFreeTextRefundReason(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "我要退款 ORD-1001"},
		{Role: RoleAssistant, Content: "请说明退款理由，例如：商品问题 / 拍错 / 不想要 / 其他。"},
		{Role: RoleUser, Content: "质量太差了"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "create_refund" {
		t.Fatalf("expected create_refund, got %+v", calls)
	}
	var args map[string]string
	_ = json.Unmarshal([]byte(calls[0].Arguments), &args)
	if args["reason"] != "质量太差了" {
		t.Fatalf("expected free-text reason, got %q", args["reason"])
	}
}

func TestMockDoesNotInheritAfterProductAnswer(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "这个跑鞋多少钱"},
		{Role: RoleAssistant, Content: "SKU-SN-003 透气跑鞋：¥459.00，库存 25 件，规格 灰白/42。"},
		{Role: RoleUser, Content: "谢谢"},
	}, nil)
	text, calls := drain(t, stream)
	if len(calls) != 0 {
		t.Fatalf("expected plain chat reply, got tool calls %+v", calls)
	}
	if strings.Contains(text, "没有找到匹配的商品") {
		t.Fatalf("unexpected product re-query: %s", text)
	}
}

func TestMockListsOrdersWithoutOrderNo(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "我有哪些订单"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "list_orders" {
		t.Fatalf("expected list_orders, got %+v", calls)
	}
}

func TestMockProductQueryStripsNoise(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "这个跑鞋多少钱"},
	}, nil)
	_, calls := drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "query_product" {
		t.Fatalf("expected query_product, got %+v", calls)
	}
	var args map[string]string
	_ = json.Unmarshal([]byte(calls[0].Arguments), &args)
	if args["query"] != "跑鞋" {
		t.Fatalf("expected query 跑鞋, got %q", args["query"])
	}
}

func TestMockRefundNeedsReasonThenCallsTool(t *testing.T) {
	mock := NewMockClient()
	ctx := context.Background()

	// 顾客点名订单：先登记聚焦订单。
	stream, _ := mock.Chat(ctx, []Message{
		{Role: RoleUser, Content: "我要退款 ORD-1001"},
	}, nil)
	_, targetCalls := drain(t, stream)
	if len(targetCalls) != 1 || targetCalls[0].Name != "set_refund_target" {
		t.Fatalf("expected set_refund_target, got %+v", targetCalls)
	}

	history := []Message{
		{Role: RoleUser, Content: "我要退款 ORD-1001"},
		{Role: RoleAssistant, ToolCalls: targetCalls},
		{Role: RoleTool, Name: "set_refund_target", Content: `{"target":"ORD-1001","pending":""}`},
	}
	stream, _ = mock.Chat(ctx, history, nil)
	text, calls := drain(t, stream)
	if len(calls) != 0 || !strings.Contains(text, "请说明退款理由") {
		t.Fatalf("expected a question about reason, got text=%q calls=%+v", text, calls)
	}

	history = append(history,
		Message{Role: RoleAssistant, Content: text},
		Message{Role: RoleUser, Content: "不想要"},
	)
	stream, _ = mock.Chat(ctx, history, nil)
	_, calls = drain(t, stream)
	if len(calls) != 1 || calls[0].Name != "create_refund" {
		t.Fatalf("expected create_refund, got %+v", calls)
	}
}

func TestMockRendersOrderAndRefundResults(t *testing.T) {
	mock := NewMockClient()
	ctx := context.Background()

	stream, _ := mock.Chat(ctx, []Message{{
		Role:    RoleTool,
		Name:    "query_order",
		Content: `{"order":{"order_no":"ORD-1001","status":"paid","total_cents":9900,"items":[{"product_name":"纯棉基础T恤","qty":1,"unit_price_cents":9900}]}}`,
	}}, nil)
	text, _ := drain(t, stream)
	for _, want := range []string{"ORD-1001", "已支付", "纯棉基础T恤", "¥99.00"} {
		if !strings.Contains(text, want) {
			t.Fatalf("order reply missing %q: %s", want, text)
		}
	}

	stream, _ = mock.Chat(ctx, []Message{{
		Role:    RoleTool,
		Name:    "create_refund",
		Content: `{"refund":{"id":7,"order_no":"ORD-1001","reason":"不想要","status":"pending_approval"},"created":true}`,
	}}, nil)
	text, _ = drain(t, stream)
	if !strings.Contains(text, "退款单 #7") || !strings.Contains(text, "待审批") {
		t.Fatalf("unexpected refund reply: %s", text)
	}
}

func TestMockRendersToolErrors(t *testing.T) {
	mock := NewMockClient()
	ctx := context.Background()
	cases := []struct {
		tool    string
		content string
		want    string
	}{
		{"list_orders", `{"error":"数据库错误"}`, "数据库错误"},
		{"query_product", `{"error":"数据库错误"}`, "数据库错误"},
		{"query_order", `{"error":"未找到订单 ORD-9"}`, "未找到订单 ORD-9"},
		{"create_refund", `{"error":"订单已发货"}`, "订单已发货"},
	}
	for _, c := range cases {
		stream, _ := mock.Chat(ctx, []Message{{Role: RoleTool, Name: c.tool, Content: c.content}}, nil)
		text, _ := drain(t, stream)
		if !strings.Contains(text, c.want) {
			t.Errorf("%s error not surfaced: %q", c.tool, text)
		}
	}

	stream, _ := mock.Chat(ctx, []Message{{Role: RoleTool, Name: "list_orders", Content: "not json"}}, nil)
	text, _ := drain(t, stream)
	if !strings.Contains(text, "请稍后重试") {
		t.Fatalf("malformed tool output should be a generic error, got %q", text)
	}
}

func TestMockSplitsReplyIntoChunks(t *testing.T) {
	mock := NewMockClient()
	stream, _ := mock.Chat(context.Background(), []Message{
		{Role: RoleTool, Name: "refund_policy", Content: `{"policy":"` + refundPolicyText + `"}`},
	}, nil)
	count := 0
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		if chunk.Content != "" {
			count++
		}
	}
	if count < 2 {
		t.Fatalf("expected multiple stream chunks, got %d", count)
	}
}
