package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// handleSendMessage 接收顾客消息并以 SSE 流式返回 Agent 回复。
func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "无效的会话 ID")
		return
	}
	if _, err := s.store.GetConversation(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}

	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体不合法")
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "content 不能为空")
		return
	}

	rc := http.NewResponseController(w)
	// SSE 是长连接，关闭整请求的写超时；写入失败由 emit 返回错误并结束。
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if err := rc.Flush(); err != nil {
		return
	}

	emit := func(delta string) error {
		if err := writeSSEEvent(w, map[string]string{"type": "delta", "content": delta}); err != nil {
			return err
		}
		return rc.Flush()
	}

	reply, err := s.agent.Handle(r.Context(), id, content, emit)
	if err != nil {
		log.Printf("api: handle message: %v", err)
		_ = writeSSEEvent(w, map[string]string{"type": "error", "message": "消息处理失败，请稍后重试"})
		_ = rc.Flush()
		return
	}
	_ = writeSSEEvent(w, map[string]string{"type": "done", "content": reply})
	_ = rc.Flush()
}

func writeSSEEvent(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", b)
	return err
}
