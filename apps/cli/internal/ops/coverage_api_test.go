package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
)

func doMultipart(t *testing.T, method, url, filename string, data []byte, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	request, err := http.NewRequest(method, url, &body)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, responseBody
}

func saveTestGroup(t *testing.T, wiring *chatWiring, groupID string, recordIDs ...string) {
	t.Helper()
	if err := wiring.changes.SaveGroup(changes.Group{
		ID:        groupID,
		Summary:   "test group " + groupID,
		Timestamp: time.Now().UTC(),
		RecordIDs: recordIDs,
	}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
}

func appendBodyMarker(t *testing.T, wiring *chatWiring, uuid, recordID, groupID, marker string) (before string, after string) {
	t.Helper()
	before, _ = rawADR(t, wiring, uuid)
	after = before + marker + "\n"
	if groupID != "" {
		saveTestGroup(t, wiring, groupID, recordID)
	}
	appendChange(t, wiring, uuid, before, after, recordID, groupID)
	return before, after
}

func TestChangeAPIMutationsCoverKeepDiffGroupsAllAndRestore(t *testing.T) {
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Change API", "Body.\n")
	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}

	// Forward diff plus keep-leaves-content.
	appendBodyMarker(t, wiring, testADRID, "rec-diff", "g-diff", "Diff marker")
	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/rec-diff/diff", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("diff status = %d, body = %s", resp.StatusCode, body)
	}
	if len(body) == 0 || !strings.Contains(string(body), "Diff marker") {
		t.Fatalf("diff body = %s, want the change marker", body)
	}
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/rec-diff/keep", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("keep status = %d, body = %s", resp.StatusCode, body)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/rec-diff", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("kept detail status = %d, want 404", resp.StatusCode)
	}
	if current, _ := rawADR(t, wiring, testADRID); !strings.Contains(current, "Diff marker") {
		t.Fatalf("kept content = %q, want marker retained", current)
	}

	// Group keep and group revert.
	appendBodyMarker(t, wiring, testADRID, "rec-kgrp", "g-keep", "Keep group marker")
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/groups/g-keep/keep", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("group keep status = %d, body = %s", resp.StatusCode, body)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/rec-kgrp", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("kept group detail status = %d, want 404", resp.StatusCode)
	}
	beforeRevertGroup, _ := appendBodyMarker(t, wiring, testADRID, "rec-rgrp", "g-revert", "Revert group marker")
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/groups/g-revert/revert", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("group revert status = %d, body = %s", resp.StatusCode, body)
	}
	if current, _ := rawADR(t, wiring, testADRID); current != beforeRevertGroup {
		t.Fatalf("group revert content = %q, want %q", current, beforeRevertGroup)
	}

	// Restore requires confirmation and restores the accepted baseline.
	beforeRestore, _ := appendBodyMarker(t, wiring, testADRID, "rec-restore", "g-restore", "Restore marker")
	resp, _ = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/rec-restore/restore", api.RestoreChangeBody{Confirm: false}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unconfirmed restore status = %d, want 400", resp.StatusCode)
	}
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/rec-restore/restore", api.RestoreChangeBody{Confirm: true}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore status = %d, body = %s", resp.StatusCode, body)
	}
	if current, _ := rawADR(t, wiring, testADRID); current != beforeRestore {
		t.Fatalf("restore content = %q, want %q", current, beforeRestore)
	}

	// Keep all and revert all.
	appendBodyMarker(t, wiring, testADRID, "rec-keepall", "g-keepall", "Keep all marker")
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/keep-all", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("keep all status = %d, body = %s", resp.StatusCode, body)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/rec-keepall", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("keep-all detail status = %d, want 404", resp.StatusCode)
	}
	beforeRevertAll, _ := appendBodyMarker(t, wiring, testADRID, "rec-revertall", "g-revertall", "Revert all marker")
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/revert-all", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revert all status = %d, body = %s", resp.StatusCode, body)
	}
	if current, _ := rawADR(t, wiring, testADRID); current != beforeRevertAll {
		t.Fatalf("revert-all content = %q, want %q", current, beforeRevertAll)
	}

	// Auto-grouped record (no saved group) produces the fallback summary.
	appendBodyMarker(t, wiring, testADRID, "rec-auto", "", "Auto group marker")
	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "Changed ") || !strings.Contains(string(body), "rec-auto") {
		t.Fatalf("auto group list = %s, want fallback summary and record", body)
	}
	resp, _ = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/rec-auto/keep", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("auto group keep status = %d", resp.StatusCode)
	}

	// Missing-record branches.
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/missing/diff", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing diff status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/missing/keep", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing keep status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/groups/missing/keep", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing group keep status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/groups/missing/revert", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing group revert status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/missing/restore", api.RestoreChangeBody{Confirm: true}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing restore status = %d, want 404", resp.StatusCode)
	}
}

func TestChangeAPIRevertReportsStaleConflict(t *testing.T) {
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Stale change", "Body.\n")
	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	appendBodyMarker(t, wiring, testADRID, "rec-stale", "g-stale", "Stale marker")
	entries, err := os.ReadDir(ps.adrDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".md") {
			path := filepath.Join(ps.adrDir, entry.Name())
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("ReadFile: %v", readErr)
			}
			if writeErr := os.WriteFile(path, append(data, []byte("\nExternal edit.\n")...), 0o644); writeErr != nil {
				t.Fatalf("WriteFile: %v", writeErr)
			}
		}
	}
	if resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes", nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("list after external edit status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/rec-stale/revert", nil, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale revert status = %d, want 409, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "changes/stale") {
		t.Errorf("stale revert body = %s, want changes/stale", body)
	}
}

func TestAttachmentAPILifecycleAndErrors(t *testing.T) {
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Attachment owner", "Body.\n")
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

	resp, body := doMultipart(t, http.MethodPost, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments", "pixel.png", png, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d, body = %s", resp.StatusCode, body)
	}
	var uploaded api.AttachmentBody
	if err := json.Unmarshal(body, &uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if uploaded.Filename != "pixel.png" || uploaded.ContentType != "image/png" || !uploaded.Inline || uploaded.Size != int64(len(png)) {
		t.Fatalf("uploaded = %+v", uploaded)
	}

	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", resp.StatusCode, body)
	}
	var list []api.AttachmentBody
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0].Filename != "pixel.png" {
		t.Fatalf("list = %+v", list)
	}

	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d", resp.StatusCode)
	}
	if !bytes.Equal(body, png) {
		t.Fatalf("attachment bytes = %q, want uploaded bytes", body)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("Content-Disposition = %q, want inline", resp.Header.Get("Content-Disposition"))
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("attachment response has no ETag")
	}
	resp, _ = doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", nil, map[string]string{"If-None-Match": etag})
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional get status = %d, want 304", resp.StatusCode)
	}

	// Replace with stale and matching If-Match.
	resp, _ = doMultipart(t, http.MethodPut, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", "pixel.png", []byte("new"), map[string]string{"If-Match": "stale"})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("stale replace status = %d, want 412", resp.StatusCode)
	}
	replacement := []byte("\x89PNG\r\n\x1a\nreplaced")
	resp, body = doMultipart(t, http.MethodPut, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", "pixel.png", replacement, map[string]string{"If-Match": uploaded.Hash})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replace status = %d, body = %s", resp.StatusCode, body)
	}
	if resp.Header.Get("ETag") == "" {
		t.Error("replace response has no ETag")
	}

	// Rename rewrites the owner reference and moves the file.
	resp, body = doJSON(t, http.MethodPatch, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", api.RenameAttachmentBody{Name: "renamed.png"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rename status = %d, body = %s", resp.StatusCode, body)
	}
	var renamed api.AttachmentBody
	if err := json.Unmarshal(body, &renamed); err != nil {
		t.Fatalf("decode rename: %v", err)
	}
	if renamed.Filename != "renamed.png" {
		t.Fatalf("renamed = %+v", renamed)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/pixel.png", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("old filename status = %d, want 404", resp.StatusCode)
	}

	// Delete and then missing-file/owner error mappings.
	resp, _ = doJSON(t, http.MethodDelete, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/renamed.png", nil, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodDelete, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/renamed.png", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("second delete status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/renamed.png", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing get status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPatch, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments/missing.png", api.RenameAttachmentBody{Name: "x.png"}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing rename status = %d, want 404", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/00000000-0000-4000-8000-000000000099/attachments", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing owner list status = %d, want 404", resp.StatusCode)
	}
	resp, _ = doMultipart(t, http.MethodPost, ps.srv.URL+"/api/adrs/"+testADRID+"/attachments", "empty.txt", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty upload status = %d, want 400", resp.StatusCode)
	}
}

func TestAttachmentAndPreviewHelpers(t *testing.T) {
	for _, tc := range []struct {
		header string
		hash   string
		want   bool
	}{
		{"", "abc", false},
		{"*", "abc", true},
		{"abc", "abc", true},
		{`"abc"`, "abc", true},
		{"different", "abc", false},
	} {
		if got := etagMatches(tc.header, tc.hash); got != tc.want {
			t.Errorf("etagMatches(%q, %q) = %v, want %v", tc.header, tc.hash, got, tc.want)
		}
	}
	for _, testErr := range []error{
		adr.ErrAttachmentConflict,
		adr.ErrAttachmentTooLarge,
		adr.ErrAttachmentUnsupported,
		adr.ErrAttachmentNotFound,
		adr.ErrAttachmentInvalid,
		os.ErrPermission,
	} {
		if err := mapAttachmentError(testErr); err == nil {
			t.Errorf("mapAttachmentError(%v) returned nil", testErr)
		}
	}
	if mapping := mapAttachmentError(nil); mapping != nil {
		t.Errorf("mapAttachmentError(nil) = %v, want nil", mapping)
	}
}

func TestPreviewAPIHandlesSuccessAndFailure(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	ps.createADR(t, testADRID, "Preview decision", "Body.\n")

	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/"+testADRID+"/preview", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", resp.StatusCode, body)
	}
	var preview api.AdrPreviewBody
	if err := json.Unmarshal(body, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if strings.TrimSpace(preview.Preview) == "" {
		t.Fatal("preview is empty")
	}

	resp, _ = doJSON(t, http.MethodGet, ps.srv.URL+"/api/adrs/00000000-0000-4000-8000-000000000099/preview", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing preview status = %d, want 404", resp.StatusCode)
	}

	unavailable := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	unavailable.createADR(t, testADRID, "No AI", "Body.\n")
	if resp, _ := doJSON(t, http.MethodGet, unavailable.srv.URL+"/api/adrs/"+testADRID+"/preview", nil, nil); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unavailable preview status = %d, want 503", resp.StatusCode)
	}
}

func TestLintAPIReportsAndFixesCorpus(t *testing.T) {
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Lint decision", "## Context\n\nSee [missing](missing_22222222-2222-4222-8222-222222222222.md).\n")
	orphanDir := filepath.Join(ps.adrDir, adr.AttachmentsDirName, "22222222-2222-4222-8222-222222222222")
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatalf("mkdir orphan dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "orphan.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatalf("write orphan attachment: %v", err)
	}

	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/adr/lint", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lint status = %d, body = %s", resp.StatusCode, body)
	}
	var report api.LintReportBody
	if err := json.Unmarshal(body, &report); err != nil {
		t.Fatalf("decode lint: %v", err)
	}
	if len(report.Files) == 0 || report.WarningCount == 0 && report.ErrorCount == 0 {
		t.Fatalf("lint report = %+v, want findings", report)
	}
	foundAttachmentAction := false
	for _, file := range report.Files {
		for _, finding := range file.Findings {
			if finding.Code == "attachmentUnreferenced" && finding.Action == "delete-attachment" && finding.AttachmentOwner == "22222222-2222-4222-8222-222222222222" {
				foundAttachmentAction = true
			}
		}
	}
	if !foundAttachmentAction {
		t.Fatalf("lint report missing attachment delete action: %+v", report.Files)
	}

	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/adr/lint/fix", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lint fix status = %d, body = %s", resp.StatusCode, body)
	}
	var fixed api.FixLintBody
	if err := json.Unmarshal(body, &fixed); err != nil {
		t.Fatalf("decode lint fix: %v", err)
	}
	if fixed.CorpusRevision == 0 {
		t.Fatalf("lint fix body = %+v, want corpus revision", fixed)
	}
}

func TestMaintenanceAPICoverage(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nsidecar_auto_update: false\nai_enabled: true\nai_provider: fake\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	if _, err := ts.handler.repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: testADRID, Status: "accepted", Date: "2026-01-01"},
		Title:       "Maintenance decision",
		Body:        "## Context\n\nBody.\n",
	}); err != nil {
		t.Fatalf("create ADR: %v", err)
	}

	resp, body := doJSON(t, http.MethodGet, ts.srv.URL+"/api/maintenance/status", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("maintenance status = %d, body = %s", resp.StatusCode, body)
	}
	var status api.MaintenanceStatusBody
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode maintenance status: %v", err)
	}
	if len(status.Scopes) != 3 {
		t.Fatalf("scopes = %+v, want cache/orphans/chat-state", status.Scopes)
	}

	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/cleanup", api.CleanupRequestBody{Scopes: []string{"cache"}, DryRun: true}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dry-run cleanup = %d, body = %s", resp.StatusCode, body)
	}
	resp, _ = doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/cleanup", api.CleanupRequestBody{Scopes: []string{"cache"}}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("unconfirmed cleanup = %d, want 409", resp.StatusCode)
	}
	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/cleanup", api.CleanupRequestBody{Scopes: []string{"cache"}, Confirm: true}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirmed cleanup = %d, body = %s", resp.StatusCode, body)
	}

	if resp, _ := doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/recalculate-sidecars?mode=bogus", nil, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bogus mode status = %d, want 422", resp.StatusCode)
	}
	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/recalculate-sidecars?mode=all", nil, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("recalculate status = %d, body = %s", resp.StatusCode, body)
	}
	var accepted api.RecalculateSidecarsBody
	if err := json.Unmarshal(body, &accepted); err != nil {
		t.Fatalf("decode recalculate: %v", err)
	}
	if accepted.JobID == "" || accepted.StatusURL == "" {
		t.Fatalf("recalculate response = %+v", accepted)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, body = doJSON(t, http.MethodGet, ts.srv.URL+accepted.StatusURL, nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("job status = %d, body = %s", resp.StatusCode, body)
		}
		var job api.SidecarRecalculationJobBody
		if err := json.Unmarshal(body, &job); err != nil {
			t.Fatalf("decode job: %v", err)
		}
		if job.State == "succeeded" {
			if job.Result == nil || job.Result.Embeddings != 1 || job.Result.Summaries != 1 {
				t.Fatalf("job result = %+v, want one embedding and summary", job.Result)
			}
			break
		}
		if job.State == "failed" {
			t.Fatalf("recalculate job failed: %+v", job.Error)
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for recalculate job")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.srv.URL+"/api/maintenance/recalculate-sidecars/missing", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing job status = %d, want 404", resp.StatusCode)
	}

	// Missing-mode update succeeds without clearing the cache.
	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/maintenance/recalculate-sidecars?mode=missing", nil, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("missing recalculate status = %d, body = %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &accepted); err != nil {
		t.Fatalf("decode missing recalculate: %v", err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		resp, body = doJSON(t, http.MethodGet, ts.srv.URL+accepted.StatusURL, nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("missing job status = %d, body = %s", resp.StatusCode, body)
		}
		var job api.SidecarRecalculationJobBody
		if err := json.Unmarshal(body, &job); err != nil {
			t.Fatalf("decode missing job: %v", err)
		}
		if job.State == "succeeded" || job.State == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for missing-sidecar job")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Manual updates are refused while automatic updates are enabled.
	auto := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	if resp, _ := doJSON(t, http.MethodPost, auto.srv.URL+"/api/maintenance/recalculate-sidecars", nil, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("auto-update recalculate status = %d, want 409", resp.StatusCode)
	}
}

func TestChatHistoryAndChatFallbacks(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	if _, err := ts.handler.repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: testADRID, Status: "accepted", Date: "2026-01-01"},
		Title:       "Chat decision",
		Body:        "## Context\n\nBody.\n",
	}); err != nil {
		t.Fatalf("create ADR: %v", err)
	}

	resp, body := doJSON(t, http.MethodGet, ts.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history status = %d, body = %s", resp.StatusCode, body)
	}
	if strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("initial history = %s, want []", body)
	}

	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/ai/chat", map[string]any{"message": "Say hello", "stream": false}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat JSON status = %d, body = %s", resp.StatusCode, body)
	}
	var events []map[string]any
	if err := json.Unmarshal(body, &events); err != nil || len(events) == 0 {
		t.Fatalf("chat events = %s (err %v)", body, err)
	}

	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/ai/chat", map[string]any{"message": "Say hello again"}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "event:") {
		t.Fatalf("chat SSE status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, http.MethodGet, ts.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Say hello") {
		t.Fatalf("history after chat = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, http.MethodPost, ts.srv.URL+"/api/ai/chat", map[string]any{"message": "", "stream": false}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty chat status = %d, body = %s", resp.StatusCode, body)
	}

	// Invalid JSON body and unavailable AI responses.
	request, err := http.NewRequest(http.MethodPost, ts.srv.URL+"/api/ai/chat", strings.NewReader("{bad"))
	if err != nil {
		t.Fatal(err)
	}
	rawResp, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d, want 400", rawResp.StatusCode)
	}

	noAI := newAITestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if resp, body := doJSON(t, http.MethodPost, noAI.srv.URL+"/api/ai/chat", map[string]any{"message": "hello", "stream": false}, nil); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unavailable JSON chat status = %d, body = %s", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodPost, noAI.srv.URL+"/api/ai/chat", map[string]any{"message": "hello"}, nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "unavailable") {
		t.Fatalf("unavailable SSE chat status = %d, body = %s", resp.StatusCode, body)
	}

	// Clear history after chatting.
	resp, body = doJSON(t, http.MethodDelete, ts.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear history status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, ts.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("history after clear = %d, body = %s", resp.StatusCode, body)
	}
}

func TestResolvingRagSearchAndSummaryAdapters(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	if _, err := ts.handler.repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: testADRID, Status: "accepted", Date: "2026-01-01"},
		Title:       "Searchable decision",
		Body:        "## Context\n\nUse SQLite.\n",
	}); err != nil {
		t.Fatalf("create ADR: %v", err)
	}
	hits, err := (&resolvingRagSearch{handler: ts.handler}).Search(context.Background(), "sqlite", nil)
	if err != nil {
		t.Fatalf("resolvingRagSearch.Search: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("resolvingRagSearch returned no hits")
	}
	summaries, err := (&resolvingAdrSummaries{handler: ts.handler}).Summarize(context.Background())
	if err != nil {
		t.Fatalf("resolvingAdrSummaries.Summarize: %v", err)
	}
	if len(summaries) == 0 {
		t.Fatal("resolvingAdrSummaries returned no summaries")
	}
}

func TestRunContextFromBodyMergesLegacyFields(t *testing.T) {
	if runContextFromBody(chatRequestBody{}) != nil {
		t.Fatal("empty body should not produce run context")
	}
	legacy := runContextFromBody(chatRequestBody{Mode: "read", DirtyAdrID: "adr-1"})
	if legacy == nil || legacy.Mode != "read" || legacy.DirtyAdrID != "adr-1" {
		t.Fatalf("legacy context = %+v", legacy)
	}
	structured := runContextFromBody(chatRequestBody{Context: &chatRequestContext{Mode: "edit", AdrID: "adr-2"}, Mode: "read"})
	if structured == nil || structured.Mode != "edit" || structured.AdrID != "adr-2" {
		t.Fatalf("structured context = %+v", structured)
	}
	if got := runContextFromBody(chatRequestBody{Context: &chatRequestContext{}}); got == nil {
		t.Fatal("context object should produce run context")
	}
}
