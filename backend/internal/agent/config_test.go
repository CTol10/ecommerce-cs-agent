package agent

import (
	"os"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	t.Setenv("AGENT_DOTENV_NEW", "")
	t.Setenv("AGENT_DOTENV_EXISTING", "keep")

	parseDotEnv(strings.NewReader(`
# comment
export AGENT_DOTENV_NEW=secret
AGENT_DOTENV_EXISTING=other
AGENT_DOTENV_QUOTED="with space"
EMPTY=
`))

	if got := os.Getenv("AGENT_DOTENV_NEW"); got != "secret" {
		t.Fatalf("expected dotenv value, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_EXISTING"); got != "keep" {
		t.Fatalf("dotenv must not override existing env, got %q", got)
	}
	if got := os.Getenv("AGENT_DOTENV_QUOTED"); got != "with space" {
		t.Fatalf("expected quotes stripped, got %q", got)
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
