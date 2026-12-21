package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// registerRoutes registers the huma operations and the raw chat handler on
// the shared mux. The raw chat handler bypasses huma because the SSE response
// streams (documented generated-client exception of the SSE ADR); it lives on
// the same mux, so it runs inside the same middleware chain as everything
// else.
func registerRoutes(api huma.API, mux *http.ServeMux, handler Handler) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/api/health",
		Summary:     "Health check",
		Security:    []map[string][]string{},
	}, func(ctx context.Context, input *struct{}) (*HealthOutput, error) {
		return handler.GetHealth(ctx)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-adrs",
		Method:      http.MethodGet,
		Path:        "/api/adrs",
		Summary:     "List ADRs",
	}, handler.ListAdrs)

	huma.Register(api, huma.Operation{
		OperationID: "create-adr",
		Method:      http.MethodPost,
		Path:        "/api/adrs",
		Summary:     "Create a new ADR",
		Errors:      []int{400, 409, 503},
	}, handler.CreateAdr)

	huma.Register(api, huma.Operation{
		OperationID: "validate-adr",
		Method:      http.MethodPost,
		Path:        "/api/adrs/validate",
		Summary:     "Validate an ADR draft",
	}, handler.ValidateAdr)

	huma.Register(api, huma.Operation{
		OperationID: "suggest-adr-labels",
		Method:      http.MethodPost,
		Path:        "/api/adrs/labels/suggest",
		Summary:     "Suggest project labels for an ADR draft",
	}, handler.SuggestAdrLabels)

	huma.Register(api, huma.Operation{
		OperationID: "get-adr",
		Method:      http.MethodGet,
		Path:        "/api/adrs/{adrUuid}",
		Summary:     "Get an ADR by UUID",
	}, handler.GetAdr)

	huma.Register(api, huma.Operation{
		OperationID: "get-adr-preview",
		Method:      http.MethodGet,
		Path:        "/api/adrs/{adrUuid}/preview",
		Summary:     "Get a short AI preview of an ADR",
		Errors:      []int{404, 503},
	}, handler.GetAdrPreview)

	huma.Register(api, huma.Operation{
		OperationID: "update-adr",
		Method:      http.MethodPut,
		Path:        "/api/adrs/{adrUuid}",
		Summary:     "Update an ADR",
		Errors:      []int{400, 409, 412, 428, 503},
	}, handler.UpdateAdr)

	huma.Register(api, huma.Operation{
		OperationID: "delete-adr",
		Method:      http.MethodDelete,
		Path:        "/api/adrs/{adrUuid}",
		Summary:     "Delete an ADR",
		Errors:      []int{409, 412, 428, 503},
	}, handler.DeleteAdr)

	huma.Register(api, huma.Operation{
		OperationID: "validate-adr-edit",
		Method:      http.MethodPost,
		Path:        "/api/adrs/{adrUuid}/validate",
		Summary:     "Validate an existing ADR draft",
	}, handler.ValidateAdrEdit)

	huma.Register(api, huma.Operation{
		OperationID: "list-adr-attachments",
		Method:      http.MethodGet,
		Path:        "/api/adrs/{adrUuid}/attachments",
		Summary:     "List an ADR's attachments",
	}, handler.ListAdrAttachments)

	huma.Register(api, huma.Operation{
		OperationID:  "upload-adr-attachment",
		Method:       http.MethodPost,
		Path:         "/api/adrs/{adrUuid}/attachments",
		Summary:      "Upload an ADR attachment",
		MaxBodyBytes: 64 << 20,
	}, handler.UploadAdrAttachment)

	huma.Register(api, huma.Operation{
		OperationID: "get-adr-attachment",
		Method:      http.MethodGet,
		Path:        "/api/adrs/{adrUuid}/attachments/{filename}",
		Summary:     "Fetch an ADR attachment",
	}, handler.GetAdrAttachment)

	huma.Register(api, huma.Operation{
		OperationID:  "replace-adr-attachment",
		Method:       http.MethodPut,
		Path:         "/api/adrs/{adrUuid}/attachments/{filename}",
		Summary:      "Replace an ADR attachment's bytes",
		MaxBodyBytes: 64 << 20,
	}, handler.ReplaceAdrAttachment)

	huma.Register(api, huma.Operation{
		OperationID: "rename-adr-attachment",
		Method:      http.MethodPatch,
		Path:        "/api/adrs/{adrUuid}/attachments/{filename}",
		Summary:     "Rename an ADR attachment",
	}, handler.RenameAdrAttachment)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-adr-attachment",
		Method:        http.MethodDelete,
		Path:          "/api/adrs/{adrUuid}/attachments/{filename}",
		Summary:       "Delete an ADR attachment",
		DefaultStatus: http.StatusNoContent,
	}, handler.DeleteAdrAttachment)

	huma.Register(api, huma.Operation{
		OperationID: "get-adr-template",
		Method:      http.MethodGet,
		Path:        "/api/adr-template",
		Summary:     "Get the ADR template",
	}, handler.GetAdrTemplate)

	huma.Register(api, huma.Operation{
		OperationID: "update-adr-template",
		Method:      http.MethodPut,
		Path:        "/api/adr-template",
		Summary:     "Update the ADR template",
		Errors:      []int{400, 412, 428, 503},
	}, handler.UpdateAdrTemplate)

	huma.Register(api, huma.Operation{
		OperationID: "validate-adr-template",
		Method:      http.MethodPost,
		Path:        "/api/adr-template/validate",
		Summary:     "Validate an ADR template draft",
	}, handler.ValidateAdrTemplate)

	huma.Register(api, huma.Operation{
		OperationID: "reset-adr-template",
		Method:      http.MethodPost,
		Path:        "/api/adr-template/reset",
		Summary:     "Reset the ADR template to the embedded default",
	}, handler.ResetAdrTemplate)

	huma.Register(api, huma.Operation{
		OperationID: "get-config",
		Method:      http.MethodGet,
		Path:        "/api/config",
		Summary:     "Get the project configuration",
	}, handler.GetConfig)

	huma.Register(api, huma.Operation{
		OperationID: "update-config",
		Method:      http.MethodPut,
		Path:        "/api/config",
		Summary:     "Update the project configuration",
		Errors:      []int{400, 409, 412, 428, 503},
	}, handler.UpdateConfig)

	huma.Register(api, huma.Operation{
		OperationID: "list-ai-models",
		Method:      http.MethodGet,
		Path:        "/api/ai/models",
		Summary:     "List role-compatible models from the configured provider",
		Errors:      []int{422, 502},
	}, handler.ListAIModels)

	huma.Register(api, huma.Operation{
		OperationID: "test-ai-provider",
		Method:      http.MethodPost,
		Path:        "/api/ai/test",
		Summary:     "Test the configured provider connection with saved values",
		Errors:      []int{422},
	}, handler.TestAIProvider)

	huma.Register(api, huma.Operation{
		OperationID: "get-ai-key-status",
		Method:      http.MethodGet,
		Path:        "/api/config/ai-key",
		Summary:     "Get the AI provider API-key status",
	}, handler.GetAIKeyStatus)

	huma.Register(api, huma.Operation{
		OperationID: "set-ai-key",
		Method:      http.MethodPut,
		Path:        "/api/config/ai-key",
		Summary:     "Store the AI provider API key",
	}, handler.SetAIKey)

	huma.Register(api, huma.Operation{
		OperationID: "delete-ai-key",
		Method:      http.MethodDelete,
		Path:        "/api/config/ai-key",
		Summary:     "Remove the stored AI provider API key",
	}, handler.DeleteAIKey)

	huma.Register(api, huma.Operation{
		OperationID: "get-web-search-key-status",
		Method:      http.MethodGet,
		Path:        "/api/config/web-search-key",
		Summary:     "Get the web-search provider API-key status",
	}, handler.GetWebSearchKeyStatus)

	huma.Register(api, huma.Operation{
		OperationID: "set-web-search-key",
		Method:      http.MethodPut,
		Path:        "/api/config/web-search-key",
		Summary:     "Store the web-search provider API key",
	}, handler.SetWebSearchKey)

	huma.Register(api, huma.Operation{
		OperationID: "delete-web-search-key",
		Method:      http.MethodDelete,
		Path:        "/api/config/web-search-key",
		Summary:     "Remove the stored web-search provider API key",
	}, handler.DeleteWebSearchKey)

	// ---- AI chat ----
	// POST /api/ai/chat is a raw handler (SSE over POST with a JSON
	// fallback), registered directly on the mux with the same middleware
	// chain — the documented generated-client exception of the SSE ADR.
	mux.Handle("POST /api/ai/chat", http.HandlerFunc(handler.Chat))

	huma.Register(api, huma.Operation{
		OperationID: "get-chat-history",
		Method:      http.MethodGet,
		Path:        "/api/ai/chat/history",
		Summary:     "Get the persisted chat conversation",
	}, handler.GetChatHistory)

	huma.Register(api, huma.Operation{
		OperationID: "clear-chat-history",
		Method:      http.MethodDelete,
		Path:        "/api/ai/chat/history",
		Summary:     "Clear the persisted chat conversation",
	}, handler.ClearChatHistory)

	huma.Register(api, huma.Operation{
		OperationID: "chat-decision",
		Method:      http.MethodPost,
		Path:        "/api/ai/chat/decision",
		Summary:     "Answer a dirty-target question for a live chat run",
		Errors:      []int{400, 404},
	}, handler.ChatDecision)

	huma.Register(api, huma.Operation{
		OperationID: "chat-answer",
		Method:      http.MethodPost,
		Path:        "/api/ai/chat/answer",
		Summary:     "Answer a structured question for a live chat run",
		Errors:      []int{400, 404},
	}, handler.ChatAnswer)

	huma.Register(api, huma.Operation{
		OperationID: "search-ai-adrs",
		Method:      http.MethodGet,
		Path:        "/api/ai/search",
		Summary:     "Semantic ADR search with model rerank and an optional answer",
		Errors:      []int{400, 503},
	}, handler.SearchADRs)

	huma.Register(api, huma.Operation{
		OperationID: "list-ai-changes",
		Method:      http.MethodGet,
		Path:        "/api/ai/changes",
		Summary:     "List applied chat changes grouped by tool call",
	}, handler.ListChanges)

	huma.Register(api, huma.Operation{
		OperationID: "get-ai-change",
		Method:      http.MethodGet,
		Path:        "/api/ai/changes/{changeId}",
		Summary:     "Get one applied change with blocks and its reverse diff",
		Errors:      []int{404},
	}, handler.GetChange)

	huma.Register(api, huma.Operation{
		OperationID: "get-ai-change-diff",
		Method:      http.MethodGet,
		Path:        "/api/ai/changes/{changeId}/diff",
		Summary:     "Get the forward diff of an applied chat change",
		Errors:      []int{404},
	}, handler.GetChangeDiff)

	huma.Register(api, huma.Operation{
		OperationID: "keep-ai-change",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/{changeId}/keep",
		Summary:     "Keep one applied change and drop its undo record",
		Errors:      []int{404, 409},
	}, handler.KeepChange)

	huma.Register(api, huma.Operation{
		OperationID: "revert-ai-change",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/{changeId}/revert",
		Summary:     "Revert one applied change, refusing on a conflict",
		Errors:      []int{404, 409, 412},
	}, handler.RevertChange)

	huma.Register(api, huma.Operation{
		OperationID: "keep-ai-change-block",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/{changeId}/blocks/{blockId}/keep",
		Summary:     "Keep one block of an applied change",
		Errors:      []int{404, 409},
	}, handler.KeepChangeBlock)

	huma.Register(api, huma.Operation{
		OperationID: "revert-ai-change-block",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/{changeId}/blocks/{blockId}/revert",
		Summary:     "Revert one block of an applied change",
		Errors:      []int{404, 409, 412},
	}, handler.RevertChangeBlock)

	huma.Register(api, huma.Operation{
		OperationID: "keep-ai-change-group",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/groups/{groupId}/keep",
		Summary:     "Keep every change of one group",
		Errors:      []int{404, 409},
	}, handler.KeepChangeGroup)

	huma.Register(api, huma.Operation{
		OperationID: "revert-ai-change-group",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/groups/{groupId}/revert",
		Summary:     "Revert one group in reverse write order",
		Errors:      []int{404, 409, 412},
	}, handler.RevertChangeGroup)

	huma.Register(api, huma.Operation{
		OperationID: "keep-all-ai-changes",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/keep-all",
		Summary:     "Keep every stored change and clear the undo store",
	}, handler.KeepAllChanges)

	huma.Register(api, huma.Operation{
		OperationID: "revert-all-ai-changes",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/revert-all",
		Summary:     "Revert every stored change newest-first, stopping on a conflict",
		Errors:      []int{409, 412},
	}, handler.RevertAllChanges)

	huma.Register(api, huma.Operation{
		OperationID: "restore-ai-change",
		Method:      http.MethodPost,
		Path:        "/api/ai/changes/{changeId}/restore",
		Summary:     "Restore a file to its state before one change",
		Errors:      []int{400, 404, 409, 412},
	}, handler.RestoreChange)

	huma.Register(api, huma.Operation{
		OperationID: "lint-adrs",
		Method:      http.MethodGet,
		Path:        "/api/adr/lint",
		Summary:     "Lint the ADR corpus",
	}, handler.LintAdrs)

	huma.Register(api, huma.Operation{
		OperationID: "fix-adr-lint",
		Method:      http.MethodPost,
		Path:        "/api/adr/lint/fix",
		Summary:     "Rename stale filenames and rewrite references",
		Errors:      []int{409},
	}, handler.FixLint)

	huma.Register(api, huma.Operation{
		OperationID: "get-ui-state",
		Method:      http.MethodGet,
		Path:        "/api/ui-state",
		Summary:     "Get the persisted project UI preferences",
	}, handler.GetUIState)

	huma.Register(api, huma.Operation{
		OperationID: "patch-ui-state",
		Method:      http.MethodPatch,
		Path:        "/api/ui-state",
		Summary:     "Merge project UI preferences",
		Errors:      []int{400, 500},
	}, handler.PatchUIState)

	huma.Register(api, huma.Operation{
		OperationID: "get-maintenance-status",
		Method:      http.MethodGet,
		Path:        "/api/maintenance/status",
		Summary:     "Inventory of derived local state",
	}, handler.GetMaintenanceStatus)

	huma.Register(api, huma.Operation{
		OperationID: "cleanup-local-data",
		Method:      http.MethodPost,
		Path:        "/api/maintenance/cleanup",
		Summary:     "Remove derived local state by scope",
		Errors:      []int{400, 409, 503},
	}, handler.Cleanup)

	huma.Register(api, huma.Operation{
		OperationID:   "recalculate-sidecars",
		Method:        http.MethodPost,
		Path:          "/api/maintenance/recalculate-sidecars",
		Summary:       "Start an asynchronous sidecar recalculation job",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{409, 422, 503},
	}, handler.RecalculateSidecars)

	huma.Register(api, huma.Operation{
		OperationID: "get-recalculate-sidecars-job",
		Method:      http.MethodGet,
		Path:        "/api/maintenance/recalculate-sidecars/{jobId}",
		Summary:     "Get the percentage progress, status, and result of a sidecar recalculation job",
		Errors:      []int{404},
	}, handler.GetRecalculateSidecarsJob)

	// ---- Static ADR site export ----
	huma.Register(api, huma.Operation{
		OperationID: "get-export-catalog",
		Method:      http.MethodGet,
		Path:        "/api/export/catalog",
		Summary:     "List ADRs, reference edges, and cached summary availability for export selection",
		Errors:      []int{400, 422, 503},
	}, handler.GetExportCatalog)

	huma.Register(api, huma.Operation{
		OperationID: "plan-export",
		Method:      http.MethodPost,
		Path:        "/api/export/plan",
		Summary:     "Preview an ADR site selection without rendering or calling a model",
		Errors:      []int{400, 422},
	}, handler.PlanExport)

	huma.Register(api, huma.Operation{
		OperationID:   "export-site",
		Method:        http.MethodPost,
		Path:          "/api/export/site",
		Summary:       "Start an asynchronous static ADR site export job",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{400, 409, 503},
	}, handler.ExportSite)

	huma.Register(api, huma.Operation{
		OperationID: "get-export-job",
		Method:      http.MethodGet,
		Path:        "/api/export/jobs/{jobId}",
		Summary:     "Get the state, progress, warnings, and error of an export job",
		Errors:      []int{404},
	}, handler.GetExportJob)

	huma.Register(api, huma.Operation{
		OperationID: "download-export-job",
		Method:      http.MethodGet,
		Path:        "/api/export/jobs/{jobId}/download",
		Summary:     "Download the ZIP of a succeeded export job",
		Errors:      []int{404, 409, 410},
	}, handler.DownloadExportJob)

	huma.Register(api, huma.Operation{
		OperationID: "print-export-job",
		Method:      http.MethodGet,
		Path:        "/api/export/jobs/{jobId}/print",
		Summary:     "Open the print-ready HTML of a succeeded export job",
		Errors:      []int{404, 409, 410},
	}, handler.PrintExportJob)

	huma.Register(api, huma.Operation{
		OperationID: "cancel-export-job",
		Method:      http.MethodDelete,
		Path:        "/api/export/jobs/{jobId}",
		Summary:     "Cancel a running export job and clean up its temporary files",
		Errors:      []int{404},
	}, handler.CancelExportJob)
}
