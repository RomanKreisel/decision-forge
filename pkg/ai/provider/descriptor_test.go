package provider

import (
	"context"
	"testing"
)

func TestDescriptorsExposeStableBuiltIns(t *testing.T) {
	if got, want := ProviderIDs(), []string{IDOpenRouter, IDOpenCode, IDOllama, IDOpenAICompatible, IDFake}; len(got) != len(want) {
		t.Fatalf("ProviderIDs() = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("ProviderIDs() = %v, want %v", got, want)
			}
		}
	}

	descriptors := Descriptors()
	if len(descriptors) != 5 {
		t.Fatalf("Descriptors() returned %d entries, want 5", len(descriptors))
	}
	// Callers must not be able to mutate the registry through the returned slice.
	descriptors[0].ID = "mutated"
	if again := Descriptors(); again[0].ID != IDOpenRouter {
		t.Fatalf("registry entry mutated through Descriptors() copy: %q", again[0].ID)
	}

	openrouter, ok := DescriptorFor(IDOpenRouter)
	if !ok || openrouter.ID != IDOpenRouter || openrouter.EnvKey != "OPENROUTER_API_KEY" || !openrouter.Selectable || openrouter.Keyless {
		t.Fatalf("openrouter descriptor = %+v, ok=%v", openrouter, ok)
	}
	if openrouter.Defaults.ChatModel == "" || openrouter.Defaults.SummaryModel == "" || openrouter.Defaults.SearchModel == "" || openrouter.Defaults.EmbeddingModel == "" {
		t.Fatalf("openrouter defaults incomplete: %+v", openrouter.Defaults)
	}
	if openrouter.SupportsPlan("go") {
		t.Fatal("openrouter unexpectedly supports a plan")
	}

	opencode, ok := DescriptorFor(IDOpenCode)
	if !ok || opencode.DefaultPlan != "go" || len(opencode.Plans) != 2 || opencode.PlanLabelKeys["go"] == "" {
		t.Fatalf("opencode descriptor = %+v, ok=%v", opencode, ok)
	}
	if !opencode.SupportsPlan("go") || !opencode.SupportsPlan("payg") || opencode.SupportsPlan("enterprise") {
		t.Fatalf("openCode plan support wrong for %v", opencode.Plans)
	}

	ollama, ok := DescriptorFor(IDOllama)
	if !ok || !ollama.Selectable || !ollama.Keyless || !ollama.HasCatalog ||
		ollama.DefaultBaseURL == "" || ollama.RequiresBaseURL ||
		!openrouter.HasCatalog || !opencode.HasCatalog {
		t.Fatalf("ollama descriptor = %+v, ok=%v", ollama, ok)
	}
	if ollama.Defaults.ChatModel == "" || ollama.Defaults.EmbeddingModel == "" {
		t.Fatalf("ollama defaults incomplete: %+v", ollama.Defaults)
	}

	compatible, ok := DescriptorFor(IDOpenAICompatible)
	if !ok || !compatible.Selectable || !compatible.Keyless || !compatible.HasCatalog || !compatible.RequiresBaseURL || compatible.EnvKey == "" {
		t.Fatalf("openai-compatible descriptor = %+v, ok=%v", compatible, ok)
	}

	fake, ok := DescriptorFor(IDFake)
	if !ok || fake.Selectable || !fake.Keyless || fake.HasCatalog {
		t.Fatalf("fake descriptor = %+v, ok=%v", fake, ok)
	}

	if _, ok := DescriptorFor("missing"); ok {
		t.Fatal("DescriptorFor(missing) returned ok=true")
	}
}

func TestKnownPlan(t *testing.T) {
	if !KnownPlan("") {
		t.Fatal("empty plan must be accepted as the provider default")
	}
	for _, plan := range []string{"go", "payg"} {
		if !KnownPlan(plan) {
			t.Fatalf("KnownPlan(%q) = false, want true", plan)
		}
	}
	if KnownPlan("unknown") {
		t.Fatal("KnownPlan(unknown) = true, want false")
	}
}

func TestUsageEmpty(t *testing.T) {
	if !(Usage{}).Empty() {
		t.Fatal("zero usage must report Empty")
	}
	for _, usage := range []Usage{
		{PromptTokens: 1},
		{CompletionTokens: 1},
		{TotalTokens: 1},
	} {
		if usage.Empty() {
			t.Fatalf("usage %+v reported Empty", usage)
		}
	}
}

func TestSessionIDContext(t *testing.T) {
	if got := SessionIDFromContext(nil); got != "" {
		t.Fatalf("SessionIDFromContext(nil) = %q, want empty", got)
	}
	if got := SessionIDFromContext(context.Background()); got != "" {
		t.Fatalf("SessionIDFromContext(background) = %q, want empty", got)
	}
	if ctx := WithSessionID(nil, "session-1"); SessionIDFromContext(ctx) != "session-1" {
		t.Fatal("WithSessionID(nil, id) did not attach the id")
	}
	base := context.Background()
	if got := WithSessionID(base, ""); got != base {
		t.Fatal("WithSessionID with an empty id should return the same context")
	}
	ctx := WithSessionID(context.Background(), "  spaced  ")
	if got := SessionIDFromContext(ctx); got != "  spaced  " {
		t.Fatalf("SessionIDFromContext = %q, want trimmed input preserved verbatim", got)
	}
}

func TestCompletionCallBudget(t *testing.T) {
	if !AllowCompletionCall(nil) || !AllowCompletionCall(context.Background()) {
		t.Fatal("contexts without a budget must allow unlimited completion calls")
	}

	budget := WithCompletionCallLimit(context.Background(), 2)
	if !AllowCompletionCall(budget) || !AllowCompletionCall(budget) {
		t.Fatal("first two calls must consume the budget")
	}
	if AllowCompletionCall(budget) {
		t.Fatal("third call exceeded the budget")
	}

	zero := WithCompletionCallLimit(context.Background(), -5)
	if AllowCompletionCall(zero) {
		t.Fatal("a negative limit must behave like zero allowed calls")
	}
}
