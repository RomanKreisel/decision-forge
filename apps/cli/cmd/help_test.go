package cmd

import (
	"strings"
	"testing"
)

func TestHelpTextRendersRootAndSubcommands(t *testing.T) {
	root, err := HelpText()
	if err != nil {
		t.Fatalf("HelpText root: %v", err)
	}
	for _, want := range []string{"dfcli", "adr", "cleanup", "web"} {
		if !strings.Contains(root, want) {
			t.Fatalf("root help missing %q:\n%s", want, root)
		}
	}

	lint, err := HelpText("adr", "lint")
	if err != nil {
		t.Fatalf("HelpText adr lint: %v", err)
	}
	if !strings.Contains(lint, "dfcli adr lint") || !strings.Contains(lint, "--fix") {
		t.Fatalf("adr lint help missing its usage/flags:\n%s", lint)
	}

	if _, err := HelpText("does-not-exist"); err == nil {
		t.Fatal("unknown command must return an error")
	}
}
