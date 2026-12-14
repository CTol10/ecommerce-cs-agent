// Package agent 实现客服智能层：意图识别、LLM 客户端、工具调用与流式回复。
package agent

import (
	"context"
	"encoding/json"
	"io"
)

// 消息角色（OpenAI 兼容命名）。
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Intent 是客服意图分类。
type Intent string

const (
	IntentQueryOrder   Intent = "query_order"
	IntentQueryProduct Intent = "query_product"
	IntentRefundPolicy Intent = "refund_policy"
	IntentRefund       Intent = "refund"
	IntentChat         Intent = "chat"
)

// Message 是发送给 LLM 的一条消息。
type Message struct {
	Role       string
	Content    string
	ToolCalls  []ToolCall // assistant 请求的工具调用
	ToolCallID string     // tool 消息对应的调用 ID
	Name       string     // tool 消息对应的工具名
}

// ToolCall 是模型发起的一次工具调用。
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Tool 是暴露给模型的工具定义。
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// Chunk 是流式输出的一个分片：文本增量或一批完整的工具调用。
type Chunk struct {
	Content   string
	ToolCalls []ToolCall
}

// Stream 是流式回复。Recv 在结束时返回 io.EOF。
type Stream interface {
	Recv() (Chunk, error)
	Close() error
}

// LLMClient 是 LLM 客户端抽象，DeepSeekClient 与 MockClient 均实现该接口。
type LLMClient interface {
	Chat(ctx context.Context, messages []Message, tools []Tool) (Stream, error)
}

// sliceStream 把预置分片包装成 Stream。
type sliceStream struct {
	chunks []Chunk
	next   int
	closed bool
}

func newSliceStream(chunks []Chunk) *sliceStream {
	return &sliceStream{chunks: chunks}
}

func (s *sliceStream) Recv() (Chunk, error) {
	if s.closed || s.next >= len(s.chunks) {
		return Chunk{}, io.EOF
	}
	c := s.chunks[s.next]
	s.next++
	return c, nil
}

func (s *sliceStream) Close() error {
	s.closed = true
	return nil
}

// splitText 把文本按 rune 切成流式分片，模拟逐字输出。
func splitText(text string, size int) []Chunk {
	if text == "" {
		return nil
	}
	if size < 1 {
		size = 1
	}
	runes := []rune(text)
	chunks := make([]Chunk, 0, (len(runes)+size-1)/size)
	for start := 0; start < len(runes); start += size {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, Chunk{Content: string(runes[start:end])})
	}
	return chunks
}
