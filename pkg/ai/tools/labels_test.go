package tools

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestCreateAdrToolWritesTrimmedLabels(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "create_adr")
	createID := "33333333-3333-4333-8333-333333333333"

	runToolJSON(t, tool, map[string]any{
		"id":      createID,
		"title":   "Labelled decision",
		"status":  "proposed",
		"body":    "## Context\n\nLabelled.\n",
		"labels":  []string{" Security ", "Performance"},
		"summary": "Create a labelled decision",
		"decision-makers": []map[string]any{
			{"name": "A", "email": "a@example.com"},
		},
	})

	created, _, err := repo.GetByUUID(createID)
	if err != nil {
		t.Fatalf("get created ADR: %v", err)
	}
	want := []string{"Security", "Performance"}
	if !slices.Equal(created.Frontmatter.Labels, want) {
		t.Fatalf("labels = %v, want %v", created.Frontmatter.Labels, want)
	}
}

func TestADRWriteSchemaConstrainsLabelsToTheProjectTaxonomy(t *testing.T) {
	cfg := &config.Config{Version: 1, AdrDir: "docs/adr"}
	cfg.SetLabels([]string{"Security", "Performance"})
	schema := adrWriteSchema(Deps{Config: func() (*config.Config, error) { return cfg, nil }}, []string{"title"}, false, false)

	var doc map[string]any
	if err := json.Unmarshal(schema, &doc); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	props, _ := doc["properties"].(map[string]any)
	labels, _ := props["labels"].(map[string]any)
	items, _ := labels["items"].(map[string]any)
	enum, _ := items["enum"].([]any)
	var got []string
	for _, value := range enum {
		if text, ok := value.(string); ok {
			got = append(got, text)
		}
	}
	want := []string{"Security", "Performance"}
	if !slices.Equal(got, want) {
		t.Fatalf("labels enum = %v, want %v", got, want)
	}
}

func TestADRWriteSchemaRejectsLabelsWhenTheProjectHasNone(t *testing.T) {
	cfg := &config.Config{Version: 1, AdrDir: "docs/adr"}
	cfg.SetLabels([]string{})
	schema := adrWriteSchema(Deps{Config: func() (*config.Config, error) { return cfg, nil }}, []string{"title"}, false, false)

	var doc map[string]any
	if err := json.Unmarshal(schema, &doc); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	props, _ := doc["properties"].(map[string]any)
	labels, _ := props["labels"].(map[string]any)
	if max, ok := labels["maxItems"].(float64); !ok || max != 0 {
		t.Fatalf("labels maxItems = %v, want 0", labels["maxItems"])
	}
}
