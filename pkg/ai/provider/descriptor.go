package provider

import "slices"

// Built-in provider identifiers. Config and API layers use these constants so
// provider metadata has one source of truth.
const (
	IDOpenRouter = "openrouter"
	IDOpenCode   = "opencode"
	IDFake       = "fake"
)

// ModelDefaults is the provider-neutral default model set for one provider.
type ModelDefaults struct {
	ChatModel      string
	SummaryModel   string
	SearchModel    string
	EmbeddingModel string
}

// Descriptor describes one named provider preset. Adding a provider means
// registering a descriptor and a runtime factory, not editing provider switches
// in config, API, export, and CLI code.
type Descriptor struct {
	ID            string
	LabelKey      string
	EnvKey        string
	KeyURL        string
	DefaultPlan   string
	Plans         []string
	PlanLabels    map[string]string
	PlanLabelKeys map[string]string
	Selectable    bool
	Keyless       bool
	Defaults      ModelDefaults
}

var descriptors = []Descriptor{
	{
		ID:         IDOpenRouter,
		LabelKey:   "settings.providerOpenrouter",
		EnvKey:     "OPENROUTER_API_KEY",
		KeyURL:     "https://openrouter.ai/keys",
		Selectable: true,
		Defaults: ModelDefaults{
			ChatModel:      "openai/gpt-6-luna",
			SummaryModel:   "openai/gpt-6-luna",
			SearchModel:    "openai/gpt-6-luna",
			EmbeddingModel: "openai/text-embedding-3-small",
		},
	},
	{
		ID:            IDOpenCode,
		LabelKey:      "settings.providerOpencode",
		EnvKey:        "OPENCODE_API_KEY",
		KeyURL:        "https://opencode.ai/auth",
		DefaultPlan:   "go",
		Plans:         []string{"go", "payg"},
		PlanLabels:    map[string]string{"go": "Go", "payg": "pay-as-you-go"},
		PlanLabelKeys: map[string]string{"go": "settings.opencodePlan.go", "payg": "settings.opencodePlan.payg"},
		Selectable:    true,
		Defaults: ModelDefaults{
			ChatModel:      "gpt-6-luna",
			SummaryModel:   "gpt-6-luna",
			SearchModel:    "gpt-6-luna",
			EmbeddingModel: "text-embedding-3-small",
		},
	},
	{
		ID:         IDFake,
		LabelKey:   "settings.providerFake",
		Selectable: false,
		Keyless:    true,
		Defaults: ModelDefaults{
			ChatModel:      "openai/gpt-6-luna",
			SummaryModel:   "openai/gpt-6-luna",
			SearchModel:    "openai/gpt-6-luna",
			EmbeddingModel: "openai/text-embedding-3-small",
		},
	},
}

// DescriptorFor returns the named provider descriptor.
func DescriptorFor(id string) (Descriptor, bool) {
	for _, descriptor := range descriptors {
		if descriptor.ID == id {
			return descriptor, true
		}
	}
	return Descriptor{}, false
}

// Descriptors returns all built-in provider descriptors in stable order.
func Descriptors() []Descriptor {
	return append([]Descriptor(nil), descriptors...)
}

// ProviderIDs returns all supported provider identifiers in stable order.
func ProviderIDs() []string {
	out := make([]string, 0, len(descriptors))
	for _, descriptor := range descriptors {
		out = append(out, descriptor.ID)
	}
	return out
}

// SupportsPlan reports whether a provider descriptor accepts plan.
func (d Descriptor) SupportsPlan(plan string) bool {
	return len(d.Plans) > 0 && slices.Contains(d.Plans, plan)
}

// KnownPlan reports whether plan belongs to any registered provider. It is used
// by config validation so arbitrary plan strings are rejected even when the
// selected provider is unset or has no plans.
func KnownPlan(plan string) bool {
	if plan == "" {
		return true
	}
	for _, descriptor := range descriptors {
		if slices.Contains(descriptor.Plans, plan) {
			return true
		}
	}
	return false
}
