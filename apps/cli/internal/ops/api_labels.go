package ops

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/sessionid"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
)

const labelSuggestionPrompt = `You assign labels to an Architecture Decision Record from a fixed project taxonomy.
Return strict JSON only, shaped as {"labels":["..."]}.
Rules:
- Choose at most 5 labels, and only from the supplied labels list.
- Use the title, status, body, and current labels.
- Return an empty list when nothing fits.
- Do not invent labels or explain your choice.`

// SuggestAdrLabels proposes matching project labels for a draft ADR. It never
// blocks an editor save: unavailable AI, an empty taxonomy, and provider
// failures all return available=false.
func (h *APIHandler) SuggestAdrLabels(ctx context.Context, input *api.LabelSuggestionInput) (*api.LabelSuggestionOutput, error) {
	prov, _, cfg, err := h.chatProviderFactory(ctx)
	if err != nil {
		return &api.LabelSuggestionOutput{Body: api.LabelSuggestionResultBody{Available: false}}, nil
	}
	body, _ := suggestAdrLabels(ctx, prov, cfg, input.Body)
	return &api.LabelSuggestionOutput{Body: *body}, nil
}

// suggestAdrLabels is the shared suggestion pipeline for the HTTP endpoint and
// the CLI. Callers resolve the provider/config and decide how to report an
// unavailable AI.
func suggestAdrLabels(ctx context.Context, prov provider.Provider, cfg *config.Config, input api.LabelSuggestionBody) (*api.LabelSuggestionResultBody, error) {
	unavailable := &api.LabelSuggestionResultBody{Available: false}
	if strings.TrimSpace(input.Title) == "" && strings.TrimSpace(input.Body) == "" {
		return unavailable, nil
	}
	model := cfg.EffectiveAISummaryModel()
	taxonomy := cfg.EffectiveLabels()
	if strings.TrimSpace(model) == "" || len(taxonomy) == 0 {
		return unavailable, nil
	}

	current := normalizeCurrentLabels(input.CurrentLabels, taxonomy)
	body := truncateLabelSuggestionText(input.Body, 6000)
	// Providers that route or cache by conversation (OpenCode) require a
	// session header. A draft is not an ADR yet, so scope the session to the
	// suggested content: retries of the same draft stay coherent, and different
	// drafts never share a session.
	if setter, ok := prov.(provider.SessionSetter); ok {
		setter.SetSessionID(sessionid.Content("adr-labels", input.Title, input.Status, body, strings.Join(current, "\x00")))
	}
	payload, err := json.Marshal(map[string]any{
		"title":         input.Title,
		"status":        input.Status,
		"body":          body,
		"labels":        taxonomy,
		"currentLabels": current,
	})
	if err != nil {
		return unavailable, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	text, _, err := prov.CompleteChat(callCtx, model, []provider.Message{
		{Role: provider.RoleSystem, Content: labelSuggestionPrompt},
		{Role: provider.RoleUser, Content: string(payload)},
	}, true)
	if err != nil {
		return unavailable, nil
	}

	suggested := parseSuggestedLabels(text, taxonomy)
	added, removed := labelDiff(current, suggested)
	return &api.LabelSuggestionResultBody{
		Available: true,
		Suggested: suggested,
		Added:     added,
		Removed:   removed,
		Model:     model,
	}, nil
}

func normalizeCurrentLabels(labels, taxonomy []string) []string {
	if len(labels) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(taxonomy))
	for _, label := range taxonomy {
		allowed[strings.TrimSpace(label)] = true
	}
	out := make([]string, 0, len(labels))
	seen := make(map[string]bool, len(labels))
	for _, raw := range labels {
		label := strings.TrimSpace(raw)
		if label == "" || !allowed[label] || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return out
}

func parseSuggestedLabels(text string, taxonomy []string) []string {
	cleaned := extractLabelSuggestionJSON(text)
	if cleaned == "" {
		return nil
	}
	var response struct {
		Labels    []string `json:"labels"`
		Suggested []string `json:"suggested"`
	}
	if err := json.Unmarshal([]byte(cleaned), &response); err != nil {
		return nil
	}
	raw := response.Labels
	if len(raw) == 0 {
		raw = response.Suggested
	}
	allowed := make(map[string]bool, len(taxonomy))
	for _, label := range taxonomy {
		allowed[strings.TrimSpace(label)] = true
	}
	out := make([]string, 0, min(len(raw), 5))
	seen := make(map[string]bool, len(raw))
	for _, rawLabel := range raw {
		label := strings.TrimSpace(rawLabel)
		if label == "" || !allowed[label] || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
		if len(out) == 5 {
			break
		}
	}
	return out
}

func labelDiff(current, suggested []string) (added, removed []string) {
	currentSet := make(map[string]bool, len(current))
	for _, label := range current {
		currentSet[label] = true
	}
	suggestedSet := make(map[string]bool, len(suggested))
	for _, label := range suggested {
		suggestedSet[label] = true
		if !currentSet[label] {
			added = append(added, label)
		}
	}
	for _, label := range current {
		if !suggestedSet[label] {
			removed = append(removed, label)
		}
	}
	return added, removed
}

func extractLabelSuggestionJSON(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		if newline := strings.IndexByte(text, '\n'); newline >= 0 {
			text = text[newline+1:]
		}
		text = strings.TrimSpace(text)
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return ""
}

func truncateLabelSuggestionText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
