package eval

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ecommerce-cs-agent/backend/internal/agent"
	"ecommerce-cs-agent/backend/internal/store"
)

// Options 是一次评估运行的参数。
type Options struct {
	// Mode 是运行模式（mock / live）。
	Mode Mode
	// Client 是 live 模式使用的 LLM 客户端；mock 模式忽略该字段，使用 MockClient。
	Client agent.LLMClient
	// Scenarios 是待执行的场景列表（通常来自 LoadScenarios）。
	Scenarios []Scenario
	// Now 返回报告时间；为 nil 时使用 time.Now。
	Now func() time.Time
}

type traceMeta struct {
	model       string
	fingerprint string
}

// Run 串行执行场景集并返回评估报告。每个场景使用独立临时 SQLite，结束后清理，
// 绝不触碰仓库内的 data.db。
func Run(ctx context.Context, opts Options) (Report, error) {
	if opts.Mode != ModeMock && opts.Mode != ModeLive {
		return Report{}, fmt.Errorf("eval: invalid mode %q", opts.Mode)
	}
	if opts.Mode == ModeLive && opts.Client == nil {
		return Report{}, errors.New("eval: live mode requires an LLM client")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	startedAt := time.Now()
	report := Report{
		SchemaVersion: SchemaVersion,
		RunAt:         now().UTC().Format(time.RFC3339),
		Mode:          opts.Mode,
		Scenarios:     make([]ScenarioResult, 0, len(opts.Scenarios)),
	}

	for _, sc := range opts.Scenarios {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		result, meta := runScenario(ctx, sc, opts.Mode, opts.Client)
		if report.Model == "" && meta.model != "" {
			report.Model = meta.model
		}
		if report.PromptFingerprint == "" && meta.fingerprint != "" {
			report.PromptFingerprint = meta.fingerprint
		}
		report.Scenarios = append(report.Scenarios, result)
	}

	summary := Summary{Total: len(report.Scenarios)}
	for _, sc := range report.Scenarios {
		switch sc.Status {
		case StatusPassed:
			summary.Passed++
		case StatusFailed:
			summary.Failed++
		case StatusSkipped:
			summary.Skipped++
		}
	}
	summary.DurationMS = time.Since(startedAt).Milliseconds()
	report.Summary = summary
	return report, nil
}

func runScenario(ctx context.Context, sc Scenario, mode Mode, liveClient agent.LLMClient) (ScenarioResult, traceMeta) {
	started := time.Now()
	res := ScenarioResult{
		ID:       sc.ID,
		Title:    sc.Title,
		Category: sc.Category,
		Turns:    make([]TurnResult, 0),
	}
	finish := func(meta traceMeta) (ScenarioResult, traceMeta) {
		res.DurationMS = time.Since(started).Milliseconds()
		return res, meta
	}

	if !sc.SupportsMode(mode) {
		res.Status = StatusSkipped
		res.SkipReason = skipReason(sc, mode)
		return finish(traceMeta{})
	}

	client, err := buildScenarioClient(mode, liveClient, sc.Inject)
	if err != nil {
		res.Status = StatusFailed
		res.Error = err.Error()
		return finish(traceMeta{})
	}

	tmpDir, err := os.MkdirTemp("", "cs-eval-*")
	if err != nil {
		res.Status = StatusFailed
		res.Error = "创建临时目录失败: " + err.Error()
		return finish(traceMeta{})
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	st, err := store.Open(filepath.Join(tmpDir, "eval.db"))
	if err != nil {
		res.Status = StatusFailed
		res.Error = "打开临时评估数据库失败: " + err.Error()
		return finish(traceMeta{})
	}
	defer func() { _ = st.Close() }()

	conv, err := st.CreateConversation(ctx, sc.CustomerID)
	if err != nil {
		res.Status = StatusFailed
		res.Error = fmt.Sprintf("创建评估会话失败（customer_id=%d）: %v", sc.CustomerID, err)
		return finish(traceMeta{})
	}

	svc := agent.NewService(st, client)
	var meta traceMeta
	aborted := false
	prevTraces := 0

	for _, turn := range sc.Turns {
		reply, handleErr := svc.Handle(ctx, conv.ID, turn.User, nil)
		turnRes := TurnResult{
			User:      turn.User,
			Reply:     reply,
			ToolCalls: make([]ToolCallRecord, 0),
		}
		if handleErr != nil {
			turnRes.HandleError = handleErr.Error()
		}

		traces, listErr := st.ListTracesByConversation(ctx, conv.ID)
		if listErr != nil {
			res.Error = "读取留痕失败: " + listErr.Error()
			aborted = true
		} else {
			if len(traces) > prevTraces {
				newTraces := traces[prevTraces:]
				prevTraces = len(traces)
				tr := newTraces[len(newTraces)-1]
				turnRes.HasTrace = true
				turnRes.TraceError = tr.Error
				if meta.model == "" {
					meta.model = tr.Model
				}
				if meta.fingerprint == "" {
					meta.fingerprint = tr.PromptFingerprint
				}
				steps, stepsErr := st.ListTraceSteps(ctx, tr.ID)
				if stepsErr != nil {
					res.Error = "读取工具步骤失败: " + stepsErr.Error()
					aborted = true
				} else {
					for _, step := range steps {
						turnRes.ToolCalls = append(turnRes.ToolCalls, ToolCallRecord{
							Name: step.ToolName,
							Args: step.ToolArgs,
						})
					}
				}
			} else {
				prevTraces = len(traces)
			}
		}

		snap := TurnSnapshot{
			Reply:       reply,
			HandleError: turnRes.HandleError,
			HasTrace:    turnRes.HasTrace,
			TraceError:  turnRes.TraceError,
			ToolCalls:   turnRes.ToolCalls,
		}
		turnRes.Assertions = EvaluateTurnAssertions(turn.Expect, snap)

		if handleErr != nil && !turn.TolerateError {
			turnRes.Assertions = append(turnRes.Assertions, AssertionResult{
				Kind:     AssertHandleError,
				Target:   "handle",
				Expected: "无处理错误",
				Actual:   handleErr.Error(),
				Passed:   false,
			})
			res.Turns = append(res.Turns, turnRes)
			aborted = true
			break
		}
		res.Turns = append(res.Turns, turnRes)
		if aborted {
			break
		}
	}

	if !aborted && sc.ExpectState != nil {
		res.Assertions = EvaluateStateAssertions(ctx, st, conv.ID, sc.ExpectState)
	}

	if scenarioFailed(res) {
		res.Status = StatusFailed
	} else {
		res.Status = StatusPassed
	}
	return finish(meta)
}

func scenarioFailed(res ScenarioResult) bool {
	if res.Error != "" {
		return true
	}
	for _, turn := range res.Turns {
		for _, a := range turn.Assertions {
			if !a.Passed {
				return true
			}
		}
	}
	for _, a := range res.Assertions {
		if !a.Passed {
			return true
		}
	}
	return false
}

func buildScenarioClient(mode Mode, liveClient agent.LLMClient, inject InjectKind) (agent.LLMClient, error) {
	base := liveClient
	if mode == ModeMock {
		base = agent.NewMockClient()
	}
	switch inject {
	case InjectNone:
		if base == nil {
			return nil, errors.New("eval: missing LLM client")
		}
		return base, nil
	case InjectLLMError, InjectStreamError:
		return &injectClient{kind: inject}, nil
	default:
		return nil, fmt.Errorf("eval: unknown inject %q", inject)
	}
}

func skipReason(sc Scenario, mode Mode) string {
	modes := make([]string, 0, len(sc.Modes))
	for _, m := range sc.Modes {
		modes = append(modes, string(m))
	}
	if len(modes) == 0 {
		modes = []string{string(ModeMock), string(ModeLive)}
	}
	return fmt.Sprintf("当前模式 %s 不在场景模式 [%s] 中", mode, strings.Join(modes, ", "))
}

// injectClient 是实现 LLMClient 的错误注入客户端：
// llm_error 使 Chat 返回错误；stream_error 使流首次 Recv 返回非 EOF 错误。
type injectClient struct {
	kind InjectKind
}

func (c *injectClient) Chat(context.Context, []agent.Message, []agent.Tool) (agent.Stream, error) {
	switch c.kind {
	case InjectLLMError:
		return nil, errors.New("eval inject: llm_error")
	case InjectStreamError:
		return &injectErrStream{err: errors.New("eval inject: stream_error")}, nil
	default:
		return nil, fmt.Errorf("eval inject: unknown kind %q", c.kind)
	}
}

type injectErrStream struct {
	err error
}

func (s *injectErrStream) Recv() (agent.Chunk, error) {
	return agent.Chunk{}, s.err
}

func (s *injectErrStream) Close() error { return nil }
