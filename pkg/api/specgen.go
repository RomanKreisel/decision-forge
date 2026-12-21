//go:build ignore

// Command specgen writes the generated OpenAPI document to disk as
// dist/openapi.json. It is invoked via `go generate ./pkg/...` from the repo
// root; the written spec is the input for the Angular client codegen step
// (`npm run openapi:gen` in apps/web-ui).
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

type noopHandler struct{}

func (noopHandler) GetHealth(context.Context) (*api.HealthOutput, error) { return nil, nil }

func (noopHandler) ListAdrs(context.Context, *api.ListAdrsInput) (*api.ListAdrsOutput, error) {
	return nil, nil
}
func (noopHandler) SuggestAdrLabels(context.Context, *api.LabelSuggestionInput) (*api.LabelSuggestionOutput, error) {
	return &api.LabelSuggestionOutput{}, nil
}

func (noopHandler) Chat(w http.ResponseWriter, r *http.Request) {}
func (noopHandler) GetChatHistory(context.Context, *api.GetChatHistoryInput) (*api.GetChatHistoryOutput, error) {
	return nil, nil
}
func (noopHandler) ClearChatHistory(context.Context, *api.ClearChatHistoryInput) (*api.ClearChatHistoryOutput, error) {
	return nil, nil
}
func (noopHandler) ChatDecision(context.Context, *api.ChatDecisionInput) (*api.ChatDecisionOutput, error) {
	return nil, nil
}
func (noopHandler) ChatAnswer(context.Context, *api.ChatAnswerInput) (*api.ChatAnswerOutput, error) {
	return nil, nil
}
func (noopHandler) SearchADRs(context.Context, *api.SearchADRsInput) (*api.SearchADRsOutput, error) {
	return nil, nil
}
func (noopHandler) LintAdrs(context.Context, *api.LintAdrsInput) (*api.LintAdrsOutput, error) {
	return nil, nil
}
func (noopHandler) FixLint(context.Context, *api.FixLintInput) (*api.FixLintOutput, error) {
	return nil, nil
}
func (noopHandler) ListChanges(context.Context, *api.ListChangesInput) (*api.ListChangesOutput, error) {
	return nil, nil
}
func (noopHandler) GetChange(context.Context, *api.GetChangeInput) (*api.GetChangeOutput, error) {
	return nil, nil
}
func (noopHandler) GetChangeDiff(context.Context, *api.ChangeActionInput) (*api.GetChangeDiffOutput, error) {
	return nil, nil
}
func (noopHandler) KeepChange(context.Context, *api.ChangeActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) RevertChange(context.Context, *api.ChangeActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) KeepChangeBlock(context.Context, *api.ChangeBlockActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) RevertChangeBlock(context.Context, *api.ChangeBlockActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) KeepChangeGroup(context.Context, *api.ChangeGroupActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) RevertChangeGroup(context.Context, *api.ChangeGroupActionInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) KeepAllChanges(context.Context, *api.ListChangesInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) RevertAllChanges(context.Context, *api.ListChangesInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) RestoreChange(context.Context, *api.RestoreChangeInput) (*api.ChangeActionOutput, error) {
	return nil, nil
}
func (noopHandler) GetUIState(context.Context, *api.GetUIStateInput) (*api.GetUIStateOutput, error) {
	return nil, nil
}
func (noopHandler) PatchUIState(context.Context, *api.PatchUIStateInput) (*api.PatchUIStateOutput, error) {
	return nil, nil
}
func (noopHandler) CreateAdr(context.Context, *api.CreateAdrInput) (*api.CreateAdrOutput, error) {
	return nil, nil
}
func (noopHandler) ValidateAdr(context.Context, *api.ValidateAdrInput) (*api.ValidateAdrOutput, error) {
	return nil, nil
}
func (noopHandler) GetAdr(context.Context, *api.GetAdrInput) (*api.GetAdrOutput, error) {
	return nil, nil
}
func (noopHandler) GetAdrPreview(context.Context, *api.GetAdrPreviewInput) (*api.GetAdrPreviewOutput, error) {
	return nil, nil
}
func (noopHandler) UpdateAdr(context.Context, *api.UpdateAdrInput) (*api.UpdateAdrOutput, error) {
	return nil, nil
}
func (noopHandler) DeleteAdr(context.Context, *api.DeleteAdrInput) (*api.DeleteAdrOutput, error) {
	return nil, nil
}
func (noopHandler) ValidateAdrEdit(context.Context, *api.ValidateAdrEditInput) (*api.ValidateAdrOutput, error) {
	return nil, nil
}
func (noopHandler) ListAdrAttachments(context.Context, *api.ListAdrAttachmentsInput) (*api.ListAdrAttachmentsOutput, error) {
	return nil, nil
}
func (noopHandler) UploadAdrAttachment(context.Context, *api.UploadAdrAttachmentInput) (*api.UploadAdrAttachmentOutput, error) {
	return nil, nil
}
func (noopHandler) GetAdrAttachment(context.Context, *api.GetAdrAttachmentInput) (*huma.StreamResponse, error) {
	return nil, nil
}
func (noopHandler) ReplaceAdrAttachment(context.Context, *api.ReplaceAdrAttachmentInput) (*api.ReplaceAdrAttachmentOutput, error) {
	return nil, nil
}
func (noopHandler) RenameAdrAttachment(context.Context, *api.RenameAdrAttachmentInput) (*api.RenameAdrAttachmentOutput, error) {
	return nil, nil
}
func (noopHandler) DeleteAdrAttachment(context.Context, *api.DeleteAdrAttachmentInput) (*api.DeleteAdrAttachmentOutput, error) {
	return nil, nil
}
func (noopHandler) GetAdrTemplate(context.Context, *api.GetAdrTemplateInput) (*api.GetAdrTemplateOutput, error) {
	return nil, nil
}
func (noopHandler) UpdateAdrTemplate(context.Context, *api.UpdateAdrTemplateInput) (*api.UpdateAdrTemplateOutput, error) {
	return nil, nil
}
func (noopHandler) ValidateAdrTemplate(context.Context, *api.ValidateAdrTemplateInput) (*api.ValidateAdrTemplateOutput, error) {
	return nil, nil
}
func (noopHandler) ResetAdrTemplate(context.Context, *api.ResetAdrTemplateInput) (*api.ResetAdrTemplateOutput, error) {
	return nil, nil
}
func (noopHandler) GetConfig(context.Context, *api.GetConfigInput) (*api.GetConfigOutput, error) {
	return nil, nil
}
func (noopHandler) UpdateConfig(context.Context, *api.UpdateConfigInput) (*api.UpdateConfigOutput, error) {
	return nil, nil
}
func (noopHandler) ListAIModels(context.Context, *api.ListAIModelsInput) (*api.ListAIModelsOutput, error) {
	return nil, nil
}
func (noopHandler) TestAIProvider(context.Context, *api.AITestInput) (*api.AITestOutput, error) {
	return nil, nil
}
func (noopHandler) GetAIKeyStatus(context.Context, *api.GetAIKeyStatusInput) (*api.GetAIKeyStatusOutput, error) {
	return nil, nil
}
func (noopHandler) SetAIKey(context.Context, *api.SetAIKeyInput) (*api.SetAIKeyOutput, error) {
	return nil, nil
}
func (noopHandler) DeleteAIKey(context.Context, *api.DeleteAIKeyInput) (*api.DeleteAIKeyOutput, error) {
	return nil, nil
}
func (noopHandler) GetWebSearchKeyStatus(context.Context, *api.GetWebSearchKeyStatusInput) (*api.GetWebSearchKeyStatusOutput, error) {
	return nil, nil
}
func (noopHandler) SetWebSearchKey(context.Context, *api.SetWebSearchKeyInput) (*api.SetWebSearchKeyOutput, error) {
	return nil, nil
}
func (noopHandler) DeleteWebSearchKey(context.Context, *api.DeleteWebSearchKeyInput) (*api.DeleteWebSearchKeyOutput, error) {
	return nil, nil
}

func (noopHandler) GetMaintenanceStatus(context.Context, *api.MaintenanceStatusInput) (*api.MaintenanceStatusOutput, error) {
	return nil, nil
}
func (noopHandler) Cleanup(context.Context, *api.CleanupInput) (*api.CleanupOutput, error) {
	return nil, nil
}
func (noopHandler) RecalculateSidecars(context.Context, *api.RecalculateSidecarsInput) (*api.RecalculateSidecarsOutput, error) {
	return nil, nil
}
func (noopHandler) GetRecalculateSidecarsJob(context.Context, *api.RecalculateSidecarsJobInput) (*api.GetRecalculateSidecarsJobOutput, error) {
	return nil, nil
}
func (noopHandler) GetExportCatalog(context.Context, *api.ExportCatalogInput) (*api.ExportCatalogOutput, error) {
	return nil, nil
}
func (noopHandler) PlanExport(context.Context, *api.PlanExportInput) (*api.PlanExportOutput, error) {
	return nil, nil
}
func (noopHandler) ExportSite(context.Context, *api.ExportSiteInput) (*api.ExportSiteOutput, error) {
	return nil, nil
}
func (noopHandler) GetExportJob(context.Context, *api.ExportJobInput) (*api.GetExportJobOutput, error) {
	return nil, nil
}
func (noopHandler) DownloadExportJob(context.Context, *api.ExportJobInput) (*huma.StreamResponse, error) {
	return nil, nil
}
func (noopHandler) PrintExportJob(context.Context, *api.ExportJobInput) (*huma.StreamResponse, error) {
	return nil, nil
}
func (noopHandler) CancelExportJob(context.Context, *api.ExportJobInput) (*api.CancelExportJobOutput, error) {
	return nil, nil
}

func main() {
	out := flag.String("out", "dist", "output directory for the generated spec")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "specgen: %v\n", err)
		os.Exit(1)
	}

	_, spec, err := api.NewRouterWithLifecycle(noopHandler{}, api.NewSessionManager(), false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "specgen: generate spec: %v\n", err)
		os.Exit(1)
	}

	path := filepath.Join(*out, "openapi.json")
	changed, err := fsutil.WriteFileIfChanged(path, spec, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "specgen: write %s: %v\n", path, err)
		os.Exit(1)
	}
	if !changed {
		fmt.Fprintf(os.Stderr, "specgen: unchanged %s\n", path)
		return
	}
	fmt.Fprintf(os.Stderr, "specgen: wrote %s (%d bytes)\n", path, len(spec))
}
