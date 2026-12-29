// Package api exposes the HTTP API (health and ADR endpoints, the OpenAPI
// spec, and Swagger UI) served by the CLI's local web server.
package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

// HealthHandler serves the public health endpoint.
type HealthHandler interface {
	GetHealth(ctx context.Context) (*HealthOutput, error)
}

// ADRHandler serves ADR CRUD, validation and preview endpoints.
type ADRHandler interface {
	ListAdrs(ctx context.Context, input *ListAdrsInput) (*ListAdrsOutput, error)
	CreateAdr(ctx context.Context, input *CreateAdrInput) (*CreateAdrOutput, error)
	ValidateAdr(ctx context.Context, input *ValidateAdrInput) (*ValidateAdrOutput, error)
	SuggestAdrLabels(ctx context.Context, input *LabelSuggestionInput) (*LabelSuggestionOutput, error)
	GetAdr(ctx context.Context, input *GetAdrInput) (*GetAdrOutput, error)
	GetAdrPreview(ctx context.Context, input *GetAdrPreviewInput) (*GetAdrPreviewOutput, error)
	UpdateAdr(ctx context.Context, input *UpdateAdrInput) (*UpdateAdrOutput, error)
	DeleteAdr(ctx context.Context, input *DeleteAdrInput) (*DeleteAdrOutput, error)
	ValidateAdrEdit(ctx context.Context, input *ValidateAdrEditInput) (*ValidateAdrOutput, error)
}

// AttachmentHandler serves ADR-owned attachments.
type AttachmentHandler interface {
	ListAdrAttachments(ctx context.Context, input *ListAdrAttachmentsInput) (*ListAdrAttachmentsOutput, error)
	UploadAdrAttachment(ctx context.Context, input *UploadAdrAttachmentInput) (*UploadAdrAttachmentOutput, error)
	GetAdrAttachment(ctx context.Context, input *GetAdrAttachmentInput) (*huma.StreamResponse, error)
	ReplaceAdrAttachment(ctx context.Context, input *ReplaceAdrAttachmentInput) (*ReplaceAdrAttachmentOutput, error)
	DeleteAdrAttachment(ctx context.Context, input *DeleteAdrAttachmentInput) (*DeleteAdrAttachmentOutput, error)
}

// ChatHandler serves the assistant surface. Chat is a raw HTTP handler
// (SSE over POST with a JSON fallback) registered directly on the mux and
// documented in the OpenAPI contract without Huma routing.
type ChatHandler interface {
	Chat(w http.ResponseWriter, r *http.Request)
	ChatDecision(ctx context.Context, input *ChatDecisionInput) (*ChatDecisionOutput, error)
	ChatAnswer(ctx context.Context, input *ChatAnswerInput) (*ChatAnswerOutput, error)
	GetChatHistory(ctx context.Context, input *GetChatHistoryInput) (*GetChatHistoryOutput, error)
	ClearChatHistory(ctx context.Context, input *ClearChatHistoryInput) (*ClearChatHistoryOutput, error)
}

// ChangeHandler serves the app-owned AI undo journal.
type ChangeHandler interface {
	ListChanges(ctx context.Context, input *ListChangesInput) (*ListChangesOutput, error)
	GetChange(ctx context.Context, input *GetChangeInput) (*GetChangeOutput, error)
	GetChangeDiff(ctx context.Context, input *ChangeActionInput) (*GetChangeDiffOutput, error)
	KeepChange(ctx context.Context, input *ChangeActionInput) (*ChangeActionOutput, error)
	RevertChange(ctx context.Context, input *ChangeActionInput) (*ChangeActionOutput, error)
	KeepChangeBlock(ctx context.Context, input *ChangeBlockActionInput) (*ChangeActionOutput, error)
	RevertChangeBlock(ctx context.Context, input *ChangeBlockActionInput) (*ChangeActionOutput, error)
	KeepChangeGroup(ctx context.Context, input *ChangeGroupActionInput) (*ChangeActionOutput, error)
	RevertChangeGroup(ctx context.Context, input *ChangeGroupActionInput) (*ChangeActionOutput, error)
	KeepAllChanges(ctx context.Context, input *ListChangesInput) (*ChangeActionOutput, error)
	RevertAllChanges(ctx context.Context, input *ListChangesInput) (*ChangeActionOutput, error)
	RestoreChange(ctx context.Context, input *RestoreChangeInput) (*ChangeActionOutput, error)
}

// SearchHandler serves semantic ADR search.
type SearchHandler interface {
	SearchADRs(ctx context.Context, input *SearchADRsInput) (*SearchADRsOutput, error)
}

// LintHandler serves corpus lint and fix.
type LintHandler interface {
	LintAdrs(ctx context.Context, input *LintAdrsInput) (*LintAdrsOutput, error)
	FixLint(ctx context.Context, input *FixLintInput) (*FixLintOutput, error)
}

// TemplateHandler serves ADR templates.
type TemplateHandler interface {
	GetAdrTemplate(ctx context.Context, input *GetAdrTemplateInput) (*GetAdrTemplateOutput, error)
	UpdateAdrTemplate(ctx context.Context, input *UpdateAdrTemplateInput) (*UpdateAdrTemplateOutput, error)
	ValidateAdrTemplate(ctx context.Context, input *ValidateAdrTemplateInput) (*ValidateAdrTemplateOutput, error)
	ResetAdrTemplate(ctx context.Context, input *ResetAdrTemplateInput) (*ResetAdrTemplateOutput, error)
}

// ConfigHandler serves project configuration, AI model catalog and AI key
// management endpoints.
type ConfigHandler interface {
	GetConfig(ctx context.Context, input *GetConfigInput) (*GetConfigOutput, error)
	UpdateConfig(ctx context.Context, input *UpdateConfigInput) (*UpdateConfigOutput, error)
	ListAIModels(ctx context.Context, input *ListAIModelsInput) (*ListAIModelsOutput, error)
	TestAIProvider(ctx context.Context, input *AITestInput) (*AITestOutput, error)
	GetAIKeyStatus(ctx context.Context, input *GetAIKeyStatusInput) (*GetAIKeyStatusOutput, error)
	SetAIKey(ctx context.Context, input *SetAIKeyInput) (*SetAIKeyOutput, error)
	DeleteAIKey(ctx context.Context, input *DeleteAIKeyInput) (*DeleteAIKeyOutput, error)
	GetWebSearchKeyStatus(ctx context.Context, input *GetWebSearchKeyStatusInput) (*GetWebSearchKeyStatusOutput, error)
	SetWebSearchKey(ctx context.Context, input *SetWebSearchKeyInput) (*SetWebSearchKeyOutput, error)
	DeleteWebSearchKey(ctx context.Context, input *DeleteWebSearchKeyInput) (*DeleteWebSearchKeyOutput, error)
}

// MaintenanceHandler serves derived-local-state inventory and maintenance.
type MaintenanceHandler interface {
	GetMaintenanceStatus(ctx context.Context, input *MaintenanceStatusInput) (*MaintenanceStatusOutput, error)
	Cleanup(ctx context.Context, input *CleanupInput) (*CleanupOutput, error)
	RecalculateSidecars(ctx context.Context, input *RecalculateSidecarsInput) (*RecalculateSidecarsOutput, error)
	GetRecalculateSidecarsJob(ctx context.Context, input *RecalculateSidecarsJobInput) (*GetRecalculateSidecarsJobOutput, error)
}

// ExportHandler serves static-site and print export.
type ExportHandler interface {
	GetExportCatalog(ctx context.Context, input *ExportCatalogInput) (*ExportCatalogOutput, error)
	PlanExport(ctx context.Context, input *PlanExportInput) (*PlanExportOutput, error)
	ExportSite(ctx context.Context, input *ExportSiteInput) (*ExportSiteOutput, error)
	GetExportJob(ctx context.Context, input *ExportJobInput) (*GetExportJobOutput, error)
	DownloadExportJob(ctx context.Context, input *ExportJobInput) (*huma.StreamResponse, error)
	PrintExportJob(ctx context.Context, input *ExportJobInput) (*huma.StreamResponse, error)
	CancelExportJob(ctx context.Context, input *ExportJobInput) (*CancelExportJobOutput, error)
}

// UIStateHandler serves persisted UI preferences.
type UIStateHandler interface {
	GetUIState(ctx context.Context, input *GetUIStateInput) (*GetUIStateOutput, error)
	PatchUIState(ctx context.Context, input *PatchUIStateInput) (*PatchUIStateOutput, error)
}

// Handler implements the business logic behind each API endpoint. It is the
// composition of the per-domain interfaces so routes and tests can depend on
// only their own slice of the surface.
type Handler interface {
	HealthHandler
	AboutHandler
	ADRHandler
	AttachmentHandler
	ChatHandler
	ChangeHandler
	SearchHandler
	LintHandler
	TemplateHandler
	ConfigHandler
	MaintenanceHandler
	ExportHandler
	UIStateHandler
}

// HealthBody is the response body of the health endpoint.
type HealthBody struct {
	Status string `json:"status" enum:"healthy,unhealthy"`
}

// HealthOutput is the response output of the health endpoint.
type HealthOutput struct {
	Body HealthBody
}

// Version is the API version string reported by the server.
const Version = "1.0.0"

func newConfig(title, version string) huma.Config {
	cfg := huma.DefaultConfig(title, version)
	cfg.DocsPath = ""
	cfg.OpenAPIPath = ""
	cfg.SchemasPath = ""
	cfg.Transformers = nil
	cfg.CreateHooks = nil
	if cfg.Components == nil {
		cfg.Components = &huma.Components{}
	}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"cookieAuth": {
			Type:        "apiKey",
			In:          "cookie",
			Name:        sessionCookieName,
			Description: "Authenticated session cookie issued by POST /api/auth/bootstrap.",
		},
	}
	cfg.Info = &huma.Info{
		Title:       title,
		Version:     version,
		Description: "API for DecisionForge",
		License: &huma.License{
			Name:       "MIT",
			URL:        "https://opensource.org/licenses/MIT",
			Identifier: "MIT",
		},
		Contact: &huma.Contact{
			Name:  "Roman Kreisel",
			URL:   "https://www.romankreisel.de",
			Email: "mail@romankreisel.de",
		},
	}
	return cfg
}

// NewRouter builds an http.Handler serving the API and the OpenAPI spec,
// returning the router and the generated spec. Documentation assets are served
// by the web server (DocsHandler and the Swagger asset handlers). A spec
// generation failure is reported instead of serving a broken contract.
func NewRouter(handler Handler) (http.Handler, []byte, error) {
	return NewRouterWithLifecycle(handler, nil, false)
}

// NewRouterWithLifecycle builds the API router and optionally wires the local
// web UI lifecycle (bootstrap auth, sessions, and SSE events). When lifecycle
// is non-nil, protected /api routes require an authenticated session cookie.
func NewRouterWithLifecycle(handler Handler, lifecycle *SessionManager, secureCookies bool) (http.Handler, []byte, error) {
	mux := http.NewServeMux()

	humaAPI := humago.New(mux, newConfig("DecisionForge API", Version))
	registerRoutes(humaAPI, mux, handler)
	registerChatOpenAPI(humaAPI)
	if lifecycle != nil {
		registerLifecycleRoutes(mux, humaAPI, lifecycle, secureCookies)
		// Protected operations require the session cookie by default. Exempt
		// operations override this with an empty security slice.
		if humaAPI.OpenAPI() != nil {
			humaAPI.OpenAPI().Security = []map[string][]string{{"cookieAuth": {}}}
		}
	}

	// Mark exempt operations as public.
	if lifecycle != nil {
		for _, p := range []string{"/api/health", "/api/auth/bootstrap", "/api/openapi.json"} {
			if item, ok := humaAPI.OpenAPI().Paths[p]; ok {
				for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Delete, item.Patch} {
					if op != nil {
						op.Security = []map[string][]string{}
					}
				}
			}
		}
	}

	spec, err := humaAPI.OpenAPI().Downgrade()
	if err != nil {
		return nil, nil, fmt.Errorf("generate OpenAPI spec: %w", err)
	}

	mux.HandleFunc("GET /api/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(spec)
	})

	if lifecycle == nil {
		return mux, spec, nil
	}

	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/openapi.json", "/api/auth/bootstrap", "/api/health":
			mux.ServeHTTP(w, r)
			return
		}
		lifecycle.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mux.ServeHTTP(w, r)
		})).ServeHTTP(w, r)
	})

	root := http.NewServeMux()
	root.Handle("/api/", protected)
	// Expose non-API handlers registered on mux in the unlikely case they exist.
	root.Handle("/", mux)
	return root, spec, nil
}

// DocsHandler returns an http.Handler that serves the API reference HTML page.
func DocsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(docsHTML)
	})
}

// embeddedAssetHandler serves an embedded static asset, or 404 when the asset
// is omitted from this build (release builds omit the Swagger UI bundle).
func embeddedAssetHandler(contentType string, content []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(content) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(content)
	})
}

// SwaggerBundleHandler returns an http.Handler that serves the Swagger UI
// JavaScript bundle.
func SwaggerBundleHandler() http.Handler {
	return embeddedAssetHandler("application/javascript", swaggerJS)
}

// SwaggerCSSHandler returns an http.Handler that serves the Swagger UI
// stylesheet.
func SwaggerCSSHandler() http.Handler {
	return embeddedAssetHandler("text/css", swaggerCSS)
}

// SwaggerInitHandler serves the Swagger UI bootstrap script as an external file.
// It must not be inline: the production CSP allows `script-src 'self'` only.
func SwaggerInitHandler() http.Handler {
	return embeddedAssetHandler("application/javascript", swaggerInitJS)
}

// FaviconHandler returns an http.Handler that responds with HTTP 204 for
// favicon requests.
func FaviconHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}
