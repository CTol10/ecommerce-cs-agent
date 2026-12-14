package agent

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"path/filepath"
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

// LoadConfig 从环境变量读取配置；并向上查找加载 .env，
// 兼容从仓库根或 backend/ 启动，也覆盖 go test 的工作目录。
func LoadConfig() Config {
	loadDotEnvFiles()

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

// loadDotEnvFiles 从当前目录向上查找 .env 并加载；不覆盖已存在的进程环境变量。
// 查找到仓库根（.git 所在目录）即停止，避免误读无关父目录的 .env。
func loadDotEnvFiles() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for depth := 0; depth < 5; depth++ {
		if f, err := os.Open(filepath.Join(dir, ".env")); err == nil {
			parseDotEnv(f)
			_ = f.Close()
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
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
		value = parseDotEnvValue(value)
		if key == "" || value == "" {
			continue
		}
		// 显式设置为空的环境变量也算“已存在”，例如 DEEPSEEK_API_KEY= 用于强制 Mock。
		if _, set := os.LookupEnv(key); set {
			continue
		}
		_ = os.Setenv(key, value)
	}
}

// parseDotEnvValue 去除引号与行内注释；裸 # 开头的值视为空。
func parseDotEnvValue(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw[0] == '"' || raw[0] == '\'' {
		quote := raw[0]
		if end := strings.IndexByte(raw[1:], quote); end >= 0 {
			return raw[1 : 1+end]
		}
		return strings.Trim(raw, string(quote))
	}
	for _, marker := range []string{" #", "\t#"} {
		if idx := strings.Index(raw, marker); idx >= 0 {
			raw = strings.TrimSpace(raw[:idx])
		}
	}
	if strings.HasPrefix(raw, "#") {
		return ""
	}
	return raw
}
