package agent

import (
	"os"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	t.Setenv("AGENT_DOTENV_NEW", "")
	t.Setenv("AGENT_DOTENV_EXISTING", "keep")
	t.Setenv("AGENT_DOTENV_INLINE", "")
	t.Setenv("AGENT_DOTENV_COMMENT_ONLY", "")
	t.Setenv("AGENT_DOTENV_QUOTED_HASH", "")

	parseDotEnv(strings.NewReader(`
# comment
export AGENT_DOTENV_NEW=secret
AGENT_DOTENV_EXISTING=other
AGENT_DOTENV_INLINE=value # 行内注释
AGENT_DOTENV_COMMENT_ONLY=            # 为空时使用 Mock
AGENT_DOTENV_QUOTED="a # b"
AGENT_DOTENV_QUOTED_HASH="with space"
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
