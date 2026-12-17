package ops

import (
	"context"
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

func TestAPIHandler_LabelsRoundTrip(t *testing.T) {
	srv, dir := newAPIServer(t)

	body := sampleBody("Labeled Decision", "## Context\n\nText.\n")
	body.Labels = []string{" Security ", "Performance"}

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", body, nil)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create: status = %d, body = %s", resp.StatusCode, data)
	}
	var created api.ADRBody
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	want := []string{"Security", "Performance"}
	if !slices.Equal(created.Labels, want) {
		t.Fatalf("create labels = %v, want %v", created.Labels, want)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/adrs/"+testADRID, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	var got api.ADRBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	if !slices.Equal(got.Labels, want) {
		t.Fatalf("get labels = %v, want %v", got.Labels, want)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/adrs", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status = %d", resp.StatusCode)
	}
	var list api.ListAdrsBody
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	var item *api.ADRListItem
	for i := range list.Items {
		if list.Items[i].ID == testADRID {
			item = &list.Items[i]
			break
		}
	}
	if item == nil {
		t.Fatalf("list does not contain %s: %+v", testADRID, list.Items)
	}
	if !slices.Equal(item.Labels, want) {
		t.Fatalf("list labels = %v, want %v", item.Labels, want)
	}

	updated := sampleBody("Labeled Decision", "## Context\n\nText.\n")
	updated.Labels = []string{"Data"}
	resp, data = doJSON(t, http.MethodPut, srv.URL+"/api/adrs/"+testADRID, updated, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update: status = %d, body = %s", resp.StatusCode, data)
	}
	var updatedBody api.ADRBody
	if err := json.Unmarshal(data, &updatedBody); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if !slices.Equal(updatedBody.Labels, []string{"Data"}) {
		t.Fatalf("update labels = %v, want [Data]", updatedBody.Labels)
	}

	stored, err := os.ReadFile(filepath.Join(dir, "labeled-decision_"+testADRID+".md"))
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	for _, wantLine := range []string{"labels:", "- Data"} {
		if !strings.Contains(string(stored), wantLine) {
			t.Errorf("stored file is missing %q:\n%s", wantLine, stored)
		}
	}
	if strings.Contains(string(stored), "- Security") {
		t.Errorf("stored file still contains the replaced label:\n%s", stored)
	}
}

func TestAPIHandler_LabelSuggestionUnavailableWithoutAI(t *testing.T) {
	srv, _ := newAPIServer(t)

	body := api.LabelSuggestionBody{
		Title:  "Draft decision",
		Body:   "## Context\n\nText.\n",
		Status: "proposed",
	}
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs/labels/suggest", body, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("suggest labels: status = %d, body = %s", resp.StatusCode, data)
	}
	var out api.LabelSuggestionResultBody
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode suggestion: %v", err)
	}
	if out.Available {
		t.Fatalf("available = true without AI, body = %s", data)
	}
}

func TestSuggestAdrLabelsSetsContentScopedSession(t *testing.T) {
	// sessionRecordingProvider (api_ai_test.go) captures the session ID the
	// suggestion must set, because OpenCode rejects requests without one.
	prov := &sessionRecordingProvider{
		Provider: &staticProvider{jsonResponse: `{"labels":["Security"]}`},
	}
	cfg := &config.Config{AISummaryModel: "gpt-test", Labels: []string{"Security", "Data"}}
	input := api.LabelSuggestionBody{
		Title:         "Draft decision",
		Body:          "## Context\n\nText.\n",
		Status:        "proposed",
		CurrentLabels: []string{"Data"},
	}

	result, err := suggestAdrLabels(context.Background(), prov, cfg, input)
	if err != nil {
		t.Fatalf("suggestAdrLabels: %v", err)
	}
	if !result.Available {
		t.Fatal("suggestion is unavailable, want an available result")
	}
	if prov.sessionID == "" {
		t.Fatal("suggestion did not set a provider session; OpenCode rejects requests without it")
	}
	if !strings.HasPrefix(prov.sessionID, "ses_") {
		t.Fatalf("session = %q, want a ses_ prefix", prov.sessionID)
	}

	first := prov.sessionID
	if _, err := suggestAdrLabels(context.Background(), prov, cfg, input); err != nil {
		t.Fatalf("suggestAdrLabels retry: %v", err)
	}
	if prov.sessionID != first {
		t.Fatalf("same draft produced a different session: %q != %q", prov.sessionID, first)
	}

	other := input
	other.Body = "## Context\n\nDifferent text.\n"
	if _, err := suggestAdrLabels(context.Background(), prov, cfg, other); err != nil {
		t.Fatalf("suggestAdrLabels other draft: %v", err)
	}
	if prov.sessionID == first {
		t.Fatal("different drafts shared one session")
	}
}

func TestParseSuggestedLabelsFiltersAndCaps(t *testing.T) {
	suggested := parseSuggestedLabels(`{"labels":[" Security ","Bogus","Performance","Security","Data","Technology","Process"]}`,
		[]string{"Security", "Performance", "Data", "Technology", "Process"})
	want := []string{"Security", "Performance", "Data", "Technology", "Process"}
	if !slices.Equal(suggested, want) {
		t.Fatalf("suggested = %v, want %v", suggested, want)
	}
	added, removed := labelDiff([]string{"Data", "UX"}, suggested)
	if !slices.Equal(added, []string{"Security", "Performance", "Technology", "Process"}) {
		t.Fatalf("added = %v", added)
	}
	if !slices.Equal(removed, []string{"UX"}) {
		t.Fatalf("removed = %v", removed)
	}
}

func TestAPIHandler_RejectsUnknownLabel(t *testing.T) {
	srv, _ := newAPIServer(t)

	body := sampleBody("Bad Label", "## Context\n\nText.\n")
	body.Labels = []string{"Bogus"}

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", body, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create with an unknown label: status = %d, body = %s", resp.StatusCode, data)
	}
}
