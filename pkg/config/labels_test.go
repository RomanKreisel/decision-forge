package config

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestDefaultLabelsAreValid(t *testing.T) {
	labels := DefaultLabels()
	if len(labels) == 0 {
		t.Fatal("DefaultLabels returned an empty taxonomy")
	}
	if err := ValidateLabels(labels); err != nil {
		t.Fatalf("DefaultLabels are invalid: %v", err)
	}
}

func TestValidateLabels(t *testing.T) {
	long := strings.Repeat("x", MaxLabelRunes+1)
	tooMany := make([]string, MaxLabels+1)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("x", 1) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26))
	}

	tests := []struct {
		name    string
		labels  []string
		wantErr string
	}{
		{name: "ok", labels: []string{"Security", "Performance"}},
		{name: "trimmed ok", labels: []string{" Security "}},
		{name: "max length", labels: []string{strings.Repeat("x", MaxLabelRunes)}},
		{name: "empty", labels: []string{""}, wantErr: "must not be empty"},
		{name: "blank after trim", labels: []string{"   "}, wantErr: "must not be empty"},
		{name: "too long", labels: []string{long}, wantErr: "exceeds"},
		{name: "duplicate", labels: []string{"Security", "Security"}, wantErr: "duplicate"},
		{name: "duplicate after trim", labels: []string{" Security ", "Security"}, wantErr: "duplicate"},
		{name: "case-sensitive", labels: []string{"Security", "security"}},
		{name: "too many", labels: tooMany, wantErr: "at most"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateLabels(tt.labels)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateLabels(%v) = %v, want nil", tt.labels, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateLabels(%v) = %v, want an error containing %q", tt.labels, err, tt.wantErr)
			}
		})
	}
}

func TestParseLabelsAbsentUsesDefault(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, "version: 1\nadr_dir: docs/adr\n")

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.labelsConfigured {
		t.Fatal("labelsConfigured = true for a config without a labels key")
	}
	if got := cfg.EffectiveLabels(); !slices.Equal(got, DefaultLabels()) {
		t.Errorf("EffectiveLabels = %v, want the default taxonomy", got)
	}
}

func TestParseConfiguredLabelsAreTrimmed(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nlabels:\n  - \" Security \"\n  - Performance\n")

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"Security", "Performance"}
	if !cfg.labelsConfigured {
		t.Fatal("labelsConfigured = false for an explicit labels key")
	}
	if got := cfg.EffectiveLabels(); !slices.Equal(got, want) {
		t.Errorf("EffectiveLabels = %v, want %v", got, want)
	}
}

func TestParseExplicitEmptyLabelsMeansNone(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nlabels: []\n")

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.labelsConfigured {
		t.Fatal("labelsConfigured = false for an explicit empty list")
	}
	if got := cfg.EffectiveLabels(); len(got) != 0 {
		t.Errorf("EffectiveLabels = %v, want none", got)
	}
}

func TestSaveSeedsDefaultLabelsAndRoundTrips(t *testing.T) {
	root := t.TempDir()
	cfg := &Config{Version: 1, AdrDir: "docs/adr"}
	if err := Save(cfg, root); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "labels:") {
		t.Fatalf("saved config is missing the seeded labels:\n%s", data)
	}

	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !slices.Equal(loaded.EffectiveLabels(), DefaultLabels()) {
		t.Errorf("round-tripped labels = %v, want the default taxonomy", loaded.EffectiveLabels())
	}
}

func TestSavePreservesExplicitEmptyLabels(t *testing.T) {
	root := t.TempDir()
	cfg := &Config{Version: 1, AdrDir: "docs/adr"}
	cfg.labelsConfigured = true
	if err := Save(cfg, root); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "labels: []") {
		t.Fatalf("saved config does not preserve an explicit empty list:\n%s", data)
	}

	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := loaded.EffectiveLabels(); len(got) != 0 {
		t.Errorf("round-tripped labels = %v, want none", got)
	}
}

func TestSaveTrimsLabels(t *testing.T) {
	root := t.TempDir()
	cfg := &Config{Version: 1, AdrDir: "docs/adr", Labels: []string{" Security ", "Performance"}}
	if err := Save(cfg, root); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"Security", "Performance"}
	if got := loaded.EffectiveLabels(); !slices.Equal(got, want) {
		t.Errorf("round-tripped labels = %v, want %v", got, want)
	}
}

func TestEffectiveLabelsTreatsNonEmptyAsConfigured(t *testing.T) {
	cfg := &Config{Labels: []string{"Custom"}}
	if got := cfg.EffectiveLabels(); !slices.Equal(got, []string{"Custom"}) {
		t.Errorf("EffectiveLabels = %v, want the configured list", got)
	}
}
