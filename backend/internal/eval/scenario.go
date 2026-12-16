// Package eval 提供 Agent 的离线评估内核：评估场景模型与校验、隔离执行器、
// 确定性断言、报告读写与版本对比。
package eval

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

// Category 是评估场景的分类。
type Category string

const (
	CategoryInquiry          Category = "inquiry"
	CategoryRefund           Category = "refund"
	CategoryTarget           Category = "target"
	CategoryIdempotency      Category = "idempotency"
	CategoryLongConversation Category = "long-conversation"
	CategoryErrorPath        Category = "error-path"
)

// Mode 是评估运行模式。
type Mode string

const (
	ModeMock Mode = "mock"
	ModeLive Mode = "live"
)

// Valid 判断模式是否为受支持的评估模式。
func (m Mode) Valid() bool {
	return m == ModeMock || m == ModeLive
}

// InjectKind 是 LLM 客户端错误注入类型。
type InjectKind string

const (
	InjectNone        InjectKind = ""
	InjectLLMError    InjectKind = "llm_error"
	InjectStreamError InjectKind = "stream_error"
)

// Scenario 是一个固定的多轮评估场景。
type Scenario struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Category    Category     `json:"category"`
	Modes       []Mode       `json:"modes,omitempty"`
	CustomerID  int64        `json:"customer_id"`
	Inject      InjectKind   `json:"inject,omitempty"`
	Turns       []Turn       `json:"turns"`
	ExpectState *ExpectState `json:"expect_state,omitempty"`
}

// Turn 是场景中的一轮顾客输入与可选断言。
type Turn struct {
	User          string  `json:"user"`
	Expect        *Expect `json:"expect,omitempty"`
	TolerateError bool    `json:"tolerate_error,omitempty"`
}

// Expect 是一轮的确定性断言集合。
type Expect struct {
	ToolsMustCall      []ToolExpectation `json:"tools_must_call,omitempty"`
	ToolsMustNotCall   []string          `json:"tools_must_not_call,omitempty"`
	ReplyContains      []string          `json:"reply_contains,omitempty"`
	ReplyNotContains   []string          `json:"reply_not_contains,omitempty"`
	TraceErrorNonempty *bool             `json:"trace_error_nonempty,omitempty"`
}

// ToolExpectation 要求本轮必须调用某工具，并可对参数做子集匹配。
type ToolExpectation struct {
	Name         string         `json:"name"`
	ArgsContains map[string]any `json:"args_contains,omitempty"`
}

// ExpectState 是场景结束后的落库终态断言；省略字段不断言。
type ExpectState struct {
	Orders  map[string]string `json:"orders,omitempty"`
	Refunds *[]RefundExpect   `json:"refunds,omitempty"`
	Target  *TargetExpect     `json:"target,omitempty"`
}

// RefundExpect 期望存在的一张退款单。
type RefundExpect struct {
	OrderNo string `json:"order_no"`
	Status  string `json:"status"`
}

// TargetExpect 期望的会话聚焦订单状态；省略字段不断言。
type TargetExpect struct {
	TargetOrderNo  *string `json:"target_order_no,omitempty"`
	PendingOrderNo *string `json:"pending_order_no,omitempty"`
}

var scenarioIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// SupportsMode 判断场景是否支持给定模式；Modes 为空视为支持全部模式。
func (s Scenario) SupportsMode(mode Mode) bool {
	if len(s.Modes) == 0 {
		return mode.Valid()
	}
	for _, m := range s.Modes {
		if m == mode {
			return true
		}
	}
	return false
}

// LoadScenarios 按 pattern 匹配 fsys 中的场景 JSON 文件（一个文件一个场景），
// 按文件路径顺序返回；校验失败时返回带场景 id 与文件名的聚合错误。
func LoadScenarios(fsys fs.FS, pattern string) ([]Scenario, error) {
	if fsys == nil {
		return nil, errors.New("eval: nil scenario filesystem")
	}
	files, err := fs.Glob(fsys, pattern)
	if err != nil {
		return nil, fmt.Errorf("eval: match scenario files %q: %w", pattern, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("eval: no scenario files matched pattern %q", pattern)
	}

	scenarios := make([]Scenario, 0, len(files))
	seenIDs := make(map[string]string, len(files))
	var errs []string
	for _, file := range files {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: read failed: %v", file, err))
			continue
		}
		sc, err := decodeScenario(file, data)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		problems := normalizeAndValidateScenario(&sc, seenIDs, file)
		if len(problems) > 0 {
			label := file
			if sc.ID != "" {
				label = fmt.Sprintf("scenario %q (%s)", sc.ID, file)
			}
			for _, p := range problems {
				errs = append(errs, fmt.Sprintf("%s: %s", label, p))
			}
			continue
		}
		scenarios = append(scenarios, sc)
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("eval: invalid scenarios:\n- %s", strings.Join(errs, "\n- "))
	}
	return scenarios, nil
}

func decodeScenario(file string, data []byte) (Scenario, error) {
	var sc Scenario
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&sc); err != nil {
		return Scenario{}, fmt.Errorf("%s: %w", file, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		return Scenario{}, fmt.Errorf("%s: %w", file, err)
	}
	return sc, nil
}

func normalizeAndValidateScenario(sc *Scenario, seenIDs map[string]string, file string) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if sc.Modes == nil {
		sc.Modes = []Mode{ModeMock, ModeLive}
	} else if len(sc.Modes) == 0 {
		add("modes must not be empty")
	}

	switch {
	case sc.ID == "":
		add("id is required")
	case !scenarioIDPattern.MatchString(sc.ID):
		add("id %q must be kebab-case", sc.ID)
	default:
		if first, exists := seenIDs[sc.ID]; exists {
			add("duplicate id (first defined in %s)", first)
		} else {
			seenIDs[sc.ID] = file
		}
	}

	if strings.TrimSpace(sc.Title) == "" {
		add("title is required")
	}

	switch sc.Category {
	case CategoryInquiry, CategoryRefund, CategoryTarget, CategoryIdempotency,
		CategoryLongConversation, CategoryErrorPath:
	default:
		add("category %q is invalid", sc.Category)
	}

	modeSeen := make(map[Mode]bool, len(sc.Modes))
	modesValid := true
	for _, m := range sc.Modes {
		if !m.Valid() {
			add("mode %q is invalid", m)
			modesValid = false
			continue
		}
		if modeSeen[m] {
			add("mode %q is duplicated", m)
		}
		modeSeen[m] = true
	}

	if sc.CustomerID <= 0 {
		add("customer_id must be > 0")
	}

	injectValid := true
	switch sc.Inject {
	case InjectNone, InjectLLMError, InjectStreamError:
	default:
		add("inject %q is invalid", sc.Inject)
		injectValid = false
	}
	if injectValid && sc.Inject != InjectNone && modesValid {
		if len(sc.Modes) != 1 || sc.Modes[0] != ModeMock {
			add("inject scenario must be mock-only (modes: [\"mock\"])")
		}
	}

	if len(sc.Turns) == 0 {
		add("turns must not be empty")
	}
	for i, turn := range sc.Turns {
		if strings.TrimSpace(turn.User) == "" {
			add("turns[%d].user is required", i)
		}
		if turn.Expect == nil {
			continue
		}
		for j, tc := range turn.Expect.ToolsMustCall {
			if strings.TrimSpace(tc.Name) == "" {
				add("turns[%d].expect.tools_must_call[%d].name is required", i, j)
			}
		}
		for j, name := range turn.Expect.ToolsMustNotCall {
			if strings.TrimSpace(name) == "" {
				add("turns[%d].expect.tools_must_not_call[%d] name is required", i, j)
			}
		}
		for j, sub := range turn.Expect.ReplyContains {
			if strings.TrimSpace(sub) == "" {
				add("turns[%d].expect.reply_contains[%d] must not be blank", i, j)
			}
		}
		for j, sub := range turn.Expect.ReplyNotContains {
			if strings.TrimSpace(sub) == "" {
				add("turns[%d].expect.reply_not_contains[%d] must not be blank", i, j)
			}
		}
	}

	if state := sc.ExpectState; state != nil {
		for orderNo, status := range state.Orders {
			if strings.TrimSpace(orderNo) == "" {
				add("expect_state.orders has blank order_no")
			}
			if strings.TrimSpace(status) == "" {
				add("expect_state.orders[%q] status is required", orderNo)
			}
		}
		if state.Refunds != nil {
			for i, r := range *state.Refunds {
				if strings.TrimSpace(r.OrderNo) == "" {
					add("expect_state.refunds[%d].order_no is required", i)
				}
				if strings.TrimSpace(r.Status) == "" {
					add("expect_state.refunds[%d].status is required", i)
				}
			}
		}
	}

	return problems
}
