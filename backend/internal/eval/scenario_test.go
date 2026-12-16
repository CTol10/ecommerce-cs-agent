package eval

import (
	"strings"
	"testing"
	"testing/fstest"
)

const validScenarioJSON = `{
  "id": "order-status",
  "title": "查询本人订单状态",
  "category": "inquiry",
  "customer_id": 1,
  "turns": [
    {
      "user": "我的 ORD-1001 到哪了",
      "expect": {
        "tools_must_call": [
          {"name": "query_order", "args_contains": {"order_no": "ORD-1001"}}
        ],
        "tools_must_not_call": ["create_refund"],
        "reply_contains": ["ORD-1001"],
        "reply_not_contains": ["无法查询"],
        "trace_error_nonempty": false
      }
    }
  ],
  "expect_state": {
    "orders": {"ORD-1001": "paid"},
    "refunds": [],
    "target": {"target_order_no": "ORD-1001", "pending_order_no": ""}
  }
}`

func TestLoadScenariosDefaultsOrderAndParsing(t *testing.T) {
	fsys := fstest.MapFS{
		"scenarios/b-mock-only.json": &fstest.MapFile{Data: []byte(`{
			"id": "b-mock-only",
			"title": "仅 mock 场景",
			"category": "error-path",
			"modes": ["mock"],
			"inject": "llm_error",
			"customer_id": 2,
			"turns": [{"user": "你好", "tolerate_error": true}]
		}`)},
		"scenarios/a-default.json": &fstest.MapFile{Data: []byte(validScenarioJSON)},
	}

	scenarios, err := LoadScenarios(fsys, "scenarios/*.json")
	if err != nil {
		t.Fatalf("LoadScenarios: %v", err)
	}
	if len(scenarios) != 2 {
		t.Fatalf("expected 2 scenarios, got %d", len(scenarios))
	}
	if scenarios[0].ID != "a-default" && scenarios[0].ID != "order-status" {
		// 文件名与 id 不必相同；顺序仅由文件路径决定。
	}
	if scenarios[0].ID != "order-status" || scenarios[1].ID != "b-mock-only" {
		t.Fatalf("expected file-path order [order-status, b-mock-only], got [%s, %s]",
			scenarios[0].ID, scenarios[1].ID)
	}

	a := scenarios[0]
	if len(a.Modes) != 2 || a.Modes[0] != ModeMock || a.Modes[1] != ModeLive {
		t.Fatalf("expected default modes [mock live], got %v", a.Modes)
	}
	if a.Category != CategoryInquiry || a.CustomerID != 1 {
		t.Fatalf("unexpected category/customer: %+v", a)
	}
	if len(a.Turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(a.Turns))
	}
	exp := a.Turns[0].Expect
	if exp == nil {
		t.Fatal("expected turn expect parsed")
	}
	if len(exp.ToolsMustCall) != 1 || exp.ToolsMustCall[0].Name != "query_order" {
		t.Fatalf("unexpected tools_must_call: %+v", exp.ToolsMustCall)
	}
	if got := exp.ToolsMustCall[0].ArgsContains["order_no"]; got != "ORD-1001" {
		t.Fatalf("expected args_contains order_no=ORD-1001, got %#v", got)
	}
	if len(exp.ToolsMustNotCall) != 1 || exp.ToolsMustNotCall[0] != "create_refund" {
		t.Fatalf("unexpected tools_must_not_call: %+v", exp.ToolsMustNotCall)
	}
	if exp.TraceErrorNonempty == nil || *exp.TraceErrorNonempty {
		t.Fatalf("expected trace_error_nonempty=false pointer, got %v", exp.TraceErrorNonempty)
	}
	if a.ExpectState == nil || a.ExpectState.Orders["ORD-1001"] != "paid" {
		t.Fatalf("unexpected expect_state: %+v", a.ExpectState)
	}
	if a.ExpectState.Refunds == nil || len(*a.ExpectState.Refunds) != 0 {
		t.Fatalf("expected explicit empty refunds list, got %v", a.ExpectState.Refunds)
	}
	if a.ExpectState.Target == nil || a.ExpectState.Target.TargetOrderNo == nil ||
		*a.ExpectState.Target.TargetOrderNo != "ORD-1001" {
		t.Fatalf("unexpected target expectation: %+v", a.ExpectState.Target)
	}
	if a.ExpectState.Target.PendingOrderNo == nil || *a.ExpectState.Target.PendingOrderNo != "" {
		t.Fatalf("expected explicit empty pending_order_no, got %v", a.ExpectState.Target.PendingOrderNo)
	}

	b := scenarios[1]
	if len(b.Modes) != 1 || b.Modes[0] != ModeMock {
		t.Fatalf("expected explicit modes [mock] preserved, got %v", b.Modes)
	}
	if b.Inject != InjectLLMError {
		t.Fatalf("expected inject llm_error, got %q", b.Inject)
	}
	if !b.Turns[0].TolerateError {
		t.Fatal("expected tolerate_error parsed as true")
	}
}

func TestLoadScenariosOmittedStateFieldsStayUngated(t *testing.T) {
	fsys := fstest.MapFS{
		"scenarios/s.json": &fstest.MapFile{Data: []byte(`{
			"id": "minimal",
			"title": "最小场景",
			"category": "refund",
			"customer_id": 1,
			"turns": [{"user": "你好"}],
			"expect_state": {"orders": {"ORD-1001": "paid"}}
		}`)},
	}
	scenarios, err := LoadScenarios(fsys, "scenarios/*.json")
	if err != nil {
		t.Fatalf("LoadScenarios: %v", err)
	}
	state := scenarios[0].ExpectState
	if state == nil || state.Orders["ORD-1001"] != "paid" {
		t.Fatalf("unexpected expect_state: %+v", state)
	}
	if state.Refunds != nil {
		t.Fatalf("omitted refunds should be nil (not asserted), got %v", state.Refunds)
	}
	if state.Target != nil {
		t.Fatalf("omitted target should be nil (not asserted), got %+v", state.Target)
	}
}

func TestLoadScenariosRejectsInvalidData(t *testing.T) {
	const head = `"title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi"}]`
	cases := []struct {
		name    string
		files   map[string]string
		pattern string
		want    string
	}{
		{
			name:    "malformed json",
			files:   map[string]string{"scenarios/bad.json": `{"id":}`},
			pattern: "scenarios/*.json",
			want:    "invalid character",
		},
		{
			name:    "unknown field",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn",` + head + `,"bogus":1}`},
			pattern: "scenarios/*.json",
			want:    "bogus",
		},
		{
			name:    "missing id",
			files:   map[string]string{"scenarios/bad.json": `{` + head + `}`},
			pattern: "scenarios/*.json",
			want:    "id",
		},
		{
			name:    "non kebab-case id",
			files:   map[string]string{"scenarios/bad.json": `{"id":"Bad_ID",` + head + `}`},
			pattern: "scenarios/*.json",
			want:    "kebab-case",
		},
		{
			name: "duplicate id across files",
			files: map[string]string{
				"scenarios/a.json": `{"id":"dup-id",` + head + `}`,
				"scenarios/b.json": `{"id":"dup-id",` + head + `}`,
			},
			pattern: "scenarios/*.json",
			want:    "duplicate",
		},
		{
			name:    "empty title",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"  ","category":"inquiry","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "title",
		},
		{
			name:    "invalid category",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"unknown","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "category",
		},
		{
			name:    "invalid mode",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","modes":["staging"],"customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "mode",
		},
		{
			name:    "explicit empty modes",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","modes":[],"customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "modes",
		},
		{
			name:    "non-positive customer_id",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":0,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "customer_id",
		},
		{
			name:    "empty turns",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[]}`},
			pattern: "scenarios/*.json",
			want:    "turns",
		},
		{
			name:    "blank turn user",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"   "}]}`},
			pattern: "scenarios/*.json",
			want:    "user",
		},
		{
			name:    "invalid inject",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"error-path","modes":["mock"],"inject":"network_down","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "inject",
		},
		{
			name:    "inject scenario with default modes",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"error-path","inject":"llm_error","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "mock",
		},
		{
			name:    "inject scenario with live mode",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"error-path","modes":["mock","live"],"inject":"stream_error","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "mock",
		},
		{
			name:    "tools_must_call missing name",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi","expect":{"tools_must_call":[{"args_contains":{"order_no":"ORD-1001"}}]}}]}`},
			pattern: "scenarios/*.json",
			want:    "tools_must_call",
		},
		{
			name:    "tools_must_not_call blank name",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi","expect":{"tools_must_not_call":[" "]}}]}`},
			pattern: "scenarios/*.json",
			want:    "tools_must_not_call",
		},
		{
			name:    "reply_contains blank substring",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi","expect":{"reply_contains":[""]}}]}`},
			pattern: "scenarios/*.json",
			want:    "reply_contains",
		},
		{
			name:    "reply_not_contains blank substring",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi","expect":{"reply_not_contains":["  "]}}]}`},
			pattern: "scenarios/*.json",
			want:    "reply_not_contains",
		},
		{
			name:    "refund expect missing order_no",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"idempotency","customer_id":1,"turns":[{"user":"hi"}],"expect_state":{"refunds":[{"status":"pending_approval"}]}}`},
			pattern: "scenarios/*.json",
			want:    "order_no",
		},
		{
			name:    "order expect blank status",
			files:   map[string]string{"scenarios/bad.json": `{"id":"bad-scn","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi"}],"expect_state":{"orders":{"ORD-1001":""}}}`},
			pattern: "scenarios/*.json",
			want:    "status",
		},
		{
			name:    "no files matched",
			files:   map[string]string{"other/a.json": `{"id":"x"}`},
			pattern: "scenarios/*.json",
			want:    "no scenario files",
		},
		{
			name:    "empty scenario id still reports file",
			files:   map[string]string{"scenarios/bad.json": `{"id":"","title":"t","category":"inquiry","customer_id":1,"turns":[{"user":"hi"}]}`},
			pattern: "scenarios/*.json",
			want:    "scenarios/bad.json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for name, data := range tc.files {
				fsys[name] = &fstest.MapFile{Data: []byte(data)}
			}
			_, err := LoadScenarios(fsys, tc.pattern)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestLoadScenariosAggregatesErrorsWithIDAndFile(t *testing.T) {
	fsys := fstest.MapFS{
		"scenarios/broken.json": &fstest.MapFile{Data: []byte(`{
			"id":"broken-scenario",
			"title":"",
			"category":"nope",
			"customer_id":1,
			"turns":[]
		}`)},
	}
	_, err := LoadScenarios(fsys, "scenarios/*.json")
	if err == nil {
		t.Fatal("expected validation error")
	}
	msg := err.Error()
	for _, want := range []string{"broken-scenario", "scenarios/broken.json", "title", "category", "turns"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("expected aggregated error to mention %q, got %v", want, msg)
		}
	}
}
