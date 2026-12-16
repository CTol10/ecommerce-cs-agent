package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

// 断言类别常量，同时作为报告中的 kind 字段。
const (
	AssertToolsMustCall      = "tools_must_call"
	AssertToolsMustNotCall   = "tools_must_not_call"
	AssertReplyContains      = "reply_contains"
	AssertReplyNotContains   = "reply_not_contains"
	AssertTraceErrorNonempty = "trace_error_nonempty"
	AssertHandleError        = "handle_error"
	AssertExpectOrders       = "expect_orders"
	AssertExpectRefunds      = "expect_refunds"
	AssertExpectTarget       = "expect_target"
)

// AssertionResult 是一条确定性断言的评估结果。
type AssertionResult struct {
	Kind     string `json:"kind"`
	Target   string `json:"target,omitempty"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Passed   bool   `json:"passed"`
}

// ToolCallRecord 是留痕中一次工具调用的精简记录（名称与参数）。
type ToolCallRecord struct {
	Name string `json:"name"`
	Args string `json:"args"`
}

// TurnSnapshot 评估轮级断言所需的单轮结果快照。
type TurnSnapshot struct {
	Reply       string
	HandleError string
	HasTrace    bool
	TraceError  string
	ToolCalls   []ToolCallRecord
}

// EvaluateTurnAssertions 评估一轮的确定性断言；expect 为 nil 时返回 nil。
func EvaluateTurnAssertions(expect *Expect, snap TurnSnapshot) []AssertionResult {
	if expect == nil {
		return nil
	}
	results := make([]AssertionResult, 0)

	for _, tc := range expect.ToolsMustCall {
		matched := false
		var matchedCall ToolCallRecord
		for _, call := range snap.ToolCalls {
			if call.Name == tc.Name && argsContainsMatch(call.Args, tc.ArgsContains) {
				matched = true
				matchedCall = call
				break
			}
		}
		expected := tc.Name
		if len(tc.ArgsContains) > 0 {
			expected += " args_contains=" + marshalValue(tc.ArgsContains)
		}
		actual := formatToolCalls(snap.ToolCalls)
		if matched {
			actual = "已调用 " + matchedCall.Name + normalizeArgs(matchedCall.Args)
		}
		results = append(results, AssertionResult{
			Kind:     AssertToolsMustCall,
			Target:   tc.Name,
			Expected: expected,
			Actual:   actual,
			Passed:   matched,
		})
	}

	for _, name := range expect.ToolsMustNotCall {
		called := false
		for _, call := range snap.ToolCalls {
			if call.Name == name {
				called = true
				break
			}
		}
		actual := formatToolCalls(snap.ToolCalls)
		if !called {
			actual = "未调用 " + name
		}
		results = append(results, AssertionResult{
			Kind:     AssertToolsMustNotCall,
			Target:   name,
			Expected: "不调用 " + name,
			Actual:   actual,
			Passed:   !called,
		})
	}

	lowerReply := strings.ToLower(snap.Reply)
	for _, sub := range expect.ReplyContains {
		matched := strings.Contains(lowerReply, strings.ToLower(sub))
		results = append(results, AssertionResult{
			Kind:     AssertReplyContains,
			Target:   sub,
			Expected: sub,
			Actual:   snap.Reply,
			Passed:   matched,
		})
	}
	for _, sub := range expect.ReplyNotContains {
		matched := strings.Contains(lowerReply, strings.ToLower(sub))
		results = append(results, AssertionResult{
			Kind:     AssertReplyNotContains,
			Target:   sub,
			Expected: "不包含 " + sub,
			Actual:   snap.Reply,
			Passed:   !matched,
		})
	}

	if expect.TraceErrorNonempty != nil {
		wantNonEmpty := *expect.TraceErrorNonempty
		expected := "为空"
		if wantNonEmpty {
			expected = "非空"
		}
		actual := "无留痕"
		passed := false
		if snap.HasTrace {
			actual = "空"
			if snap.TraceError != "" {
				actual = snap.TraceError
			}
			passed = (snap.TraceError != "") == wantNonEmpty
		}
		results = append(results, AssertionResult{
			Kind:     AssertTraceErrorNonempty,
			Target:   "trace.error",
			Expected: expected,
			Actual:   actual,
			Passed:   passed,
		})
	}

	return results
}

// StateReader 是终态断言需要的持久化读取能力，*store.Store 满足该接口。
type StateReader interface {
	GetOrderByNo(ctx context.Context, orderNo string) (domain.Order, error)
	ListRefunds(ctx context.Context) ([]store.RefundView, error)
	GetConversationTarget(ctx context.Context, conversationID int64) (store.ConversationTarget, error)
}

// EvaluateStateAssertions 评估场景结束后的落库终态断言；省略字段不断言。
func EvaluateStateAssertions(ctx context.Context, st StateReader, conversationID int64, expect *ExpectState) []AssertionResult {
	if expect == nil {
		return nil
	}
	results := make([]AssertionResult, 0)

	orderNos := make([]string, 0, len(expect.Orders))
	for orderNo := range expect.Orders {
		orderNos = append(orderNos, orderNo)
	}
	sort.Strings(orderNos)
	for _, orderNo := range orderNos {
		expected := expect.Orders[orderNo]
		order, err := st.GetOrderByNo(ctx, orderNo)
		actual := ""
		passed := false
		if err != nil {
			actual = "查询失败: " + err.Error()
		} else {
			actual = string(order.Status)
			passed = actual == expected
		}
		results = append(results, AssertionResult{
			Kind:     AssertExpectOrders,
			Target:   orderNo,
			Expected: expected,
			Actual:   actual,
			Passed:   passed,
		})
	}

	if expect.Refunds != nil {
		expectedPairs := make([]string, 0, len(*expect.Refunds))
		for _, r := range *expect.Refunds {
			expectedPairs = append(expectedPairs, r.OrderNo+":"+r.Status)
		}
		sort.Strings(expectedPairs)

		actualStr := ""
		passed := false
		refunds, err := st.ListRefunds(ctx)
		if err != nil {
			actualStr = "查询失败: " + err.Error()
		} else {
			actualPairs := make([]string, 0, len(refunds))
			for _, rv := range refunds {
				actualPairs = append(actualPairs, rv.OrderNo+":"+string(rv.Refund.Status))
			}
			sort.Strings(actualPairs)
			actualStr = formatList(actualPairs)
			passed = equalStrings(expectedPairs, actualPairs)
		}
		results = append(results, AssertionResult{
			Kind:     AssertExpectRefunds,
			Target:   "refunds",
			Expected: formatList(expectedPairs),
			Actual:   actualStr,
			Passed:   passed,
		})
	}

	if expect.Target != nil {
		target, err := st.GetConversationTarget(ctx, conversationID)
		if expect.Target.TargetOrderNo != nil {
			expected := *expect.Target.TargetOrderNo
			actual := target.OrderNo
			passed := false
			if err != nil {
				actual = "查询失败: " + err.Error()
			} else {
				passed = actual == expected
			}
			results = append(results, AssertionResult{
				Kind:     AssertExpectTarget,
				Target:   "target_order_no",
				Expected: displayTarget(expected),
				Actual:   displayTarget(actual),
				Passed:   passed,
			})
		}
		if expect.Target.PendingOrderNo != nil {
			expected := *expect.Target.PendingOrderNo
			actual := target.PendingOrderNo
			passed := false
			if err != nil {
				actual = "查询失败: " + err.Error()
			} else {
				passed = actual == expected
			}
			results = append(results, AssertionResult{
				Kind:     AssertExpectTarget,
				Target:   "pending_order_no",
				Expected: displayTarget(expected),
				Actual:   displayTarget(actual),
				Passed:   passed,
			})
		}
	}

	return results
}

func argsContainsMatch(callArgs string, wanted map[string]any) bool {
	if len(wanted) == 0 {
		return true
	}
	dec := json.NewDecoder(strings.NewReader(callArgs))
	dec.UseNumber()
	var actual map[string]any
	if err := dec.Decode(&actual); err != nil {
		return false
	}
	for key, want := range wanted {
		got, ok := actual[key]
		if !ok {
			return false
		}
		if normalizeJSONValue(got) != normalizeJSONValue(want) {
			return false
		}
	}
	return true
}

func normalizeJSONValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	default:
		return marshalValue(x)
	}
}

func marshalValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func normalizeArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return "{}"
	}
	return args
}

func formatToolCalls(calls []ToolCallRecord) string {
	if len(calls) == 0 {
		return "未调用任何工具"
	}
	parts := make([]string, 0, len(calls))
	for _, call := range calls {
		parts = append(parts, call.Name+normalizeArgs(call.Args))
	}
	return "已调用: " + strings.Join(parts, ", ")
}

func formatList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	return "[" + strings.Join(items, ", ") + "]"
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func displayTarget(value string) string {
	if value == "" {
		return "（空）"
	}
	return value
}
