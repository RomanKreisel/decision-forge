package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGenerateRendersFrontmatterLabels(t *testing.T) {
	input, opts := fixtureInput(t)
	const id = "11111111-1111-4111-8111-111111111111"
	for _, a := range input.ADRs {
		if a.Frontmatter.ID == id {
			a.Frontmatter.Labels = []string{"Data", "Technology"}
		}
	}

	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(out, "adr", id+".html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{string(index), string(page)} {
		for _, want := range []string{"df-label--c1", "df-label--c7", ">Data<", ">Technology<"} {
			if !strings.Contains(content, want) {
				t.Errorf("rendered page is missing %q", want)
			}
		}
	}

	machine, err := os.ReadFile(filepath.Join(out, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ADRs []struct {
			ID     string   `json:"id"`
			Labels []string `json:"labels"`
		} `json:"adrs"`
	}
	if err := json.Unmarshal(machine, &doc); err != nil {
		t.Fatalf("decode index.json: %v", err)
	}
	found := false
	for _, item := range doc.ADRs {
		if item.ID == id {
			found = true
			if !slices.Equal(item.Labels, []string{"Data", "Technology"}) {
				t.Errorf("index.json labels = %v, want [Data Technology]", item.Labels)
			}
		}
	}
	if !found {
		t.Fatalf("index.json does not contain %s:\n%s", id, machine)
	}

	search, err := os.ReadFile(filepath.Join(out, "assets", "search-index.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(search), `"l":["Data","Technology"]`) {
		t.Errorf("search index is missing the frontmatter labels:\n%s", search)
	}
}
