package agent

import (
	"os"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	unsetEnv(t, "AGENT_DOTENV_NEW")
	t.Setenv("AGENT_DOTENV_EXISTING", "keep")
	unsetEnv(t, "AGENT_DOTENV_INLINE")
	unsetEnv(t, "AGENT_DOTENV_COMMENT_ONLY")
	unsetEnv(t, "AGENT_DOTENV_QUOTED_HASH")
	// 显式设为空串的环境变量不能被 .env 覆盖（用于强制 Mock）。
	t.Setenv("AGENT_DOTENV_FORCED_EMPTY", "")

	parseDotEnv(strings.NewReader(`
# comment
export AGENT_DOTENV_NEW=secret
AGENT_DOTENV_EXISTING=other
AGENT_DOTENV_INLINE=value # 行内注释
AGENT_DOTENV_COMMENT_ONLY=            # 为空时使用 Mock
AGENT_DOTENV_QUOTED="a # b"
AGENT_DOTENV_QUOTED_HASH="with space"
AGENT_DOTENV_FORCED_EMPTY=from-file
EMPTY=
`))

	if got := os.Getenv("AGENT_DOTENV_NEW"); got != "secret" {
		t.Fatalf("expected dotenv value, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_EXISTING"); got != "keep" {
		t.Fatalf("dotenv must not override existing env, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_INLINE"); got != "value" {
		t.Fatalf("expected inline comment stripped, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_COMMENT_ONLY"); got != "" {
		t.Fatalf("expected comment-only value to be empty, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_FORCED_EMPTY"); got != "" {
		t.Fatalf("explicitly empty env must not be overridden by .env, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_QUOTED_HASH"); got != "with space" {
		t.Fatalf("expected quotes stripped, got %q", got)
	}
	if got := parseDotEnvValue(`"a # b"`); got != "a # b" {
		t.Fatalf("quoted hash must be preserved, got %q", got)
	}
}

func TestNewClientFallsBackToMock(t *testing.T) {
	if _, ok := NewClient(Config{}, nil).(*MockClient); !ok {
		t.Fatal("expected MockClient when API key is empty")
	}
	if _, ok := NewClient(Config{APIKey: "key"}, nil).(*DeepSeekClient); !ok {
		t.Fatal("expected DeepSeekClient when API key is set")
	}
}

// unsetEnv 在测试期间取消设置环境变量，并在结束后恢复。
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	old, ok := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if ok {
			_ = os.Setenv(key, old)
			return
		}
		_ = os.Unsetenv(key)
	})
}

func TestWithDefaults(t *testing.T) {
	cfg := withDefaults(Config{APIKey: "key"})
	if cfg.BaseURL != defaultBaseURL || cfg.Model != defaultModel {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	custom := withDefaults(Config{BaseURL: "http://x", Model: "m"})
	if custom.BaseURL != "http://x" || custom.Model != "m" {
		t.Fatalf("defaults must not override explicit values: %+v", custom)
	}
}
