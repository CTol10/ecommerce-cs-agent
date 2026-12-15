// Package api 暴露 REST + SSE 接口，契约见 docs/api.md。
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"ecommerce-cs-agent/backend/internal/agent"
	"ecommerce-cs-agent/backend/internal/domain"
	"ecommerce-cs-agent/backend/internal/store"
)

// Server 聚合 HTTP 依赖。
type Server struct {
	store *store.Store
	agent *agent.Service
}

// New 创建 API Server。
func New(st *store.Store, svc *agent.Service) *Server {
	return &Server{store: st, agent: svc}
}

// Router 返回带路由与中间件的 http.Handler。
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(corsMiddleware)

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	})

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Route("/api", func(r chi.Router) {
		r.Get("/customers", s.handleCustomers)

		r.Post("/conversations", s.handleCreateConversation)
		r.Get("/conversations", s.handleListConversations)
		r.Get("/conversations/latest", s.handleLatestConversation)
		r.Get("/conversations/{id}", s.handleGetConversation)
		r.Post("/conversations/{id}/messages", s.handleSendMessage)

		r.Get("/orders", s.handleOrders)
		r.Get("/products", s.handleProducts)

		r.Get("/refunds", s.handleListRefunds)
		r.Post("/refunds/{id}/approve", s.handleApproveRefund)
		r.Post("/refunds/{id}/reject", s.handleRejectRefund)
	})
	return r
}

var allowedOrigins = map[string]bool{
	"http://localhost:5173": true,
	"http://127.0.0.1:5173": true,
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 响应随 Origin 变化，必须无条件声明，供共享缓存正确分桶。
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorPayload{Code: code, Message: message}})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(dst)
}

// writeServiceError 把 store/domain 错误映射成 HTTP 状态码。
func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, domain.ErrRefundNotPending),
		errors.Is(err, domain.ErrOrderNotRefundable),
		errors.Is(err, domain.ErrRefundOrderMismatch):
		writeError(w, http.StatusConflict, "conflict", "当前状态不允许该操作")
	case errors.Is(err, domain.ErrDecidedByRequired),
		errors.Is(err, domain.ErrRejectReasonRequired),
		errors.Is(err, domain.ErrReasonRequired),
		errors.Is(err, store.ErrInvalidMessage):
		writeError(w, http.StatusBadRequest, "bad_request", "请求参数不合法")
	default:
		log.Printf("api: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
	}
}
