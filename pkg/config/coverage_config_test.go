package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProviderDescriptorHelpers(t *testing.T) {
	if got := ProviderEnvKey(ProviderOpenRouter); got != "OPENROUTER_API_KEY" {
		t.Errorf("ProviderEnvKey(openrouter) = %q", got)
	}
	if got := ProviderEnvKey("missing"); got != "" {
		t.Errorf("ProviderEnvKey(missing) = %q, want empty", got)
	}
	if got := ProviderKeyURL(ProviderOpenRouter); got == "" {
		t.Error("ProviderKeyURL(openrouter) is empty")
	}
	if got := ProviderKeyURL("missing"); got != "" {
		t.Errorf("ProviderKeyURL(missing) = %q, want empty", got)
	}
	if !ProviderKeyless(ProviderFake) || !ProviderKeyless(ProviderOllama) || !ProviderKeyless(ProviderOpenAICompatible) || ProviderKeyless(ProviderOpenRouter) || ProviderKeyless("missing") {
		t.Error("ProviderKeyless results are wrong")
	}
	if got := ProviderDefaultPlan(ProviderOpenCode); got != "go" {
		t.Errorf("ProviderDefaultPlan(opencode) = %q, want go", got)
	}
	if got := ProviderDefaultPlan("missing"); got != "" {
		t.Errorf("ProviderDefaultPlan(missing) = %q, want empty", got)
	}
	if !ProviderSupportsPlan(ProviderOpenCode, "payg") || ProviderSupportsPlan(ProviderOpenRouter, "go") || ProviderSupportsPlan("missing", "go") {
		t.Error("ProviderSupportsPlan results are wrong")
	}
	if got := ProviderPlanLabel(ProviderOpenCode, "go"); got != "Go" {
		t.Errorf("ProviderPlanLabel(go) = %q", got)
	}
	if got := ProviderPlanLabel(ProviderOpenCode, "unknown"); got != "unknown" {
		t.Errorf("ProviderPlanLabel(unknown) = %q", got)
	}
	if got := ProviderPlanLabel("missing", "plan"); got != "plan" {
		t.Errorf("ProviderPlanLabel(missing) = %q", got)
	}
	plans := ProviderPlans()
	if len(plans) != 2 || plans[0] != "go" || plans[1] != "payg" {
		t.Errorf("ProviderPlans() = %v, want [go payg]", plans)
	}
	if descriptors := AIProviderDescriptors(); len(descriptors) != 5 {
		t.Errorf("AIProviderDescriptors() = %d, want 5", len(descriptors))
	}
	if descriptor, ok := ProviderDescriptorFor(ProviderFake); !ok || descriptor.ID != ProviderFake {
		t.Errorf("ProviderDescriptorFor(fake) = %+v, %v", descriptor, ok)
	}
	if _, ok := ProviderDescriptorFor("missing"); ok {
		t.Error("ProviderDescriptorFor(missing) returned ok")
	}
}

func TestWebSearchProviderDescriptorHelpers(t *testing.T) {
	descriptors := WebSearchProviderDescriptors()
	if len(descriptors) != 2 {
		t.Fatalf("WebSearchProviderDescriptors() = %d, want 2", len(descriptors))
	}
	descriptors[0].ID = "mutated"
	if again := WebSearchProviderDescriptors(); again[0].ID != DefaultAIWebSearchProvider {
		t.Error("WebSearchProviderDescriptors returned mutable storage")
	}
	if descriptor, ok := WebSearchProviderDescriptorFor(WebSearchProviderTavily); !ok || !descriptor.RequiresKey || descriptor.KeyURL == "" {
		t.Errorf("tavily descriptor = %+v, %v", descriptor, ok)
	}
	if _, ok := WebSearchProviderDescriptorFor("missing"); ok {
		t.Error("WebSearchProviderDescriptorFor(missing) returned ok")
	}
	if got := WebSearchProviderEnvKey(WebSearchProviderTavily); got != TavilyAPIKeyEnv {
		t.Errorf("WebSearchProviderEnvKey(tavily) = %q", got)
	}
	if got := WebSearchProviderEnvKey(DefaultAIWebSearchProvider); got != "" {
		t.Errorf("WebSearchProviderEnvKey(wikipedia) = %q, want empty", got)
	}
	if got := WebSearchProviderEnvKey("missing"); got != "" {
		t.Errorf("WebSearchProviderEnvKey(missing) = %q, want empty", got)
	}
}

func TestSetLabelsAndExists(t *testing.T) {
	cfg := &Config{}
	cfg.SetLabels([]string{" Data ", "Security"})
	if got := cfg.EffectiveLabels(); len(got) != 2 || got[0] != "Data" || got[1] != "Security" {
		t.Errorf("SetLabels effective = %v", got)
	}
	cfg.SetLabels(nil)
	if got := cfg.EffectiveLabels(); len(got) != 0 {
		t.Errorf("explicit empty labels effective = %v, want empty", got)
	}

	root := t.TempDir()
	if Exists(root) {
		t.Fatal("Exists reported a project without config.yml")
	}
	if err := os.MkdirAll(ConfigDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigPath(root), []byte("version: 1\nadr_dir: docs/adr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Exists(root) {
		t.Fatal("Exists missed a regular config.yml")
	}
	if err := os.Remove(ConfigPath(root)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ConfigPath(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if Exists(root) {
		t.Fatal("Exists accepted a directory at config.yml")
	}
	if got := IsWithinRoot(root, filepath.Join(root, "child")); !got {
		t.Error("IsWithinRoot rejected a child path")
	}
}
