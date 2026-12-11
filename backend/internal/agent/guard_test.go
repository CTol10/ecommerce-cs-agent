package agent

import (
	"testing"

	"ecommerce-cs-agent/backend/internal/store"
)

func TestIsAffirmative(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{text: "可以", want: true},
		{text: "确认", want: true},
		{text: "确认。", want: true},
		{text: "好的", want: true},
		{text: "好", want: true},
		{text: "行", want: true},
		{text: "是", want: true},
		{text: "对", want: true},
		{text: "同意", want: true},
		{text: "没问题", want: true},
		{text: "嗯", want: true},
		{text: "OK", want: true},
		{text: "可以，帮我申请吧", want: true},
		{text: "确认将退款对象切换到 ORD-1001 并申请全额退款", want: true},
		{text: "退吧", want: true},
		{text: "就这个", want: true},
		{text: "是的", want: true},
		{text: "对的", want: true},
		{text: "没错", want: true},
		{text: "可以吗", want: false},
		{text: "确认一下，退款多久到账", want: false},
		{text: "想问一下什么时候能退", want: false},
		{text: "那你帮我进行退款申请吧", want: false},
		{text: "不用", want: false},
		{text: "取消", want: false},
		{text: "算了", want: false},
		{text: "不是", want: false},
		{text: "不行", want: false},
		{text: "不要", want: false},
		{text: "为什么", want: false},
		{text: "好的，但是我想先问一下退款多久到账", want: false},
		{text: "", want: false},
	}
	for _, tt := range tests {
		if got := isAffirmative(tt.text); got != tt.want {
			t.Errorf("isAffirmative(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestOrderMentioned(t *testing.T) {
	tests := []struct {
		name    string
		texts   []string
		orderNo string
		want    bool
	}{
		{name: "case insensitive", texts: []string{"我要退款 ord-1001"}, orderNo: "ORD-1001", want: true},
		{name: "not mentioned", texts: []string{"我要退款"}, orderNo: "ORD-1001", want: false},
		{name: "second message", texts: []string{"ORD-1002 不行", "那 ORD-1001 吧"}, orderNo: "ORD-1001", want: true},
		{name: "empty texts", texts: nil, orderNo: "ORD-1001", want: false},
		{name: "empty order", texts: []string{"ORD-1001"}, orderNo: " ", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := orderMentioned(tt.texts, tt.orderNo); got != tt.want {
				t.Fatalf("orderMentioned(%v, %q) = %v, want %v", tt.texts, tt.orderNo, got, tt.want)
			}
		})
	}
}

func TestLooksLikeQuestion(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{text: "ORD-1001 是什么状态", want: true},
		{text: "ORD-1001 到哪了", want: true},
		{text: "这个可以退吗", want: true},
		{text: "多久到账？", want: true},
		{text: "那退 ORD-1001 吧", want: false},
		{text: "帮我退 ORD-1001", want: false},
		{text: "就这个", want: false},
	}
	for _, tt := range tests {
		if got := looksLikeQuestion(tt.text); got != tt.want {
			t.Errorf("looksLikeQuestion(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestMentionsOtherOrder(t *testing.T) {
	tests := []struct {
		text    string
		orderNo string
		want    bool
	}{
		{text: "确认退 ORD-1002", orderNo: "ORD-1001", want: true},
		{text: "确认退 ORD-1001", orderNo: "ORD-1001", want: false},
		{text: "ord-1001 可以", orderNo: "ORD-1001", want: false},
		{text: "可以", orderNo: "ORD-1001", want: false},
		{text: "ORD-1002 和 ORD-1001", orderNo: "ORD-1001", want: true},
	}
	for _, tt := range tests {
		if got := mentionsOtherOrder(tt.text, tt.orderNo); got != tt.want {
			t.Errorf("mentionsOtherOrder(%q, %q) = %v, want %v", tt.text, tt.orderNo, got, tt.want)
		}
	}
}

func TestCustomerTextsExcludesAgentAndSystem(t *testing.T) {
	history := []store.Message{
		{Role: store.RoleCustomer, Content: "ORD-1001 到哪了"},
		{Role: store.RoleAgent, Content: "您的订单 ORD-1001 已支付"},
		{Role: store.RoleSystem, Content: "system note"},
		{Role: store.RoleCustomer, Content: "那退款吧"},
	}
	got := customerTexts(history)
	want := []string{"ORD-1001 到哪了", "那退款吧"}
	if len(got) != len(want) {
		t.Fatalf("customerTexts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("customerTexts[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if lastCustomerMessage(got) != "那退款吧" {
		t.Fatalf("lastCustomerMessage = %q", lastCustomerMessage(got))
	}
	if lastCustomerMessage(nil) != "" {
		t.Fatalf("lastCustomerMessage(nil) should be empty")
	}
}
