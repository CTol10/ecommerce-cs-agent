package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepSeekStreamsContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("unexpected auth header: %q", got)
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if req.Model != "test-model" {
			t.Errorf("unexpected model: %q", req.Model)
		}
		if len(req.Tools) != 5 {
			t.Errorf("expected 5 tool definitions, got %d", len(req.Tools))
		}
		if !req.Stream {
			t.Error("expected stream=true")
		}

		w.Header().Set("Content-Type", "text/event-stream")
		for _, content := range []string{"你好", "，世界"} {
			writeSSE(t, w, map[string]any{
				"choices": []any{map[string]any{"delta": map[string]any{"content": content}}},
			})
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	client := NewDeepSeekClient(Config{APIKey: "test-key", BaseURL: srv.URL, Model: "test-model"}, srv.Client())
	stream, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "hi"}}, toolDefinitions())
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	text, calls := drain(t, stream)
	if text != "你好，世界" || len(calls) != 0 {
		t.Fatalf("unexpected stream: text=%q calls=%+v", text, calls)
	}
}

func TestDeepSeekAssemblesToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(t, w, map[string]any{"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{map[string]any{
				"index": 0, "id": "call_abc", "type": "function",
				"function": map[string]any{"name": "query_order", "arguments": ""},
			}},
		}}}})
		writeSSE(t, w, map[string]any{"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{map[string]any{
				"index":    0,
				"function": map[string]any{"arguments": `{"order_no":`},
			}},
		}}}})
		writeSSE(t, w, map[string]any{"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{map[string]any{
				"index":    0,
				"function": map[string]any{"arguments": `"ORD-1001"}`},
			}},
		}}}})
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	client := NewDeepSeekClient(Config{APIKey: "test-key", BaseURL: srv.URL}, srv.Client())
	stream, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "查订单"}}, nil)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	_, calls := drain(t, stream)
	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %+v", calls)
	}
	if calls[0].ID != "call_abc" || calls[0].Name != "query_order" || calls[0].Arguments != `{"order_no":"ORD-1001"}` {
		t.Fatalf("unexpected tool call: %+v", calls[0])
	}
}

func TestDeepSeekNonSSESuccessIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"error":{"message":"rate limit"}}`)
	}))
	defer srv.Close()

	client := NewDeepSeekClient(Config{APIKey: "test-key", BaseURL: srv.URL}, srv.Client())
	stream, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "hi"}}, nil)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if _, recvErr := stream.Recv(); recvErr == nil {
		t.Fatal("expected an error for a 200 non-SSE response")
	}
}

func TestSliceStreamCloseHonored(t *testing.T) {
	stream := newSliceStream(splitText("你好世界", 1))
	if err := stream.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("expected EOF after close, got %v", err)
	}
}

func TestDeepSeekHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewDeepSeekClient(Config{APIKey: "bad", BaseURL: srv.URL}, srv.Client())
	if _, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "hi"}}, nil); err == nil {
		t.Fatal("expected an error for non-2xx response")
	} else if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected status in error, got %v", err)
	}
}

// TestDeepSeekClientLive 仅在配置了真实 Key 时执行，避免零成本环境下访问网络。
func TestDeepSeekClientLive(t *testing.T) {
	cfg := LoadConfig()
	if cfg.APIKey == "" {
		t.Skip("DEEPSEEK_API_KEY not set, skipping live DeepSeek test")
	}
	client := NewClient(cfg, nil)
	stream, err := client.Chat(context.Background(), []Message{
		{Role: RoleUser, Content: "只回复两个字：你好"},
	}, nil)
	if err != nil {
		t.Fatalf("live chat: %v", err)
	}
	text, _ := drain(t, stream)
	if strings.TrimSpace(text) == "" {
		t.Fatal("expected non-empty live reply")
	}
}

func writeSSE(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal sse: %v", err)
	}
	fmt.Fprintf(w, "data: %s\n\n", b)
}
