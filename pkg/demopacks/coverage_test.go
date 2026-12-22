package demopacks

import (
	"strings"
	"testing"
)

func TestPackMetadataHelpersAndUnknownIDs(t *testing.T) {
	ids, err := IDs()
	if err != nil {
		t.Fatalf("IDs: %v", err)
	}
	if len(ids) == 0 {
		t.Fatal("no embedded pack ids")
	}
	pack, err := Get(ids[0])
	if err != nil {
		t.Fatalf("Get(%q): %v", ids[0], err)
	}
	if pack.Dir() != "packs/"+ids[0] {
		t.Errorf("Dir() = %q", pack.Dir())
	}
	summary := pack.StatusSummary()
	if summary == "" || !strings.Contains(summary, "accepted") {
		t.Errorf("StatusSummary() = %q", summary)
	}
	if _, err := Get("missing-pack"); err == nil || !strings.Contains(err.Error(), "valid:") {
		t.Errorf("Get(unknown) error = %v, want available id list", err)
	}
	if _, err := Get("Bad_ID"); err == nil || !strings.Contains(err.Error(), "unknown demo pack") {
		t.Errorf("Get(invalid id) error = %v", err)
	}
}

func TestPackCheckRejectsInvalidManifests(t *testing.T) {
	ids, err := IDs()
	if err != nil || len(ids) == 0 {
		t.Fatalf("IDs: %v", err)
	}
	base, err := Get(ids[0])
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"schema", func(m *Manifest) { m.Schema = 2 }},
		{"missing id", func(m *Manifest) { m.ID = "" }},
		{"dir mismatch", func(m *Manifest) { m.ID = "other-id" }},
		{"invalid id", func(m *Manifest) { m.ID = "Bad_ID" }},
		{"missing product", func(m *Manifest) { m.Product = " " }},
		{"invalid size", func(m *Manifest) { m.Size = "huge" }},
		{"count mismatch", func(m *Manifest) { m.ADRCount++ }},
		{"invalid status", func(m *Manifest) { m.StatusCounts["weird"] = 1 }},
		{"negative count", func(m *Manifest) {
			m.StatusCounts = map[string]int{"accepted": -1}
		}},
		{"status sum mismatch", func(m *Manifest) {
			m.StatusCounts = map[string]int{"accepted": m.ADRCount - 1}
		}},
		{"bad start date", func(m *Manifest) { m.DateRange[0] = "not-a-date" }},
		{"bad end date", func(m *Manifest) { m.DateRange[1] = "not-a-date" }},
		{"reversed dates", func(m *Manifest) { m.DateRange[0], m.DateRange[1] = m.DateRange[1], m.DateRange[0] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			broken := base
			broken.Manifest.StatusCounts = map[string]int{}
			for status, count := range base.StatusCounts {
				broken.Manifest.StatusCounts[status] = count
			}
			broken.Manifest.DateRange = base.DateRange
			tc.mutate(&broken.Manifest)
			if err := broken.Check(); err == nil {
				t.Fatal("Check accepted an invalid manifest")
			}
		})
	}
	if err := base.Check(); err != nil {
		t.Fatalf("valid pack failed Check: %v", err)
	}
}
