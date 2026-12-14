package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// DeepSeekClient 通过 OpenAI 兼容接口调用 DeepSeek，支持 function calling 与流式输出。
type DeepSeekClient struct {
	apiKey  string
	baseURL string
	model   string
	http    *http.Client
}

// NewDeepSeekClient 创建 DeepSeek 客户端。
func NewDeepSeekClient(cfg Config, httpClient *http.Client) *DeepSeekClient {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 120 * time.Second}
	}
	return &DeepSeekClient{
		apiKey:  cfg.APIKey,
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		model:   cfg.Model,
		http:    httpClient,
	}
}

type apiFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type apiToolCall struct {
	ID       string      `json:"id"`
	Type     string      `json:"type"`
	Function apiFunction `json:"function"`
}

type apiMessage struct {
	Role       string        `json:"role"`
	Content    string        `json:"content,omitempty"`
	ToolCalls  []apiToolCall `json:"tool_calls,omitempty"`
	ToolCallID string        `json:"tool_call_id,omitempty"`
	Name       string        `json:"name,omitempty"`
}

type apiToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type chatRequest struct {
	Model    string       `json:"model"`
	Messages []apiMessage `json:"messages"`
	Tools    []apiToolDef `json:"tools,omitempty"`
	Stream   bool         `json:"stream"`
}

type chatChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int         `json:"index"`
				ID       string      `json:"id"`
				Type     string      `json:"type"`
				Function apiFunction `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// Chat 发起一次流式补全请求。
func (c *DeepSeekClient) Chat(ctx context.Context, messages []Message, tools []Tool) (Stream, error) {
	reqBody := chatRequest{
		Model:    c.model,
		Messages: toAPIMessages(messages),
		Tools:    toAPITools(tools),
		Stream:   true,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("deepseek encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("deepseek request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("deepseek request: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer func() { _ = resp.Body.Close() }()
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("deepseek: status %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return &sseStream{
		body:     resp.Body,
		scanner:  bufio.NewScanner(resp.Body),
		builders: map[int]*toolCallBuilder{},
	}, nil
}

func toAPIMessages(messages []Message) []apiMessage {
	out := make([]apiMessage, 0, len(messages))
	for _, m := range messages {
		msg := apiMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			Name:       m.Name,
		}
		for _, call := range m.ToolCalls {
			msg.ToolCalls = append(msg.ToolCalls, apiToolCall{
				ID:       call.ID,
				Type:     "function",
				Function: apiFunction{Name: call.Name, Arguments: call.Arguments},
			})
		}
		out = append(out, msg)
	}
	return out
}

func toAPITools(tools []Tool) []apiToolDef {
	out := make([]apiToolDef, 0, len(tools))
	for _, t := range tools {
		def := apiToolDef{Type: "function"}
		def.Function.Name = t.Name
		def.Function.Description = t.Description
		def.Function.Parameters = t.Parameters
		if len(def.Function.Parameters) == 0 {
			def.Function.Parameters = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, def)
	}
	return out
}

type toolCallBuilder struct {
	id   string
	name string
	args strings.Builder
}

type sseStream struct {
	body     io.ReadCloser
	scanner  *bufio.Scanner
	builders map[int]*toolCallBuilder
	sawData  bool
	done     bool
}

// Recv 解析 SSE：文本增量即时返回，工具调用碎片累积到流结束后一次性返回。
func (s *sseStream) Recv() (Chunk, error) {
	for !s.done && s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return s.finish()
		}
		var ev chatChunk
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return Chunk{}, fmt.Errorf("deepseek: malformed stream event: %w", err)
		}
		s.sawData = true
		if len(ev.Choices) == 0 {
			continue
		}
		delta := ev.Choices[0].Delta
		for _, tc := range delta.ToolCalls {
			b := s.builders[tc.Index]
			if b == nil {
				b = &toolCallBuilder{}
				s.builders[tc.Index] = b
			}
			if tc.ID != "" {
				b.id = tc.ID
			}
			if tc.Function.Name != "" {
				b.name = tc.Function.Name
			}
			b.args.WriteString(tc.Function.Arguments)
		}
		if delta.Content != "" {
			return Chunk{Content: delta.Content}, nil
		}
	}
	if err := s.scanner.Err(); err != nil {
		return Chunk{}, fmt.Errorf("deepseek stream: %w", err)
	}
	return s.finish()
}

func (s *sseStream) finish() (Chunk, error) {
	s.done = true
	if len(s.builders) == 0 {
		if !s.sawData {
			return Chunk{}, fmt.Errorf("deepseek: empty or non-SSE response")
		}
		return Chunk{}, io.EOF
	}
	indexes := make([]int, 0, len(s.builders))
	for idx := range s.builders {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)

	calls := make([]ToolCall, 0, len(indexes))
	for _, idx := range indexes {
		b := s.builders[idx]
		id := b.id
		if id == "" {
			id = fmt.Sprintf("call_%d", idx)
		}
		calls = append(calls, ToolCall{ID: id, Name: b.name, Arguments: b.args.String()})
	}
	s.builders = map[int]*toolCallBuilder{}
	return Chunk{ToolCalls: calls}, nil
}

func (s *sseStream) Close() error {
	if s.body == nil {
		return nil
	}
	return s.body.Close()
}
