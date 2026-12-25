package ops

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/app"
	"github.com/romankreisel/decision-forge/pkg/config"
)

const testADRID = "11111111-1111-4111-8111-111111111111"

func newAPIServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	if err := adrtemplate.WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(dir)
	store := adrtemplate.NewStore(dir, []config.TemplateRef{
		{Name: adrtemplate.DefaultTemplateName, Path: adrtemplate.DefaultTemplatePath},
	})
	router, _, err := api.NewRouter(NewAPIHandler(repo, WithTemplateStore(store)))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, dir
}

func doJSON(t *testing.T, method, url string, payload any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, data
}

func sampleBody(title, body string) api.ADRBody {
	return adrBody(testADRID, title, body)
}

func adrBody(id, title, body string) api.ADRBody {
	return api.ADRBody{
		ID:     id,
		Title:  title,
		Status: "proposed",
		Date:   "2026-11-01",
		DecisionMakers: []api.RoleMemberBody{
			{Name: "Roman Kreisel", Email: "mail@romankreisel.de"},
		},
		Body: body,
	}
}

func TestAPIHandler_ETagRoundTrip(t *testing.T) {
	srv, _ := newAPIServer(t)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", sampleBody("First Decision", "## Context\n\nText.\n"), nil)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create: status = %d, body = %s", resp.StatusCode, data)
	}

	resp, _ = doJSON(t, http.MethodGet, srv.URL+"/api/adrs/"+testADRID, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("ETag = %q, want a quoted strong validator", etag)
	}

	updated := sampleBody("Second Decision", "## Context\n\nText.\n")
	resp, data = doJSON(t, http.MethodPut, srv.URL+"/api/adrs/"+testADRID, updated, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update with matching ETag: status = %d, body = %s", resp.StatusCode, data)
	}
	newETag := resp.Header.Get("ETag")
	if newETag == "" || newETag == etag {
		t.Fatalf("update ETag = %q, want a new value", newETag)
	}

	resp, _ = doJSON(t, http.MethodPut, srv.URL+"/api/adrs/"+testADRID, updated, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("update with stale ETag: status = %d, want 412", resp.StatusCode)
	}

	resp, _ = doJSON(t, http.MethodDelete, srv.URL+"/api/adrs/"+testADRID, nil, map[string]string{"If-Match": newETag})
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("delete with matching ETag: status = %d", resp.StatusCode)
	}
}

func TestHasErrorFindingsSkipsCorpusLevelAttachmentFindings(t *testing.T) {
	corpusLevel := []adr.Finding{{
		Severity: adr.SeverityError,
		Code:     "attachmentUnreferenced",
		Field:    "attachment",
	}}
	if app.HasBlockingError(corpusLevel) {
		t.Fatal("an unreferenced attachment must not block a write")
	}
	bodyLevel := []adr.Finding{{
		Severity: adr.SeverityError,
		Code:     "attachmentCrossAdr",
		Field:    "body",
	}}
	if !app.HasBlockingError(bodyLevel) {
		t.Fatal("a cross-ADR attachment link must block a write")
	}
}

func TestAPIHandler_ValidateReportsUnresolvedReferenceAsFinding(t *testing.T) {
	srv, _ := newAPIServer(t)
	const unknownID = "99999999-9999-4999-8999-999999999999"
	body := sampleBody("Unresolved Reference", "## Context\n\nSee [gone](adr://"+unknownID+"/gone.md).\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs/validate", body, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: status = %d, body = %s", resp.StatusCode, data)
	}
	var findings []api.FindingBody
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	found := false
	for _, finding := range findings {
		if finding.Code == "referenceTargetNotFound" && finding.Field == "body" {
			found = true
		}
	}
	if !found {
		t.Fatalf("findings = %+v, want a referenceTargetNotFound body finding", findings)
	}
}

func TestAPIHandler_WarningsDoNotBlockCreate(t *testing.T) {
	srv, _ := newAPIServer(t)
	// A link to a missing file produces bodyLinkTargetNotFound, a warning.
	body := "## Context\n\nSee [missing](missing_22222222-2222-4222-8222-222222222222.md).\n"
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", sampleBody("Warning Only", body), nil)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create with warning-only findings: status = %d, body = %s", resp.StatusCode, data)
	}
}

func TestAPIHandler_DuplicateIDReturns409(t *testing.T) {
	srv, _ := newAPIServer(t)
	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", sampleBody("First Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("seed create: status = %d, body = %s", resp.StatusCode, data)
	}

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", sampleBody("Duplicate", "## Context\n\nText.\n"), nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("create with duplicate ID: status = %d, want 409 (body = %s)", resp.StatusCode, data)
	}
}

func TestAPIHandler_DuplicateTitleIsRejected(t *testing.T) {
	srv, _ := newAPIServer(t)
	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", sampleBody("Shared Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("seed create: status = %d, body = %s", resp.StatusCode, data)
	}

	const secondID = "22222222-2222-4222-8222-222222222222"
	colliding := adrBody(secondID, "  shared decision  ", "## Context\n\nText.\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs/validate", colliding, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: status = %d, body = %s", resp.StatusCode, data)
	}
	var findings []api.FindingBody
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	found := false
	for _, finding := range findings {
		if finding.Code == "duplicateTitle" && finding.Severity == adr.SeverityError && finding.Field == "title" {
			found = true
		}
	}
	if !found {
		t.Fatalf("findings = %+v, want a duplicateTitle error", findings)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/adrs", colliding, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("create with duplicate title: status = %d, want 409 (body = %s)", resp.StatusCode, data)
	}
}

func TestAPIHandler_CanonicalizesBodyLinksOnRead(t *testing.T) {
	srv, dir := newAPIServer(t)
	const targetID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const sourceID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", adrBody(targetID, "First Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("seed create: status = %d, body = %s", resp.StatusCode, data)
	}

	source := adrBody(sourceID, "Second Decision", "See [first](adr://"+targetID+"/stale.md).\n")
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", source, nil)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create source: status = %d, body = %s", resp.StatusCode, data)
	}
	var created api.ADRBody
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	wantCanonical := "adr://" + targetID + "/first-decision.md"
	if !strings.Contains(created.Body, wantCanonical) {
		t.Errorf("create response body = %q, want it to contain %q", created.Body, wantCanonical)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/adrs/"+sourceID, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d", resp.StatusCode)
	}
	var got api.ADRBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	if !strings.Contains(got.Body, wantCanonical) {
		t.Errorf("get response body = %q, want it to contain %q", got.Body, wantCanonical)
	}

	stored, err := os.ReadFile(filepath.Join(dir, "second-decision_"+sourceID+".md"))
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	wantRelative := "first-decision_" + targetID + ".md"
	if !strings.Contains(string(stored), wantRelative) {
		t.Errorf("stored body = %q, want the relative link %q", stored, wantRelative)
	}
	if strings.Contains(string(stored), "adr://") {
		t.Errorf("stored body must not contain adr://:\n%s", stored)
	}
}

func TestAPIHandler_ValidateRelativizesAdrBodyLinks(t *testing.T) {
	srv, _ := newAPIServer(t)
	const targetID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const sourceID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", adrBody(targetID, "First Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("seed create: status = %d, body = %s", resp.StatusCode, data)
	}
	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", adrBody(sourceID, "Second Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create source: status = %d, body = %s", resp.StatusCode, data)
	}

	draft := adrBody(sourceID, "Second Decision", "See [first](adr://"+targetID+"/stale.md).\n")
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs/"+sourceID+"/validate", draft, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: status = %d, body = %s", resp.StatusCode, data)
	}
	var findings []api.FindingBody
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none after relativizing an API-form body", findings)
	}
}

func TestAPIHandler_CanonicalizesSupersededBy(t *testing.T) {
	srv, dir := newAPIServer(t)
	const targetID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const sourceID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

	if resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", adrBody(targetID, "First Decision", "## Context\n\nText.\n"), nil); resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("seed create: status = %d, body = %s", resp.StatusCode, data)
	}

	source := adrBody(sourceID, "Old Decision", "## Context\n\nText.\n")
	source.Status = "superseded"
	source.SupersededBy = "adr://" + targetID + "/stale.md"
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adrs", source, nil)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("create source: status = %d, body = %s", resp.StatusCode, data)
	}
	var created api.ADRBody
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	wantCanonical := "adr://" + targetID + "/first-decision.md"
	if created.SupersededBy != wantCanonical {
		t.Errorf("response supersededBy = %q, want %q", created.SupersededBy, wantCanonical)
	}

	stored, err := os.ReadFile(filepath.Join(dir, "old-decision_"+sourceID+".md"))
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	wantRelative := "first-decision_" + targetID + ".md"
	if !strings.Contains(string(stored), "supersededBy: "+wantRelative) {
		t.Errorf("stored supersededBy = %q, want %q", stored, wantRelative)
	}
	if strings.Contains(string(stored), "adr://") {
		t.Errorf("stored file must not contain adr://:\n%s", stored)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/adrs/"+sourceID, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d", resp.StatusCode)
	}
	var got api.ADRBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if got.SupersededBy != wantCanonical {
		t.Errorf("get supersededBy = %q, want %q", got.SupersededBy, wantCanonical)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/adrs/"+sourceID+"/validate", source, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: status = %d, body = %s", resp.StatusCode, data)
	}
	var findings []api.FindingBody
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none after relativizing supersededBy", findings)
	}
}

func getTemplate(t *testing.T, srv *httptest.Server) (api.ADRTemplateBody, string) {
	t.Helper()
	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/adr-template", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get template: status = %d, body = %s", resp.StatusCode, data)
	}
	var body api.ADRTemplateBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode template: %v", err)
	}
	return body, resp.Header.Get("ETag")
}

func TestAPIHandler_AdrTemplateRoundTrip(t *testing.T) {
	srv, _ := newAPIServer(t)

	tmpl, etag := getTemplate(t, srv)
	if tmpl.Name == "" || tmpl.Path == "" || tmpl.Content == "" {
		t.Fatalf("template = %+v, want name, path, and content", tmpl)
	}
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("ETag = %q, want a quoted strong validator", etag)
	}

	updated := tmpl
	updated.Content = strings.Replace(tmpl.Content, "## Context", "## Context (edited)", 1)

	resp, data := doJSON(t, http.MethodPut, srv.URL+"/api/adr-template", api.UpdateAdrTemplateBody{Content: updated.Content}, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update template: status = %d, body = %s", resp.StatusCode, data)
	}
	newETag := resp.Header.Get("ETag")
	if newETag == "" || newETag == etag {
		t.Fatalf("update ETag = %q, want a new value", newETag)
	}

	got, gotETag := getTemplate(t, srv)
	if !strings.Contains(got.Content, "## Context (edited)") {
		t.Errorf("stored template does not contain the update:\n%s", got.Content)
	}
	if gotETag != newETag {
		t.Errorf("GET ETag = %q, want %q", gotETag, newETag)
	}

	resp, _ = doJSON(t, http.MethodPut, srv.URL+"/api/adr-template", api.UpdateAdrTemplateBody{Content: updated.Content}, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("update with stale ETag: status = %d, want 412", resp.StatusCode)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/adr-template/reset", nil, map[string]string{"X-Requested-With": "dfcli"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset template: status = %d, body = %s", resp.StatusCode, data)
	}
	var reset api.ADRTemplateBody
	if err := json.Unmarshal(data, &reset); err != nil {
		t.Fatalf("decode reset response: %v", err)
	}
	if reset.Content != tmpl.Content {
		t.Error("reset did not restore the default template")
	}
}

func TestAPIHandler_AdrTemplateByName(t *testing.T) {
	dir := t.TempDir()
	if err := adrtemplate.WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}
	secondPath := filepath.Join(dir, "templates", "second.md")
	if err := os.MkdirAll(filepath.Dir(secondPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(secondPath, adrtemplate.Content, 0o644); err != nil {
		t.Fatalf("write second template: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(dir)
	store := adrtemplate.NewStore(dir, []config.TemplateRef{
		{Name: adrtemplate.DefaultTemplateName, Path: adrtemplate.DefaultTemplatePath},
		{Name: "Second", Path: "templates/second.md"},
	})
	router, _, err := api.NewRouter(NewAPIHandler(repo, WithTemplateStore(store)))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/adr-template?name=Second", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get named template: status = %d, body = %s", resp.StatusCode, data)
	}
	var named api.ADRTemplateBody
	if err := json.Unmarshal(data, &named); err != nil {
		t.Fatalf("decode named template: %v", err)
	}
	if named.Name != "Second" || named.Path != "templates/second.md" {
		t.Fatalf("named template = %+v, want the Second entry", named)
	}

	etag := resp.Header.Get("ETag")
	edited := named
	edited.Content = strings.Replace(named.Content, "## Context", "## Context (named edit)", 1)
	resp, data = doJSON(t, http.MethodPut, srv.URL+"/api/adr-template?name=Second",
		api.UpdateAdrTemplateBody{Content: edited.Content}, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update named template: status = %d, body = %s", resp.StatusCode, data)
	}

	defaultTemplate, _ := getTemplate(t, srv)
	if strings.Contains(defaultTemplate.Content, "named edit") {
		t.Error("editing the second template changed the primary template")
	}
	_, namedBody := doJSON(t, http.MethodGet, srv.URL+"/api/adr-template?name=Second", nil, nil)
	if !strings.Contains(string(namedBody), "named edit") {
		t.Errorf("named template was not updated: %s", namedBody)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/adr-template?name=Missing", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get missing template: status = %d, want 404, body = %s", resp.StatusCode, data)
	}
}

func TestAPIHandler_AdrTemplateRejectsInvalidContent(t *testing.T) {
	srv, _ := newAPIServer(t)
	_, etag := getTemplate(t, srv)

	resp, data := doJSON(t, http.MethodPut, srv.URL+"/api/adr-template", api.UpdateAdrTemplateBody{Content: "# no frontmatter\n"}, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update with invalid template: status = %d, want 400 (body = %s)", resp.StatusCode, data)
	}
}

func TestAPIHandler_AdrTemplateValidate(t *testing.T) {
	srv, _ := newAPIServer(t)
	tmpl, _ := getTemplate(t, srv)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/adr-template/validate", api.UpdateAdrTemplateBody{Content: tmpl.Content}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate default: status = %d, body = %s", resp.StatusCode, data)
	}
	var findings []api.FindingBody
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("default template findings = %+v, want none", findings)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/adr-template/validate", api.UpdateAdrTemplateBody{Content: "# no frontmatter\n"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate invalid: status = %d, body = %s", resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, &findings); err != nil {
		t.Fatalf("decode findings: %v", err)
	}
	if len(findings) != 1 || findings[0].Code != "templateParseError" {
		t.Errorf("findings = %+v, want one templateParseError", findings)
	}
}

func TestAPIHandler_AdrTemplateWarningsDoNotBlock(t *testing.T) {
	srv, _ := newAPIServer(t)
	tmpl, etag := getTemplate(t, srv)

	warnOnly := strings.Replace(tmpl.Content, adr.TemplateDatePlaceholder, "2026-01-01", 1)
	resp, data := doJSON(t, http.MethodPut, srv.URL+"/api/adr-template", api.UpdateAdrTemplateBody{Content: warnOnly}, map[string]string{"If-Match": etag})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update with warning-only findings: status = %d, body = %s", resp.StatusCode, data)
	}

	missingID := strings.Replace(tmpl.Content, adr.TemplateIDPlaceholder, "11111111-1111-4111-8111-111111111111", 1)
	resp, data = doJSON(t, http.MethodPut, srv.URL+"/api/adr-template", api.UpdateAdrTemplateBody{Content: missingID}, map[string]string{"If-Match": resp.Header.Get("ETag")})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update without the ID placeholder: status = %d, want 400 (body = %s)", resp.StatusCode, data)
	}
}
