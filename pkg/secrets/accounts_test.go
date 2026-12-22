package secrets

import "testing"

func TestAIKeyAccounts_GlobalIsBackwardCompatible(t *testing.T) {
	if got := GlobalAIKeyAccount("openrouter"); got != "openrouter" {
		t.Fatalf("GlobalAIKeyAccount = %q, want openrouter", got)
	}
	if got := GlobalAIKeyAccount(" openrouter "); got != "openrouter" {
		t.Fatalf("GlobalAIKeyAccount trims whitespace: %q", got)
	}
}

func TestAIKeyAccounts_ProjectIncludesUUIDAndProvider(t *testing.T) {
	got := ProjectAIKeyAccount("0b0c-uuid", "opencode")
	if want := "project:0b0c-uuid:opencode"; got != want {
		t.Fatalf("ProjectAIKeyAccount = %q, want %q", got, want)
	}
	if got == GlobalAIKeyAccount("opencode") {
		t.Fatal("project account collides with the global provider account")
	}
	if a, b := ProjectAIKeyAccount("one", "opencode"), ProjectAIKeyAccount("two", "opencode"); a == b {
		t.Fatal("different projects share a keychain account")
	}
	if a, b := ProjectAIKeyAccount("one", "opencode"), ProjectAIKeyAccount("one", "openrouter"); a == b {
		t.Fatal("different providers share a project keychain account")
	}
}

func TestWebSearchKeyAccount_IncludesProjectIDAndProvider(t *testing.T) {
	got := WebSearchKeyAccount("0b0c-uuid", "tavily")
	if want := "project:0b0c-uuid:tavily"; got != want {
		t.Fatalf("WebSearchKeyAccount = %q, want %q", got, want)
	}
	if got := WebSearchKeyAccount(" 0b0c-uuid ", " tavily "); got != "project:0b0c-uuid:tavily" {
		t.Fatalf("WebSearchKeyAccount did not trim whitespace: %q", got)
	}
	if got := WebSearchKeyAccount("0b0c-uuid", "tavily"); got == "tavily" {
		t.Fatal("WebSearchKeyAccount used the bare provider account")
	}
	if a, b := WebSearchKeyAccount("one", "tavily"), WebSearchKeyAccount("two", "tavily"); a == b {
		t.Fatal("different projects share a web-search keychain account")
	}
	if a, b := WebSearchKeyAccount("one", "tavily"), WebSearchKeyAccount("one", "other"); a == b {
		t.Fatal("different web-search providers share a project keychain account")
	}
}
