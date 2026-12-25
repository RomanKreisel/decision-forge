package ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
)

const (
	exportAcceptedID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	exportProposedID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func seedExportADR(t *testing.T, repo *adrstore.FSAdrRepository, id, title, status, date, body string) {
	t.Helper()
	_, err := repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: id, Status: status, Date: date},
		Title:       title,
		Body:        body,
	})
	if err != nil {
		t.Fatalf("seed ADR %s: %v", title, err)
	}
}

// seedLinkedExportCorpus creates an accepted ADR that references a proposed
// one, the fixture used by the selection, lock, and job tests.
func seedLinkedExportCorpus(t *testing.T, dir string) {
	t.Helper()
	repo := adrstore.NewFSAdrRepository(dir)
	target := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: exportProposedID, Status: "proposed", Date: "2026-11-02"},
		Title:       "Proposed Target",
	}
	seedExportADR(t, repo, exportProposedID, target.Title, "proposed", "2026-11-02", "## Context\n\nTarget.\n")
	targetFilename := adr.CanonicalFilename(target)
	seedExportADR(t, repo, exportAcceptedID, "Accepted Source", "accepted", "2026-11-01",
		"## Context\n\nSee [the target]("+targetFilename+").\n")
}

type cachedSummaryCompleter struct{}

func (cachedSummaryCompleter) CompleteChat(_ context.Context, _ string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	type input struct {
		ID string `json:"id"`
	}
	type generated struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
	}
	inputs := make([]input, 0)
	for _, message := range messages {
		if message.Role == provider.RoleUser {
			_ = json.Unmarshal([]byte(message.Content), &inputs)
		}
	}
	response := struct {
		Summaries []generated `json:"summaries"`
	}{Summaries: make([]generated, 0, len(inputs))}
	for _, entry := range inputs {
		response.Summaries = append(response.Summaries, generated{ID: entry.ID, Summary: "A cached summary."})
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return "", provider.Usage{}, err
	}
	return string(encoded), provider.Usage{}, nil
}

func writeCachedSummarySidecar(t *testing.T, dir, adrID, model string) {
	t.Helper()
	service := adrsummary.NewService(dir, model, cachedSummaryCompleter{})
	summaries, err := service.GenerateIDs(context.Background(), []string{adrID}, true)
	if err != nil {
		t.Fatalf("generate cached summary sidecar: %v", err)
	}
	if summaries[adrID].Summary == "" {
		t.Fatalf("generated summary for %s is empty", adrID)
	}
}

func TestExportCatalog_ReturnsItemsEdgesAndSummaryAvailability(t *testing.T) {
	srv, dir := newAPIServer(t)
	seedLinkedExportCorpus(t, dir)
	writeCachedSummarySidecar(t, dir, exportAcceptedID, config.ProviderDefaultModels(config.ProviderOpenRouter).SummaryModel)

	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/export/catalog", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("catalog: status = %d, body = %s", resp.StatusCode, data)
	}
	var body api.ExportCatalogBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(body.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(body.Items))
	}
	if len(body.Edges) != 1 {
		t.Fatalf("edges = %d, want 1 (%s)", len(body.Edges), data)
	}
	if body.Edges[0].From != exportAcceptedID || body.Edges[0].To != exportProposedID || body.Edges[0].Kind != "body" {
		t.Errorf("edge = %+v, want accepted -> proposed body edge", body.Edges[0])
	}
	for _, item := range body.Items {
		if item.ID == exportAcceptedID && !item.HasSummary {
			t.Error("accepted item is missing its cached summary availability")
		}
		if item.ID == exportProposedID && item.HasSummary {
			t.Error("proposed item unexpectedly has a cached summary")
		}
	}
	if body.Summaries.Cached != 1 || body.Summaries.Missing != 1 {
		t.Errorf("summary availability = %+v, want 1 cached / 1 missing", body.Summaries)
	}
	if body.Summaries.AIAvailable {
		t.Error("AIAvailable = true without a project config, want false")
	}
}

func TestPlanExport_DefaultsAndAdditiveInclude(t *testing.T) {
	srv, dir := newAPIServer(t)
	seedLinkedExportCorpus(t, dir)

	_, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{}, nil)
	var body api.ExportPlanBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode default plan: %v", err)
	}
	if body.Counts.Selected != 2 {
		// The accepted seed pulls the referenced proposed ADR in by closure.
		t.Fatalf("selected = %d, want 2 (%s)", body.Counts.Selected, data)
	}
	if body.Items[0].ID != exportAcceptedID && body.Items[0].ID != exportProposedID {
		t.Fatalf("unexpected plan item: %+v", body.Items[0])
	}
	for _, item := range body.Items {
		if item.ID == exportProposedID && (!item.Selected || item.Reason != "reference") {
			t.Errorf("proposed item = %+v, want selected by reference", item)
		}
		if item.ID == exportProposedID && (!item.Locked || len(item.LockReferrers) != 1) {
			t.Errorf("proposed item = %+v, want locked by the accepted source", item)
		}
	}
	if body.Summaries.Mode != "auto" {
		t.Errorf("summary mode = %q, want auto", body.Summaries.Mode)
	}
	if !hasExportWarningCode(body.Warnings, "summaryFallback") {
		t.Errorf("warnings = %+v, want a summaryFallback warning", body.Warnings)
	}

	_, data = doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"statuses": []string{"accepted"},
		"include":  []string{exportProposedID},
	}, nil)
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode include plan: %v", err)
	}
	for _, item := range body.Items {
		if item.ID == exportProposedID && item.Reason != "include" {
			t.Errorf("proposed reason = %q, want include", item.Reason)
		}
	}

	// An explicit empty status set is valid when include supplies the seeds.
	_, data = doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"statuses": []string{},
		"include":  []string{exportProposedID},
	}, nil)
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode exact plan: %v", err)
	}
	if body.Counts.Selected != 1 {
		t.Errorf("exact selection count = %d, want 1 (%s)", body.Counts.Selected, data)
	}
	for _, item := range body.Items {
		if item.Selected != (item.ID == exportProposedID) {
			t.Errorf("item %s selected = %v in an exact-selection plan", item.ID, item.Selected)
		}
	}

	// status all selects every status.
	_, data = doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"statuses": []string{"all"},
	}, nil)
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode all-status plan: %v", err)
	}
	if body.Counts.Selected != 2 {
		t.Errorf("all-status selection = %d, want 2 (%s)", body.Counts.Selected, data)
	}
}

func TestPlanExport_EmptySelectionReturns200(t *testing.T) {
	srv, dir := newAPIServer(t)
	repo := adrstore.NewFSAdrRepository(dir)
	seedExportADR(t, repo, exportAcceptedID, "Only ADR", "accepted", "2026-11-01", "## Context\n\nBody.\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{"statuses": []string{}}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("empty plan: status = %d, body = %s", resp.StatusCode, data)
	}
	var body api.ExportPlanBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode empty plan: %v", err)
	}
	if body.Counts.Total != 1 || body.Counts.Selected != 0 {
		t.Errorf("counts = %+v, want total 1 selected 0", body.Counts)
	}
	if body.Summaries.Reason != "no ADRs selected" {
		t.Errorf("summary reason = %q, want no ADRs selected", body.Summaries.Reason)
	}
	for _, item := range body.Items {
		if item.Selected {
			t.Errorf("item %s is selected in an empty plan", item.ID)
		}
	}
}

func TestPlanExport_LockedExclusionAndInvalidMode(t *testing.T) {
	srv, dir := newAPIServer(t)
	seedLinkedExportCorpus(t, dir)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"exclude": []string{exportProposedID},
	}, nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("locked exclusion: status = %d, want 422 (body = %s)", resp.StatusCode, data)
	}
	if !strings.Contains(string(data), exportAcceptedID) {
		t.Errorf("422 body does not name the referrer: %s", data)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"summaries": "bogus",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid summary mode: status = %d, want 400 (body = %s)", resp.StatusCode, data)
	}

	_, data = doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{
		"summaries": "require",
	}, nil)
	var body api.ExportPlanBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode require plan: %v", err)
	}
	if body.Summaries.Mode != "require" || body.Summaries.AIAvailable {
		t.Errorf("summary plan = %+v, want require with unavailable AI", body.Summaries)
	}
	if !hasExportWarningCode(body.Warnings, "summariesRequired") {
		t.Errorf("warnings = %+v, want summariesRequired", body.Warnings)
	}
}

func TestPlanExport_UsesCachedSummary(t *testing.T) {
	srv, dir := newAPIServer(t)
	repo := adrstore.NewFSAdrRepository(dir)
	seedExportADR(t, repo, exportAcceptedID, "Only ADR", "accepted", "2026-11-01", "## Context\n\nBody.\n")
	writeCachedSummarySidecar(t, dir, exportAcceptedID, config.ProviderDefaultModels(config.ProviderOpenRouter).SummaryModel)

	_, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/plan", map[string]any{}, nil)
	var body api.ExportPlanBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode plan: %v", err)
	}
	if body.Summaries.Cached != 1 || body.Summaries.Missing != 0 {
		t.Fatalf("summary plan = %+v, want one cached summary", body.Summaries)
	}
	if !body.Summaries.Used || body.Summaries.WillGenerate {
		t.Errorf("summary plan = %+v, want used cached summaries without generation", body.Summaries)
	}
	for _, item := range body.Items {
		if item.SummaryState != "cached" {
			t.Errorf("item %s summary state = %q, want cached", item.ID, item.SummaryState)
		}
	}
	if hasExportWarningCode(body.Warnings, "summaryFallback") {
		t.Errorf("warnings = %+v, want no fallback warning when the cache is complete", body.Warnings)
	}
}

func TestExportSiteJob_Lifecycle(t *testing.T) {
	srv, dir := newAPIServer(t)
	repo := adrstore.NewFSAdrRepository(dir)
	seedExportADR(t, repo, exportAcceptedID, "Exportable ADR", "accepted", "2026-11-01", "## Context\n\nBody.\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "off",
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start export: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	if started.JobID == "" || started.StatusURL == "" {
		t.Fatalf("start response = %+v, want jobId and statusUrl", started)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "succeeded" {
		t.Fatalf("job state = %q, want succeeded (%+v)", job.State, job.Error)
	}
	if job.Progress.Stage != "complete" || job.DownloadURL == "" {
		t.Errorf("job = %+v, want complete progress and a download URL", job)
	}
	if job.Result == nil || job.Result.Included != 1 {
		t.Errorf("job result = %+v, want one included ADR", job.Result)
	}

	download, err := http.Get(srv.URL + job.DownloadURL)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	zipBytes, err := io.ReadAll(download.Body)
	_ = download.Body.Close()
	if err != nil {
		t.Fatalf("read download: %v", err)
	}
	if download.StatusCode != http.StatusOK {
		t.Fatalf("download: status = %d, body = %s", download.StatusCode, zipBytes)
	}
	if got := download.Header.Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", got)
	}
	if got := download.Header.Get("Content-Disposition"); !strings.Contains(got, `filename="adr-site.zip"`) {
		t.Errorf("Content-Disposition = %q, want adr-site.zip", got)
	}
	if len(zipBytes) < 4 || string(zipBytes[:2]) != "PK" {
		t.Fatalf("download is not a ZIP (first bytes %q)", zipBytes[:min(4, len(zipBytes))])
	}
	reader, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("open ZIP: %v", err)
	}
	names := make(map[string]bool)
	for _, file := range reader.File {
		names[file.Name] = true
	}
	for _, want := range []string{"adr-site/index.html", "adr-site/export-manifest.json"} {
		if !names[want] {
			t.Errorf("ZIP is missing %s", want)
		}
	}

	resp, data = doJSON(t, http.MethodDelete, srv.URL+started.StatusURL, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel finished job: status = %d, body = %s", resp.StatusCode, data)
	}
	var canceled api.CancelExportJobBody
	if err := json.Unmarshal(data, &canceled); err != nil {
		t.Fatalf("decode cancel: %v", err)
	}
	if canceled.Canceled {
		t.Error("cancel of a finished job reported canceled = true")
	}
}

func TestExportSiteJob_PrintLifecycle(t *testing.T) {
	srv, dir := newAPIServer(t)
	repo := adrstore.NewFSAdrRepository(dir)
	seedExportADR(t, repo, exportAcceptedID, "Printable ADR", "accepted", "2026-11-01", "## Context\n\nPrintable body.\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "off",
		"format":    "print",
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start print export: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "succeeded" {
		t.Fatalf("job state = %q, want succeeded (%+v)", job.State, job.Error)
	}
	if job.PrintURL == "" || job.DownloadURL != "" {
		t.Fatalf("job = %+v, want printUrl and no downloadUrl", job)
	}
	if job.Result == nil || job.Result.Format != "print" {
		t.Fatalf("job result = %+v, want format print", job.Result)
	}

	download, err := http.Get(srv.URL + job.PrintURL)
	if err != nil {
		t.Fatalf("print view: %v", err)
	}
	htmlBytes, err := io.ReadAll(download.Body)
	_ = download.Body.Close()
	if err != nil {
		t.Fatalf("read print view: %v", err)
	}
	if download.StatusCode != http.StatusOK {
		t.Fatalf("print view: status = %d, body = %s", download.StatusCode, htmlBytes)
	}
	for header, want := range map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := download.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := download.Header.Get("Content-Disposition"); !strings.Contains(got, "inline") {
		t.Errorf("Content-Disposition = %q, want inline", got)
	}
	if got := download.Header.Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'none'") {
		t.Errorf("Content-Security-Policy = %q, want script-src 'none'", got)
	}
	html := string(htmlBytes)
	for _, want := range []string{"Printable ADR", `class="df-print-adr"`, "Static export generated by DecisionForge"} {
		if !strings.Contains(html, want) {
			t.Errorf("print document missing %q", want)
		}
	}
	if strings.Contains(html, `<section class="df-print-cover"`) {
		t.Error("single-ADR print document must not include the cover/index page")
	}
	for _, forbidden := range []string{`data-testid="adr-permalink"`, `class="df-toc"`, `class="df-footer-machine"`, "<script"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("print document leaked %q", forbidden)
		}
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+strings.Replace(job.PrintURL, "/print", "/download", 1), nil, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("download of a print job: status = %d, want 409 (body = %s)", resp.StatusCode, data)
	}

	resp, data = doJSON(t, http.MethodDelete, srv.URL+started.StatusURL, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel finished print job: status = %d, body = %s", resp.StatusCode, data)
	}
}

func TestExportSiteJob_ExactPrintIncludesOnlyRequestedADR(t *testing.T) {
	srv, dir := newAPIServer(t)
	seedLinkedExportCorpus(t, dir)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"statuses":  []string{},
		"include":   []string{exportAcceptedID},
		"exact":     true,
		"summaries": "off",
		"format":    "print",
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start exact print: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "succeeded" || job.PrintURL == "" {
		t.Fatalf("job = %+v, want a succeeded print job", job)
	}
	printResp, err := http.Get(srv.URL + job.PrintURL)
	if err != nil {
		t.Fatalf("print view: %v", err)
	}
	htmlBytes, _ := io.ReadAll(printResp.Body)
	_ = printResp.Body.Close()
	html := string(htmlBytes)
	if !strings.Contains(html, "Accepted Source") {
		t.Errorf("print document is missing the requested ADR")
	}
	if strings.Contains(html, "Proposed Target") {
		t.Errorf("exact print document included a referenced ADR")
	}
	if job.Result == nil || job.Result.Included != 1 {
		t.Errorf("result = %+v, want exactly one included ADR", job.Result)
	}
}

func TestExportSite_InvalidFormatReturns400(t *testing.T) {
	srv, _ := newAPIServer(t)
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"format": "pdf",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid format: status = %d, want 400 (body = %s)", resp.StatusCode, data)
	}
}

func TestPrintExceedsLimit(t *testing.T) {
	if printExceedsLimit(maxExportPrintBytes) {
		t.Error("the exact cap must be allowed")
	}
	if !printExceedsLimit(maxExportPrintBytes + 1) {
		t.Error("one byte over the cap must fail")
	}
}

func (m *exportJobManager) printArtifactForTest(jobID, path string) {
	m.mu.Lock()
	job := m.jobs[jobID]
	m.mu.Unlock()
	if job == nil {
		return
	}
	job.setArtifact(path, "print", &api.ExportJobResultBody{Format: "print", Files: 1})
	job.mu.Lock()
	job.state = exportJobSucceeded
	job.mu.Unlock()
}

func TestExportJobManager_PrintExpiryAndCancelCleanup(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	t.Cleanup(manager.Stop)

	path := filepath.Join(t.TempDir(), "adr-print.html")
	if err := os.WriteFile(path, []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatalf("write print doc: %v", err)
	}
	started := make(chan struct{})
	job, err := manager.start("session", func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		close(started)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-started
	manager.printArtifactForTest(job.id, path)

	if _, _, err := manager.openDownload("session", job.id); err != errExportJobWrongFormat {
		t.Errorf("download of a print job = %v, want wrong format", err)
	}
	file, _, err := manager.openPrint("session", job.id)
	if err != nil {
		t.Errorf("print open = %v, want nil", err)
	} else if err := file.Close(); err != nil {
		t.Errorf("close print document: %v", err)
	}

	manager.mu.Lock()
	manager.jobs[job.id].expiresAt = time.Now().Add(-time.Second)
	manager.mu.Unlock()
	manager.sweep()

	if _, _, err := manager.openPrint("session", job.id); err != errExportJobExpired {
		t.Errorf("print after expiry = %v, want expired", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expired print document still exists: %v", err)
	}
}

func TestExportJobManager_CancelRemovesPrintArtifact(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	t.Cleanup(manager.Stop)

	path := filepath.Join(t.TempDir(), "adr-print.html")
	if err := os.WriteFile(path, []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatalf("write print doc: %v", err)
	}
	started := make(chan struct{})
	job, err := manager.start("session", func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		close(started)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-started
	job.setArtifact(path, "print", &api.ExportJobResultBody{Format: "print", Files: 1})

	canceled, err := manager.cancel("session", job.id)
	if err != nil || !canceled {
		t.Fatalf("cancel = %v, %v; want true, nil", canceled, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("canceled print document still exists: %v", err)
	}
}

func TestExportSiteJob_ZeroSelectionFails(t *testing.T) {
	srv, _ := newAPIServer(t)
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"statuses": []string{},
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start empty export: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "failed" || job.Error == nil || job.Error.Code != "no_adrs" {
		t.Fatalf("job = %+v, want failed with code no_adrs", job)
	}
}

func TestExportSiteJob_LockedExclusionFails(t *testing.T) {
	srv, dir := newAPIServer(t)
	seedLinkedExportCorpus(t, dir)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "off",
		"exclude":   []string{exportProposedID},
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start locked export: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "failed" || job.Error == nil || job.Error.Code != "selection_locked" {
		t.Fatalf("job = %+v, want failed with code selection_locked", job)
	}
}

func TestExportJob_UnknownIs404(t *testing.T) {
	srv, _ := newAPIServer(t)
	for _, path := range []string{
		"/api/export/jobs/does-not-exist",
		"/api/export/jobs/does-not-exist/download",
	} {
		resp, data := doJSON(t, http.MethodGet, srv.URL+path, nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404 (body = %s)", path, resp.StatusCode, data)
		}
	}
	resp, data := doJSON(t, http.MethodDelete, srv.URL+"/api/export/jobs/does-not-exist", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE unknown job: status = %d, want 404 (body = %s)", resp.StatusCode, data)
	}
}

func TestExportSiteJob_RequireSummariesWithoutAI(t *testing.T) {
	srv, dir := newAPIServer(t)
	repo := adrstore.NewFSAdrRepository(dir)
	seedExportADR(t, repo, exportAcceptedID, "Exportable ADR", "accepted", "2026-11-01", "## Context\n\nBody.\n")

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "require",
	}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("start require export: status = %d, want 202 (body = %s)", resp.StatusCode, data)
	}
	var started api.ExportSiteBody
	if err := json.Unmarshal(data, &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	job := waitForExportJob(t, srv, started.StatusURL)
	if job.State != "failed" || job.Error == nil || job.Error.Code != "summaries_required" {
		t.Fatalf("job = %+v, want failed with code summaries_required", job)
	}
}

func TestExportSite_InvalidModeReturns400(t *testing.T) {
	srv, _ := newAPIServer(t)
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "bogus",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid mode: status = %d, want 400 (body = %s)", resp.StatusCode, data)
	}
}

func TestExportSite_ConcurrencyLimitReturns409(t *testing.T) {
	srv, _ := newAPIServer(t)
	manager := apiExportJobManager()
	started := make(chan struct{}, 2)
	block := func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		started <- struct{}{}
		<-ctx.Done()
		return nil
	}
	first, err := manager.start("", block)
	if err != nil {
		t.Fatalf("start first job: %v", err)
	}
	t.Cleanup(func() { _, _ = manager.cancel("", first.id) })
	second, err := manager.start("", block)
	if err != nil {
		t.Fatalf("start second job: %v", err)
	}
	t.Cleanup(func() { _, _ = manager.cancel("", second.id) })
	<-started
	<-started

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/export/site", map[string]any{
		"summaries": "off",
	}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("start over the limit: status = %d, want 409 (body = %s)", resp.StatusCode, data)
	}
}

func TestExportAPI_RequiresSession(t *testing.T) {
	dir := t.TempDir()
	repo := adrstore.NewFSAdrRepository(dir)
	router, _, err := api.NewRouterWithLifecycle(NewAPIHandler(repo), api.NewSessionManager(), false)
	if err != nil {
		t.Fatalf("NewRouterWithLifecycle: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/export/catalog", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated catalog: status = %d, want 401 (body = %s)", resp.StatusCode, data)
	}
}

func waitForExportJob(t *testing.T, srv *httptest.Server, statusURL string) api.ExportJobBody {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, data := doJSON(t, http.MethodGet, srv.URL+statusURL, nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("job status: status = %d, body = %s", resp.StatusCode, data)
		}
		var body api.ExportJobBody
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("decode job: %v", err)
		}
		switch body.State {
		case "succeeded", "failed", "canceled":
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", body)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func hasExportWarningCode(warnings []api.ExportWarningBody, code string) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}

func TestExportJobManager_CancelAndSessionOwnership(t *testing.T) {
	manager := newExportJobManager(time.Hour, 2)
	t.Cleanup(manager.Stop)

	started := make(chan struct{})
	job, err := manager.start("session-a", func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		close(started)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-started

	if _, err := manager.lookup("session-b", job.id); err != errExportJobNotFound {
		t.Errorf("other session lookup error = %v, want not found", err)
	}
	if _, err := manager.cancel("session-b", job.id); err != errExportJobNotFound {
		t.Errorf("other session cancel error = %v, want not found", err)
	}

	canceled, err := manager.cancel("session-a", job.id)
	if err != nil || !canceled {
		t.Fatalf("cancel = %v, %v; want true, nil", canceled, err)
	}
	closeDone := make(chan struct{})
	go func() {
		for {
			if job.snapshot().State == "canceled" {
				close(closeDone)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("job did not reach canceled")
	}
	if _, _, err := manager.openDownload("session-a", job.id); err != errExportJobNotReady {
		t.Errorf("download after cancel error = %v, want not ready", err)
	}
}

func TestExportJobManager_ConcurrencyLimit(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	t.Cleanup(manager.Stop)

	started := make(chan struct{})
	job, err := manager.start("session", func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		close(started)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("start first: %v", err)
	}
	<-started
	if _, err := manager.start("session", func(context.Context, *exportJob) *api.ExportJobErrorBody {
		return nil
	}); err != errExportJobsBusy {
		t.Errorf("second start error = %v, want busy", err)
	}
	if _, err := manager.cancel("session", job.id); err != nil {
		t.Fatalf("cleanup first: %v", err)
	}
}

func TestExportJobManager_ExpiredDownloadIs410(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	t.Cleanup(manager.Stop)

	path := filepath.Join(t.TempDir(), "site.zip")
	if err := os.WriteFile(path, []byte("PK\x03\x04"), 0o600); err != nil {
		t.Fatalf("write zip: %v", err)
	}
	job, err := manager.start("session", func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody {
		job.setResult(path, &api.ExportJobResultBody{Files: 1})
		return nil
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for job.snapshot().State != "succeeded" {
		if time.Now().After(deadline) {
			t.Fatalf("job did not succeed: %+v", job.snapshot())
		}
		time.Sleep(time.Millisecond)
	}

	manager.mu.Lock()
	manager.jobs[job.id].expiresAt = time.Now().Add(-time.Second)
	manager.mu.Unlock()
	manager.sweep()

	if _, err := manager.lookup("session", job.id); err != errExportJobNotFound {
		t.Errorf("lookup after expiry error = %v, want not found", err)
	}
	if _, _, err := manager.openDownload("session", job.id); err != errExportJobExpired {
		t.Errorf("download after expiry error = %v, want expired", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expired ZIP still exists: %v", err)
	}
}
