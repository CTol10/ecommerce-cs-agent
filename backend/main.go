package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"ecommerce-cs-agent/backend/internal/agent"
	"ecommerce-cs-agent/backend/internal/api"
	"ecommerce-cs-agent/backend/internal/store"
)

func main() {
	// 先加载 .env（向上查找），ADDR/DB_PATH/DEEPSEEK_* 都可写在 .env 中。
	cfg := agent.LoadConfig()

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data.db"
	}

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	client := agent.NewClient(cfg, nil)
	if cfg.APIKey == "" {
		log.Printf("LLM: mock mode (DEEPSEEK_API_KEY not set)")
	} else {
		log.Printf("LLM: deepseek mode (model %s)", cfg.Model)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.New(st, agent.NewService(st, client)).Router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      120 * time.Second, // SSE 流式回复可能持续较久
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("listening on %s (db %s)", addr, dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
