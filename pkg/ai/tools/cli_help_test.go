package tools

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCLIHelpToolUsesTheInjectedCommandHelp(t *testing.T) {
	registry := NewRegistry(Deps{
		CLIHelp: func(path ...string) (string, error) {
			if len(path) == 2 && path[0] == "adr" && path[1] == "lint" {
				return "Usage:\n  dfcli adr lint [uuid-prefix] [flags]\nFlags:\n  --fix  ...,", nil
			}
			return "", errors.New("unknown command")
		},
	})
	tool, ok := registry.Get(Namespace + "cli_help")
	if !ok {
		t.Fatal("cli_help is not registered when CLIHelp is injected")
	}
	result, err := tool.Run(context.Background(), `{"command":"adr lint"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "dfcli adr lint") || !strings.Contains(result.Content, "--fix") {
		t.Fatalf("content = %q, want the real CLI help", result.Content)
	}
	if !strings.Contains(result.Summary, "adr lint") {
		t.Fatalf("summary = %q, want the command label", result.Summary)
	}

	if _, err := tool.Run(context.Background(), `{"command":"does-not-exist"}`); err == nil {
		t.Fatal("unknown command must fail the tool")
	}
}

func TestCLIHelpToolIsOmittedWithoutARenderer(t *testing.T) {
	registry := NewRegistry(Deps{})
	if _, ok := registry.Get(Namespace + "cli_help"); ok {
		t.Fatal("cli_help must not be registered without a help renderer")
	}
}
