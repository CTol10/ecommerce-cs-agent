package agent

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"strings"
)

const (
	defaultBaseURL = "https://api.deepseek.com"
	defaultModel   = "deepseek-flash"
)

// Config 是 LLM 连接配置。
type Config struct {
	APIKey  string
	BaseURL string
	Model   string
}

// LoadConfig 从环境变量读取配置；并尝试加载仓库根目录的 .env，
// 因为后端通常从 backend/ 启动（见 ticket 04 交接备注）。
func LoadConfig() Config {
	loadDotEnvFiles("../.env", ".env")

	return withDefaults(Config{
		APIKey:  strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		BaseURL: strings.TrimSpace(os.Getenv("DEEPSEEK_BASE_URL")),
		Model:   strings.TrimSpace(os.Getenv("DEEPSEEK_MODEL")),
	})
}

func withDefaults(cfg Config) Config {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	return cfg
}

// NewClient 按是否配置 API Key 选择 DeepSeek 客户端或 Mock 降级。
func NewClient(cfg Config, httpClient *http.Client) LLMClient {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return NewMockClient()
	}
	return NewDeepSeekClient(cfg, httpClient)
}

// loadDotEnvFiles 依次加载存在的 .env 文件；不覆盖已存在的进程环境变量。
func loadDotEnvFiles(paths ...string) {
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		parseDotEnv(f)
		_ = f.Close()
	}
}

// parseDotEnv 解析简单的 KEY=VALUE 格式，忽略注释与空行。
func parseDotEnv(r io.Reader) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if key == "" || value == "" || os.Getenv(key) != "" {
			continue
		}
		_ = os.Setenv(key, value)
	}
}
