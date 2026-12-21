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

func TestWebSearchKeyAccount_UsesBareProviderName(t *testing.T) {
	if got := WebSearchKeyAccount(" tavily "); got != "tavily" {
		t.Fatalf("WebSearchKeyAccount = %q, want tavily", got)
	}
	if got, project := WebSearchKeyAccount("tavily"), ProjectAIKeyAccount("one", "tavily"); got == project {
		t.Fatalf("WebSearchKeyAccount = %q collides with project account %q", got, project)
	}
}
