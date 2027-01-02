package config

import (
	"strings"
	"testing"
)

func TestValidateAIBaseURL(t *testing.T) {
	base := &Config{
		Version:    1,
		AdrDir:     "docs/adr",
		AISettings: AISettings{Version: 1, AIProvider: ProviderOllama},
	}
	root := t.TempDir()

	for _, valid := range []string{"", "http://localhost:11434", "https://proxy.example/api/v1/"} {
		cfg := *base
		cfg.AIBaseURL = valid
		if err := cfg.Validate(root); err != nil {
			t.Errorf("Validate(ai_base_url=%q) = %v", valid, err)
		}
	}

	for _, invalid := range []string{"localhost:11434", "ftp://example.com", "http://", "http://[::1"} {
		cfg := *base
		cfg.AIBaseURL = invalid
		if err := cfg.Validate(root); err == nil || !strings.Contains(err.Error(), "ai_base_url") {
			t.Errorf("Validate(ai_base_url=%q) = %v, want ai_base_url error", invalid, err)
		}
	}

	compatible := *base
	compatible.AIProvider = ProviderOpenAICompatible
	if err := compatible.Validate(root); err == nil || !strings.Contains(err.Error(), "ai_base_url is required") {
		t.Errorf("openai-compatible without base URL = %v, want required error", err)
	}
	compatible.AIBaseURL = "http://localhost:1234/v1"
	if err := compatible.Validate(root); err != nil {
		t.Errorf("openai-compatible with base URL = %v", err)
	}
}
