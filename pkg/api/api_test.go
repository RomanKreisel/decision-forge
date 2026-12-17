package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/config"
)

type stubHandler struct{}

func (stubHandler) GetHealth(context.Context) (*HealthOutput, error) {
	return &HealthOutput{Body: HealthBody{Status: "healthy"}}, nil
}

func (stubHandler) ListAdrs(context.Context, *ListAdrsInput) (*ListAdrsOutput, error) {
	return &ListAdrsOutput{Body: ListAdrsBody{Items: []ADRListItem{}}}, nil
}

func (stubHandler) Chat(w http.ResponseWriter, r *http.Request) {}

func (stubHandler) GetChatHistory(context.Context, *GetChatHistoryInput) (*GetChatHistoryOutput, error) {
	return &GetChatHistoryOutput{Body: []ChatTurnBody{}}, nil
}

func (stubHandler) ClearChatHistory(context.Context, *ClearChatHistoryInput) (*ClearChatHistoryOutput, error) {
	return &ClearChatHistoryOutput{Body: ClearBody{Cleared: true}}, nil
}

func (stubHandler) ChatDecision(context.Context, *ChatDecisionInput) (*ChatDecisionOutput, error) {
	return &ChatDecisionOutput{}, nil
}

func (stubHandler) ChatAnswer(context.Context, *ChatAnswerInput) (*ChatAnswerOutput, error) {
	return &ChatAnswerOutput{}, nil
}

func (stubHandler) SearchADRs(context.Context, *SearchADRsInput) (*SearchADRsOutput, error) {
	return &SearchADRsOutput{Body: SearchADRsBody{Hits: []SearchHitBody{}}}, nil
}

func (stubHandler) ListChanges(context.Context, *ListChangesInput) (*ListChangesOutput, error) {
	return &ListChangesOutput{Body: ListChangesBody{Groups: []ChangeGroupBody{}}}, nil
}

func (stubHandler) GetChange(context.Context, *GetChangeInput) (*GetChangeOutput, error) {
	return &GetChangeOutput{}, nil
}

func (stubHandler) KeepChange(context.Context, *ChangeActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) RevertChange(context.Context, *ChangeActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) KeepChangeBlock(context.Context, *ChangeBlockActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) RevertChangeBlock(context.Context, *ChangeBlockActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) KeepChangeGroup(context.Context, *ChangeGroupActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) RevertChangeGroup(context.Context, *ChangeGroupActionInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}
func (stubHandler) KeepAllChanges(context.Context, *ListChangesInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}
func (stubHandler) RevertAllChanges(context.Context, *ListChangesInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) RestoreChange(context.Context, *RestoreChangeInput) (*ChangeActionOutput, error) {
	return &ChangeActionOutput{}, nil
}

func (stubHandler) GetUIState(context.Context, *GetUIStateInput) (*GetUIStateOutput, error) {
	return &GetUIStateOutput{}, nil
}

func (stubHandler) PatchUIState(context.Context, *PatchUIStateInput) (*PatchUIStateOutput, error) {
	return &PatchUIStateOutput{}, nil
}

func (stubHandler) LintAdrs(context.Context, *LintAdrsInput) (*LintAdrsOutput, error) {
	return &LintAdrsOutput{Body: LintReportBody{Files: []LintFileBody{}}}, nil
}

func (stubHandler) FixLint(context.Context, *FixLintInput) (*FixLintOutput, error) {
	return &FixLintOutput{Body: FixLintBody{Remaining: []LintFileBody{}}}, nil
}

func (stubHandler) GetChangeDiff(context.Context, *ChangeActionInput) (*GetChangeDiffOutput, error) {
	return &GetChangeDiffOutput{Body: []ChangeFileBody{}}, nil
}

func (stubHandler) GetMaintenanceStatus(context.Context, *MaintenanceStatusInput) (*MaintenanceStatusOutput, error) {
	return &MaintenanceStatusOutput{}, nil
}

func (stubHandler) Cleanup(context.Context, *CleanupInput) (*CleanupOutput, error) {
	return &CleanupOutput{}, nil
}

func (stubHandler) RecalculateSidecars(context.Context, *RecalculateSidecarsInput) (*RecalculateSidecarsOutput, error) {
	return &RecalculateSidecarsOutput{}, nil
}

func (stubHandler) GetRecalculateSidecarsJob(context.Context, *RecalculateSidecarsJobInput) (*GetRecalculateSidecarsJobOutput, error) {
	return &GetRecalculateSidecarsJobOutput{}, nil
}

func (stubHandler) GetExportCatalog(context.Context, *ExportCatalogInput) (*ExportCatalogOutput, error) {
	return &ExportCatalogOutput{Body: ExportCatalogBody{Items: []ExportCatalogItem{}, Edges: []ExportCatalogEdge{}}}, nil
}

func (stubHandler) PlanExport(context.Context, *PlanExportInput) (*PlanExportOutput, error) {
	return &PlanExportOutput{Body: ExportPlanBody{Items: []ExportPlanItem{}, Warnings: []ExportWarningBody{}}}, nil
}

func (stubHandler) ExportSite(context.Context, *ExportSiteInput) (*ExportSiteOutput, error) {
	return &ExportSiteOutput{Body: ExportSiteBody{JobID: "job", StatusURL: "/api/export/jobs/job"}}, nil
}

func (stubHandler) GetExportJob(context.Context, *ExportJobInput) (*GetExportJobOutput, error) {
	return &GetExportJobOutput{}, nil
}

func (stubHandler) DownloadExportJob(context.Context, *ExportJobInput) (*huma.StreamResponse, error) {
	return nil, nil
}

func (stubHandler) PrintExportJob(context.Context, *ExportJobInput) (*huma.StreamResponse, error) {
	return nil, nil
}

func (stubHandler) CancelExportJob(context.Context, *ExportJobInput) (*CancelExportJobOutput, error) {
	return &CancelExportJobOutput{}, nil
}

func (stubHandler) CreateAdr(context.Context, *CreateAdrInput) (*CreateAdrOutput, error) {
	return nil, nil
}

func (stubHandler) ValidateAdr(context.Context, *ValidateAdrInput) (*ValidateAdrOutput, error) {
	return &ValidateAdrOutput{}, nil
}

func (stubHandler) SuggestAdrLabels(context.Context, *LabelSuggestionInput) (*LabelSuggestionOutput, error) {
	return &LabelSuggestionOutput{}, nil
}

func (stubHandler) GetAdr(context.Context, *GetAdrInput) (*GetAdrOutput, error) {
	return nil, nil
}

func (stubHandler) GetAdrPreview(context.Context, *GetAdrPreviewInput) (*GetAdrPreviewOutput, error) {
	return nil, nil
}

func (stubHandler) UpdateAdr(context.Context, *UpdateAdrInput) (*UpdateAdrOutput, error) {
	return nil, nil
}

func (stubHandler) DeleteAdr(context.Context, *DeleteAdrInput) (*DeleteAdrOutput, error) {
	return nil, nil
}

func (stubHandler) ValidateAdrEdit(context.Context, *ValidateAdrEditInput) (*ValidateAdrOutput, error) {
	return &ValidateAdrOutput{}, nil
}

func (stubHandler) ListAdrAttachments(context.Context, *ListAdrAttachmentsInput) (*ListAdrAttachmentsOutput, error) {
	return &ListAdrAttachmentsOutput{Body: []AttachmentBody{}}, nil
}
func (stubHandler) ReplaceAdrAttachment(context.Context, *ReplaceAdrAttachmentInput) (*ReplaceAdrAttachmentOutput, error) {
	return nil, nil
}
func (stubHandler) RenameAdrAttachment(context.Context, *RenameAdrAttachmentInput) (*RenameAdrAttachmentOutput, error) {
	return nil, nil
}
func (stubHandler) DeleteAdrAttachment(context.Context, *DeleteAdrAttachmentInput) (*DeleteAdrAttachmentOutput, error) {
	return nil, nil
}

func (stubHandler) UploadAdrAttachment(context.Context, *UploadAdrAttachmentInput) (*UploadAdrAttachmentOutput, error) {
	return nil, nil
}

func (stubHandler) GetAdrAttachment(context.Context, *GetAdrAttachmentInput) (*huma.StreamResponse, error) {
	return nil, nil
}

func (stubHandler) GetAdrTemplate(context.Context, *GetAdrTemplateInput) (*GetAdrTemplateOutput, error) {
	return nil, nil
}

func (stubHandler) UpdateAdrTemplate(context.Context, *UpdateAdrTemplateInput) (*UpdateAdrTemplateOutput, error) {
	return nil, nil
}

func (stubHandler) ValidateAdrTemplate(context.Context, *ValidateAdrTemplateInput) (*ValidateAdrTemplateOutput, error) {
	return &ValidateAdrTemplateOutput{}, nil
}

func (stubHandler) ResetAdrTemplate(context.Context, *ResetAdrTemplateInput) (*ResetAdrTemplateOutput, error) {
	return nil, nil
}

func (stubHandler) GetConfig(context.Context, *GetConfigInput) (*GetConfigOutput, error) {
	return nil, nil
}

func (stubHandler) UpdateConfig(context.Context, *UpdateConfigInput) (*UpdateConfigOutput, error) {
	return nil, nil
}

func (stubHandler) ListAIModels(context.Context, *ListAIModelsInput) (*ListAIModelsOutput, error) {
	return &ListAIModelsOutput{Body: []AIModelBody{}}, nil
}

func (stubHandler) TestAIProvider(context.Context, *AITestInput) (*AITestOutput, error) {
	return &AITestOutput{Body: AITestResultBody{OK: true}}, nil
}

func (stubHandler) GetAIKeyStatus(context.Context, *GetAIKeyStatusInput) (*GetAIKeyStatusOutput, error) {
	return nil, nil
}

func (stubHandler) SetAIKey(context.Context, *SetAIKeyInput) (*SetAIKeyOutput, error) {
	return nil, nil
}

func (stubHandler) DeleteAIKey(context.Context, *DeleteAIKeyInput) (*DeleteAIKeyOutput, error) {
	return nil, nil
}

func newTestServer(t *testing.T) (*httptest.Server, []byte) {
	t.Helper()
	router, spec, err := NewRouter(stubHandler{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, spec
}

func get(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return resp, body
}

func TestNewRouter_Health(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, body := get(t, srv.URL+"/api/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var health HealthBody
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if health.Status != "healthy" {
		t.Errorf("status = %q, want healthy", health.Status)
	}
}

func TestNewRouter_SingleSpecPaths(t *testing.T) {
	srv, spec := newTestServer(t)
	resp, served := get(t, srv.URL+"/api/openapi.json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if string(served) != string(spec) {
		t.Error("served spec differs from the spec returned by NewRouter")
	}

	var doc struct {
		Paths      map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(served, &doc); err != nil {
		t.Fatalf("decode spec: %v", err)
	}
	want := []string{
		"/api/health",
		"/api/adrs",
		"/api/adrs/validate",
		"/api/adrs/{adrUuid}",
		"/api/adrs/{adrUuid}/validate",
		"/api/adr-template",
		"/api/adr-template/validate",
		"/api/adr-template/reset",
		"/api/config",
		"/api/ai/models",
		"/api/config/ai-key",
		"/api/ai/chat/history",
		"/api/ai/chat/decision",
		"/api/ai/changes",
		"/api/ai/changes/{changeId}",
		"/api/ai/changes/{changeId}/diff",
		"/api/ai/changes/{changeId}/keep",
		"/api/ai/changes/{changeId}/revert",
		"/api/ai/changes/{changeId}/blocks/{blockId}/keep",
		"/api/ai/changes/{changeId}/blocks/{blockId}/revert",
		"/api/ai/changes/{changeId}/restore",
		"/api/ai/changes/groups/{groupId}/keep",
		"/api/ai/changes/groups/{groupId}/revert",
		"/api/ai/search",
		"/api/ui-state",
		"/api/export/catalog",
		"/api/export/plan",
		"/api/export/site",
		"/api/export/jobs/{jobId}",
		"/api/export/jobs/{jobId}/download",
	}
	for _, path := range want {
		if _, ok := doc.Paths[path]; !ok {
			t.Errorf("spec is missing path %q", path)
		}
	}
	for path := range doc.Paths {
		if strings.Contains(path, "orgs") || strings.Contains(path, "20260730") || strings.Contains(path, "20260617") {
			t.Errorf("spec still contains org/versioned path %q", path)
		}
	}

	adrBody, ok := doc.Components.Schemas["ADRBody"]
	if !ok {
		t.Fatal("spec is missing the ADRBody schema")
	}
	for _, required := range adrBody.Required {
		if required == "supersededBy" || required == "notes" {
			t.Errorf("ADRBody.%s must be optional for API clients", required)
		}
	}
}

// TestConfigAIProviderEnumMatchesConfig keeps the response enum tag in sync with
// the single allowed-value list in pkg/config. The update body deliberately has
// no enum: an empty provider is a valid, meaningful state and must reach the
// handler instead of being rejected by schema validation.
func TestConfigAIProviderEnumMatchesConfig(t *testing.T) {
	want := strings.Join(config.AIProviders, ",")
	response := reflect.TypeOf(ConfigBody{})
	provider, ok := response.FieldByName("AIProvider")
	if !ok {
		t.Fatal("ConfigBody has no AIProvider field")
	}
	if got := provider.Tag.Get("enum"); got != want {
		t.Errorf("ConfigBody.AIProvider enum = %q, want %q", got, want)
	}
	plan, ok := response.FieldByName("AIOpencodePlan")
	if !ok {
		t.Fatal("ConfigBody has no AIOpencodePlan field")
	}
	if got := plan.Tag.Get("enum"); got != "go,payg" {
		t.Errorf("ConfigBody.AIOpencodePlan enum = %q, want go,payg", got)
	}

	update := reflect.TypeOf(UpdateConfigBody{})
	for _, name := range []string{"AIProvider", "AIOpencodePlan"} {
		field, ok := update.FieldByName(name)
		if !ok {
			t.Fatalf("UpdateConfigBody has no %s field", name)
		}
		if got := field.Tag.Get("enum"); got != "" {
			t.Errorf("UpdateConfigBody.%s enum = %q, want optional (no enum)", name, got)
		}
	}
}

func TestNewRouter_RemovedPathsReturn404(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, path := range []string{
		"/api/20260617/health",
		"/api/20260730/orgs",
		"/api/20260730/orgs/abc/adrs",
		"/api/openapi/latest.json",
		"/api/ai/proposals/abc",
		"/api/ai/proposals/abc/apply",
	} {
		resp, _ := get(t, srv.URL+path)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, resp.StatusCode)
		}
	}
}

// TestNewRouter_RetiredSearchEndpointGone pins the retirement of the
// semantic-search HTTP endpoint; chat-side retrieval replaces it.
func TestNewRouter_RetiredSearchEndpointGone(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := http.Post(srv.URL+"/api/adrs/search", "application/json", strings.NewReader(`{"query":"x"}`))
	if err != nil {
		t.Fatalf("POST /api/adrs/search: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST /api/adrs/search: status = %d, want 404/405 (endpoint retired)", resp.StatusCode)
	}
}

// TestDocsPageReferencesServedSpec guards the contract between the embedded
// Swagger page and the router: every spec URL the page loads must be served by
// NewRouter, so a route rename cannot leave /docs pointing at a dead path.
func TestDocsPageReferencesServedSpec(t *testing.T) {
	router, _, err := NewRouter(stubHandler{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	page := string(swaggerHTML)
	// The bootstrap moved to an external file so the strict CSP allows it;
	// both documents together form the page's contract.
	bundle := page + string(swaggerInitJS)
	if !strings.Contains(page, "/swagger-init.js") {
		t.Errorf("docs page does not load the external Swagger bootstrap")
	}
	if !strings.Contains(bundle, "/api/openapi.json") {
		t.Errorf("docs page does not reference the active spec /api/openapi.json")
	}

	specURLs := regexp.MustCompile(`/api/[A-Za-z0-9._/-]*\.json`).FindAllString(bundle, -1)
	if len(specURLs) == 0 {
		t.Fatal("docs page does not reference any OpenAPI spec")
	}
	for _, specURL := range specURLs {
		resp, _ := get(t, srv.URL+specURL)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("docs page references %s, status = %d, want 200", specURL, resp.StatusCode)
		}
	}
}

func TestSwaggerAssetsAreEmbedded(t *testing.T) {
	tests := []struct {
		name      string
		handler   http.Handler
		contains  string
		minLength int
	}{
		{"docs", DocsHandler(), "<html", 200},
		{"bundle", SwaggerBundleHandler(), "", 1000},
		{"css", SwaggerCSSHandler(), "", 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			resp, body := get(t, srv.URL)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			if len(body) < tt.minLength {
				t.Errorf("%d bytes, want at least %d (asset is not embedded)", len(body), tt.minLength)
			}
			if tt.contains != "" && !strings.Contains(string(body), tt.contains) {
				t.Errorf("body does not contain %q", tt.contains)
			}
		})
	}
}
