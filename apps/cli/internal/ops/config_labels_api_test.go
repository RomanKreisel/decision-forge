package ops

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestConfig_LabelsRoundTripAndValidation(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}

	cfg, etag := getConfigBody(t, ts)
	if !slices.Equal(cfg.Labels, config.DefaultLabels()) {
		t.Fatalf("initial labels = %v, want the default taxonomy", cfg.Labels)
	}

	payload := api.UpdateConfigBody{
		AdrDir:              "docs/adr",
		Labels:              []string{"Process", "AI"},
		AIWebSearchProvider: "wikipedia",
	}
	resp, body := updateConfig(t, ts, etag, payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update labels: status = %d, body = %s", resp.StatusCode, body)
	}
	var saved api.ConfigBody
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if !slices.Equal(saved.Labels, []string{"Process", "AI"}) {
		t.Fatalf("saved labels = %v, want [Process AI]", saved.Labels)
	}
	if stored := readProjectConfig(t, ts.root); !strings.Contains(stored, "labels:") {
		t.Fatalf("config.yml is missing labels:\n%s", stored)
	}

	_, etag = getConfigBody(t, ts)
	payload.Labels = []string{}
	resp, body = updateConfig(t, ts, etag, payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear labels: status = %d, body = %s", resp.StatusCode, body)
	}
	var cleared api.ConfigBody
	if err := json.Unmarshal(body, &cleared); err != nil {
		t.Fatalf("decode clear response: %v", err)
	}
	if len(cleared.Labels) != 0 {
		t.Fatalf("cleared labels = %v, want none", cleared.Labels)
	}
	if stored := readProjectConfig(t, ts.root); !strings.Contains(stored, "labels: []") {
		t.Fatalf("config.yml does not preserve an explicit empty list:\n%s", stored)
	}

	_, etag = getConfigBody(t, ts)
	payload.Labels = []string{"Process", "Process"}
	resp, body = updateConfig(t, ts, etag, payload)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate labels: status = %d, want 422, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "duplicate label") {
		t.Fatalf("duplicate labels body = %s, want the duplicate message", body)
	}

	payload.Labels = []string{strings.Repeat("x", config.MaxLabelRunes+1)}
	resp, body = updateConfig(t, ts, etag, payload)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("too-long label: status = %d, want 422, body = %s", resp.StatusCode, body)
	}
}
