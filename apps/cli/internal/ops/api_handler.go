package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/prompts"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/secrets"
	"github.com/romankreisel/decision-forge/pkg/workspace"
)

// projectRuntime holds the cached per-project wiring. It is guarded by
// APIHandler.runtimeMu; configuration changes rebuild the derived pieces.
type projectRuntime struct {
	config            *config.Config
	fingerprint       string
	service           *workspace.Service
	observerInstalled bool
	templates         *adrtemplate.Store
	templatesKey      string
}

// APIHandler implements the HTTP API using the ADR repository.
type APIHandler struct {
	// repo and templates are the fallback when no project root is wired (tests
	// and spec generation). With a project root, every request resolves the
	// current on-disk config instead.
	repo      *adr.FSAdrRepository
	bodyLinks adr.BodyLinkAdapter
	templates *adrtemplate.Store

	projectRoot    string
	stateRootErr   error
	secrets        secrets.Store
	aiClient       *aiopenrouter.Client
	aiFactory      aiRuntimeFactory
	configMu       sync.Mutex
	cliHelp        func(...string) (string, error)
	sidecarUpdater *sidecarUpdater

	// chat wiring is built lazily on first chat request (project state
	// directory, change store, and the guarded target stores). chatConfigKey
	// records the config fingerprint the wiring was built from so a manual
	// config edit also invalidates it.
	chatMu        sync.Mutex
	chat          *chatWiring
	chatConfigKey string

	// changesStore is the one store shared by the chat tools, the API, and the
	// content-write observers on every per-request repository instance.
	changesMu    sync.Mutex
	changesStore *changes.Store

	// runtime is the long-lived per-project runtime: parsed config, shared
	// repository/service and template store, all validated against disk.
	runtimeMu sync.Mutex
	runtime   projectRuntime

	// watcherDirsUpdater receives new watched directories after config changes.
	watcherDirsUpdater interface{ SetDirs([]string) }
}

// APIHandlerOption customizes an APIHandler.
type APIHandlerOption func(*APIHandler)

// WithTemplateStore sets the store used by the ADR template endpoints.
func WithTemplateStore(store *adrtemplate.Store) APIHandlerOption {
	return func(h *APIHandler) {
		h.templates = store
	}
}

// WithProjectConfig enables live project configuration and gives the handler
// the project root used to re-read config.yml on each request.
func WithProjectConfig(projectRoot string) APIHandlerOption {
	return func(h *APIHandler) {
		h.projectRoot = projectRoot
		h.stateRootErr = config.ValidateStateRoot(projectRoot)
	}
}

// WithSecretStore enables the API-key endpoints with the given secret store.
func WithSecretStore(store secrets.Store) APIHandlerOption {
	return func(h *APIHandler) {
		h.secrets = store
	}
}

// WithOpenRouterClient injects the provider client used for model-catalog and
// semantic-search calls. The production default uses OpenRouter's API root.
func WithOpenRouterClient(client *aiopenrouter.Client) APIHandlerOption {
	return func(h *APIHandler) {
		h.aiClient = client
	}
}

// WithAIProviderFactory injects the provider runtime factory. Tests use it to
// drive the catalog, connection tests, and chat without a network call.
func WithAIProviderFactory(factory aiRuntimeFactory) APIHandlerOption {
	return func(h *APIHandler) {
		h.aiFactory = factory
	}
}

// WithCLIHelp injects the dfcli help renderer used by the chat's cli_help tool.
func WithCLIHelp(help func(...string) (string, error)) APIHandlerOption {
	return func(h *APIHandler) {
		h.cliHelp = help
	}
}

// setSidecarUpdater connects the web server's background sidecar updater so
// config saves can wake it and cleanup can stop an active pass.
func (h *APIHandler) setSidecarUpdater(u *sidecarUpdater) {
	h.sidecarUpdater = u
}

// NewAPIHandler creates a new API handler for the given repository. Without
// WithTemplateStore it exposes the default template path below the repository
// directory.
func NewAPIHandler(repo *adr.FSAdrRepository, opts ...APIHandlerOption) *APIHandler {
	h := &APIHandler{repo: repo, bodyLinks: bodylinks.Adapter{}, aiClient: aiopenrouter.NewClient("")}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	if h.templates == nil {
		h.templates = adrtemplate.NewStore(repo.Dir(), []config.TemplateRef{
			{Name: adrtemplate.DefaultTemplateName, Path: adrtemplate.DefaultTemplatePath},
		})
	}
	return h
}

// projectService returns the workspace service for the current config. It is
// the single write path: repository, journal, and maintenance scopes.
func (h *APIHandler) projectService() (*workspace.Service, error) {
	if h.projectRoot == "" {
		return workspace.Open(h.repo.Dir(), h.repo.Dir()), nil
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	return h.projectServiceForConfig(cfg)
}

// projectRepo returns the repository for the current on-disk config. It falls
// back to the repository configured at startup when no project root is wired.
// allowedLabels returns the project's effective label taxonomy. A handler
// without a project root (tests, in-memory setups) uses the built-in default.
func (h *APIHandler) allowedLabels() []string {
	if h.projectRoot == "" {
		return config.DefaultLabels()
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return config.DefaultLabels()
	}
	return cfg.EffectiveLabels()
}

func (h *APIHandler) projectRepo() (*adr.FSAdrRepository, error) {
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	repo := svc.Repo()
	if h.projectRoot != "" {
		h.installRepoObserver(repo)
	}
	return repo, nil
}

// projectTemplates returns a template store for the current on-disk config.
func (h *APIHandler) projectTemplates() (*adrtemplate.Store, error) {
	if h.projectRoot == "" {
		return h.templates, nil
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	return h.projectTemplatesForConfig(cfg), nil
}

// changeStore returns the process-wide change store for this project.
func (h *APIHandler) changeStore() *changes.Store {
	h.changesMu.Lock()
	defer h.changesMu.Unlock()
	if h.changesStore == nil {
		h.changesStore = changes.NewStore(h.projectRoot)
	}
	return h.changesStore
}

func (h *APIHandler) lookup(repo *adr.FSAdrRepository) (adr.SlugLookup, error) {
	adrs, err := repo.All()
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	return adr.NewSlugLookup(adrs), nil
}

func (h *APIHandler) adrToBody(repo *adr.FSAdrRepository, a *adr.ADR) (api.ADRBody, error) {
	lookup, err := h.lookup(repo)
	if err != nil {
		return api.ADRBody{}, err
	}
	return api.ADRBody{
		ID:             a.Frontmatter.ID,
		Title:          a.Title,
		Status:         a.Frontmatter.Status,
		SupersededBy:   adr.CanonicalizeSupersededBy(a.Frontmatter.SupersededBy, lookup),
		Date:           a.Frontmatter.Date,
		DecisionMakers: toRoleMembers(a.Frontmatter.DecisionMakers),
		Consulted:      toRoleMembers(a.Frontmatter.Consulted),
		Informed:       toRoleMembers(a.Frontmatter.Informed),
		Notes:          a.Frontmatter.Notes,
		Labels:         fromLabels(a.Frontmatter.Labels),
		Body:           h.bodyLinks.Canonicalize(a.Body, lookup),
	}, nil
}

// fromLabels trims surrounding whitespace and preserves the caller's order.
func fromLabels(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = strings.TrimSpace(label)
	}
	return out
}

// relativizeReferences converts incoming API-form references (body links and
// supersededBy) to the on-disk form before linting or writing.
func (h *APIHandler) relativizeReferences(repo *adr.FSAdrRepository, a *adr.ADR) error {
	lookup, err := h.lookup(repo)
	if err != nil {
		return err
	}
	a.Body = h.bodyLinks.Relativize(a.Body, lookup)
	if strings.TrimSpace(a.Frontmatter.SupersededBy) != "" {
		normalized, ok := adr.RelativizeSupersededBy(a.Frontmatter.SupersededBy, lookup)
		if !ok {
			return fmt.Errorf("%w: %q", adr.ErrUnresolvedSupersededBy, a.Frontmatter.SupersededBy)
		}
		a.Frontmatter.SupersededBy = normalized
	}
	return nil
}

func toRoleMembers(members []adr.RoleMember) []api.RoleMemberBody {
	if len(members) == 0 {
		return nil
	}
	out := make([]api.RoleMemberBody, 0, len(members))
	for _, member := range members {
		out = append(out, api.RoleMemberBody{Name: member.Name, Email: member.Email, Stance: member.Stance})
	}
	return out
}

func fromRoleMembers(members []api.RoleMemberBody) []adr.RoleMember {
	if len(members) == 0 {
		return nil
	}
	out := make([]adr.RoleMember, 0, len(members))
	for _, member := range members {
		out = append(out, adr.RoleMember{Name: member.Name, Email: member.Email, Stance: member.Stance})
	}
	return out
}

func (h *APIHandler) bodyToADR(body api.ADRBody) *adr.ADR {
	return &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:             body.ID,
			Status:         body.Status,
			SupersededBy:   body.SupersededBy,
			Date:           body.Date,
			DecisionMakers: fromRoleMembers(body.DecisionMakers),
			Consulted:      fromRoleMembers(body.Consulted),
			Informed:       fromRoleMembers(body.Informed),
			Notes:          body.Notes,
			Labels:         fromLabels(body.Labels),
		},
		Title: body.Title,
		Body:  body.Body,
	}
}

// hasErrorFindings reports whether any finding has error severity. Warnings
// are informational and must not block a write. Filename findings are excluded
// because a title change leaves the filename stale until the fixer runs; the
// writable-corpus guard still refuses a real filename/UUID mismatch.
func hasErrorFindings(findings []adr.Finding) bool {
	for _, f := range findings {
		if f.Severity == adr.SeverityError && f.Field != "filename" && f.Field != "attachment" {
			return true
		}
	}
	return false
}

// hasDuplicateFinding reports whether a validation result is an identity
// conflict, which the API maps to 409 rather than a 400 field error.
func hasDuplicateFinding(findings []adr.Finding) bool {
	for _, f := range findings {
		if f.Severity == adr.SeverityError && (f.Code == "duplicateId" || f.Code == "duplicateTitle") {
			return true
		}
	}
	return false
}

func findingToBody(f adr.Finding) api.FindingBody {
	return api.FindingBody{
		Line:     f.Line,
		Severity: string(f.Severity),
		Code:     f.Code,
		Field:    f.Field,
		Target:   f.Target,
		Message:  f.Message,
	}
}

// GetHealth returns the health status.
func (h *APIHandler) GetHealth(ctx context.Context) (*api.HealthOutput, error) {
	return &api.HealthOutput{Body: api.HealthBody{Status: "healthy"}}, nil
}

// ListAdrs returns all ADRs plus the diagnostics of the scan.
func (h *APIHandler) ListAdrs(ctx context.Context, input *api.ListAdrsInput) (*api.ListAdrsOutput, error) {
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	adrs, diagnostics, err := svc.List()
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	counts := map[string]int{}
	for _, a := range adrs {
		if a.Frontmatter.ID != "" {
			counts[strings.ToLower(a.Frontmatter.ID)]++
		}
	}
	items := make([]api.ADRListItem, 0, len(adrs))
	for _, a := range adrs {
		if strings.TrimSpace(a.Frontmatter.ID) == "" {
			continue
		}
		items = append(items, api.ADRListItem{
			ID:        a.Frontmatter.ID,
			Title:     a.Title,
			Status:    a.Frontmatter.Status,
			Date:      a.Frontmatter.Date,
			Labels:    fromLabels(a.Frontmatter.Labels),
			Ambiguous: counts[strings.ToLower(a.Frontmatter.ID)] > 1,
		})
	}
	body := api.ListAdrsBody{
		Items:       items,
		Diagnostics: toDiagnosticBodies(diagnostics),
		Generation:  svc.Repo().Generation(),
	}
	return &api.ListAdrsOutput{Body: body}, nil
}

// toDiagnosticBodies converts repository diagnostics to API bodies.
func toDiagnosticBodies(diagnostics []adr.Diagnostic) []api.DiagnosticBody {
	out := make([]api.DiagnosticBody, 0, len(diagnostics))
	for _, d := range diagnostics {
		out = append(out, api.DiagnosticBody{Path: d.Path, Kind: string(d.Kind), Message: d.Message})
	}
	return out
}

// GetAdr returns a single ADR.
func (h *APIHandler) GetAdr(ctx context.Context, input *api.GetAdrInput) (*api.GetAdrOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	a, etag, err := repo.GetByUUID(input.AdrUUID)
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	body, err := h.adrToBody(repo, a)
	if err != nil {
		return nil, err
	}
	return &api.GetAdrOutput{Body: body, ETag: api.FormatETag(etag)}, nil
}

// GetAdrPreview returns a short AI-generated preview for one ADR.
func (h *APIHandler) GetAdrPreview(ctx context.Context, input *api.GetAdrPreviewInput) (*api.GetAdrPreviewOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	if _, _, err := repo.GetByUUID(input.AdrUUID); err != nil {
		return nil, api.MapRepositoryError(err)
	}
	prov, _, cfg, err := h.chatProviderFactory(ctx)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("AI is unavailable for this project")
	}
	service := adrsummary.NewService(cfg.AdrDirAbs(h.projectRoot), cfg.EffectiveAISummaryModel(), prov)
	preview, err := service.Preview(ctx, input.AdrUUID)
	if err != nil {
		if errors.Is(err, adr.ErrNotFound) {
			return nil, huma.Error404NotFound("ADR not found")
		}
		return nil, huma.Error502BadGateway(fmt.Sprintf("ADR preview failed: %v", err))
	}
	return &api.GetAdrPreviewOutput{Body: api.AdrPreviewBody{Preview: preview}}, nil
}

// CreateAdr creates a new ADR.
func (h *APIHandler) CreateAdr(ctx context.Context, input *api.CreateAdrInput) (*api.CreateAdrOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	a := h.bodyToADR(input.Body)
	if err := h.relativizeReferences(repo, a); err != nil {
		return nil, err
	}
	findings, err := h.lintInFlight(repo, a, false)
	if err != nil {
		return nil, err
	}
	if hasErrorFindings(findings) {
		if hasDuplicateFinding(findings) {
			return nil, huma.Error409Conflict("duplicate ADR identity")
		}
		return nil, huma.Error400BadRequest("ADR validation failed")
	}
	created, err := repo.Create(a)
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	body, err := h.adrToBody(repo, created)
	if err != nil {
		return nil, err
	}
	return &api.CreateAdrOutput{Body: body}, nil
}

// UpdateAdr updates an existing ADR.
func (h *APIHandler) UpdateAdr(ctx context.Context, input *api.UpdateAdrInput) (*api.UpdateAdrOutput, error) {
	if strings.TrimSpace(input.IfMatch) == "" {
		return nil, huma.Error428PreconditionRequired("If-Match header is required")
	}
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	a := h.bodyToADR(input.Body)
	a.Frontmatter.ID = input.AdrUUID
	if err := h.relativizeReferences(repo, a); err != nil {
		return nil, err
	}
	findings, err := h.lintInFlight(repo, a, true)
	if err != nil {
		return nil, err
	}
	if hasErrorFindings(findings) {
		if hasDuplicateFinding(findings) {
			return nil, huma.Error409Conflict("duplicate ADR identity")
		}
		return nil, huma.Error400BadRequest("ADR validation failed")
	}
	updated, etag, err := repo.Update(input.AdrUUID, a, api.ParseIfMatch(input.IfMatch))
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	body, err := h.adrToBody(repo, updated)
	if err != nil {
		return nil, err
	}
	return &api.UpdateAdrOutput{Body: body, ETag: api.FormatETag(etag)}, nil
}

// DeleteAdr deletes an existing ADR.
func (h *APIHandler) DeleteAdr(ctx context.Context, input *api.DeleteAdrInput) (*api.DeleteAdrOutput, error) {
	if strings.TrimSpace(input.IfMatch) == "" {
		return nil, huma.Error428PreconditionRequired("If-Match header is required")
	}
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	if err := repo.Delete(input.AdrUUID, api.ParseIfMatch(input.IfMatch)); err != nil {
		return nil, api.MapRepositoryError(err)
	}
	return &api.DeleteAdrOutput{Body: api.DeleteBody{Deleted: true}}, nil
}

// ValidateAdr validates an ADR draft in create mode.
func (h *APIHandler) ValidateAdr(ctx context.Context, input *api.ValidateAdrInput) (*api.ValidateAdrOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	a := h.bodyToADR(input.Body)
	if err := h.relativizeReferences(repo, a); err != nil {
		return nil, err
	}
	findings, err := h.lintInFlight(repo, a, false)
	if err != nil {
		return nil, err
	}
	return &api.ValidateAdrOutput{Body: findingsToBody(findings)}, nil
}

// ValidateAdrEdit validates an ADR draft in edit mode.
func (h *APIHandler) ValidateAdrEdit(ctx context.Context, input *api.ValidateAdrEditInput) (*api.ValidateAdrOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	a := h.bodyToADR(input.Body)
	a.Frontmatter.ID = input.AdrUUID
	if err := h.relativizeReferences(repo, a); err != nil {
		return nil, err
	}
	findings, err := h.lintInFlight(repo, a, true)
	if err != nil {
		return nil, err
	}
	return &api.ValidateAdrOutput{Body: findingsToBody(findings)}, nil
}

// attachmentStore resolves the current project's attachment store.
func (h *APIHandler) attachmentStore() (*adr.AttachmentStore, error) {
	if h.projectRoot == "" {
		if h.repo == nil {
			return nil, huma.Error500InternalServerError("attachment store is not configured")
		}
		return adr.NewAttachmentStore(h.repo.Dir(), 0), nil
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error500InternalServerError(fmt.Sprintf("read config: %v", err))
	}
	return adr.NewAttachmentStore(cfg.AdrDirAbs(h.projectRoot), cfg.Attachments.MaxFileBytes), nil
}

func mapAttachmentError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, adr.ErrAttachmentConflict):
		return api.ProblemError(412, "attachment/conflict", err.Error())
	case errors.Is(err, adr.ErrAttachmentTooLarge):
		return api.ProblemError(413, "attachment/too_large", err.Error())
	case errors.Is(err, adr.ErrAttachmentUnsupported):
		return api.ProblemError(415, "attachment/unsupported_type", err.Error())
	case errors.Is(err, adr.ErrAttachmentNotFound):
		return api.ProblemError(404, "attachment/not_found", err.Error())
	case errors.Is(err, adr.ErrAttachmentInvalid):
		return api.ProblemError(400, "attachment/invalid", err.Error())
	case errors.Is(err, fsutil.ErrUnsafePath):
		return api.ProblemError(400, "attachment/invalid", err.Error())
	default:
		return api.ProblemError(500, "attachment/internal_error", err.Error())
	}
}

func attachmentToBody(a adr.Attachment) api.AttachmentBody {
	return api.AttachmentBody{
		Filename:    a.Filename,
		Path:        a.Path(),
		Size:        a.Size,
		ContentType: a.ContentType,
		Hash:        a.Hash,
		Inline:      a.Inline,
		Ref:         a.Ref(),
	}
}

// etagMatches compares an If-None-Match/If-Match header with a hash.
func etagMatches(header, hash string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	return strings.Trim(header, `"`) == hash
}

// ListAdrAttachments lists the files owned by one ADR.
func (h *APIHandler) ListAdrAttachments(_ context.Context, input *api.ListAdrAttachmentsInput) (*api.ListAdrAttachmentsOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	if _, _, err := repo.GetByUUID(input.AdrUUID); err != nil {
		return nil, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	items, err := store.List(input.AdrUUID)
	if err != nil {
		return nil, mapAttachmentError(err)
	}
	body := make([]api.AttachmentBody, 0, len(items))
	for _, item := range items {
		body = append(body, attachmentToBody(item))
	}
	return &api.ListAdrAttachmentsOutput{Body: body}, nil
}

// UploadAdrAttachment validates and stores one file owned by the ADR.
func (h *APIHandler) UploadAdrAttachment(_ context.Context, input *api.UploadAdrAttachmentInput) (*api.UploadAdrAttachmentOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	if _, _, err := repo.GetByUUID(input.AdrUUID); err != nil {
		return nil, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	file := input.RawBody.Data().File
	defer func() { _ = file.Close() }()
	if store.MaxFileBytes() > 0 && file.Size > store.MaxFileBytes() {
		return nil, huma.Error413RequestEntityTooLarge(fmt.Sprintf("attachment exceeds the %d byte limit", store.MaxFileBytes()))
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, huma.Error400BadRequest("read attachment: " + err.Error())
	}
	stored, err := store.Upload(input.AdrUUID, file.Filename, data)
	if err != nil {
		return nil, mapAttachmentError(err)
	}
	return &api.UploadAdrAttachmentOutput{Body: attachmentToBody(*stored)}, nil
}

// GetAdrAttachment streams one attachment's bytes with safe headers.
func (h *APIHandler) GetAdrAttachment(_ context.Context, input *api.GetAdrAttachmentInput) (*huma.StreamResponse, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	// A deleted ADR must not keep exposing its attachments by direct URL.
	if _, _, err := repo.GetByUUID(input.AdrUUID); err != nil {
		if errors.Is(err, adr.ErrNotFound) {
			return nil, huma.Error404NotFound("attachment not found")
		}
		return nil, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	attachment, data, err := store.Get(input.AdrUUID, input.Filename)
	if err != nil {
		return nil, mapAttachmentError(err)
	}
	disposition := "attachment"
	if attachment.Inline {
		disposition = "inline"
	}
	etag := `"` + attachment.Hash + `"`
	if etagMatches(input.IfNoneMatch, attachment.Hash) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			ctx.SetHeader("ETag", etag)
			ctx.SetStatus(http.StatusNotModified)
		}}, nil
	}
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		ctx.SetHeader("Content-Type", attachment.ContentType)
		ctx.SetHeader("X-Content-Type-Options", "nosniff")
		ctx.SetHeader("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, attachment.Filename))
		ctx.SetHeader("Cache-Control", "private, no-store")
		ctx.SetHeader("ETag", etag)
		ctx.SetHeader("Content-Length", fmt.Sprintf("%d", len(data)))
		_, _ = ctx.BodyWriter().Write(data)
	}}, nil
}

// ReplaceAdrAttachment replaces the bytes of an existing attachment.
func (h *APIHandler) ReplaceAdrAttachment(_ context.Context, input *api.ReplaceAdrAttachmentInput) (*api.ReplaceAdrAttachmentOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	if _, _, err := repo.GetByUUID(input.AdrUUID); err != nil {
		return nil, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	file := input.RawBody.Data().File
	defer func() { _ = file.Close() }()
	if store.MaxFileBytes() > 0 && file.Size > store.MaxFileBytes() {
		return nil, huma.Error413RequestEntityTooLarge(fmt.Sprintf("attachment exceeds the %d byte limit", store.MaxFileBytes()))
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, huma.Error400BadRequest("read attachment: " + err.Error())
	}
	// Check and write the attachment under the store's lock; the optional
	// If-Match header is compared against the current bytes inside that lock,
	// so a concurrent edit cannot be overwritten between a separate Get and
	// Replace call.
	stored, err := store.ReplaceChecked(input.AdrUUID, input.Filename, data, input.IfMatch)
	if err != nil {
		return nil, mapAttachmentError(err)
	}
	return &api.ReplaceAdrAttachmentOutput{Body: attachmentToBody(*stored), ETag: api.FormatETag(adr.ETag(stored.Hash))}, nil
}

// RenameAdrAttachment renames an attachment and rewrites the owner's body
// references. A rename that cannot be reflected in the body is rolled back.
func (h *APIHandler) RenameAdrAttachment(_ context.Context, input *api.RenameAdrAttachmentInput) (*api.RenameAdrAttachmentOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	adrDoc, etag, adrErr := repo.GetByUUID(input.AdrUUID)
	if adrErr != nil && !errors.Is(adrErr, adr.ErrNotFound) {
		return nil, api.MapRepositoryError(adrErr)
	}
	owner := strings.ToLower(input.AdrUUID)
	oldRef := adr.AttachmentRef{Owner: owner, Name: input.Filename}
	stored, err := store.Rename(input.AdrUUID, input.Filename, input.Body.Name)
	if err != nil {
		return nil, mapAttachmentError(err)
	}
	if adrErr == nil && adrDoc != nil {
		newRef := adr.AttachmentRef{Owner: owner, Name: stored.Filename}
		body := renameAttachmentReferences(adrDoc.Body, oldRef, newRef)
		if body != adrDoc.Body {
			adrDoc.Body = body
			if _, _, updateErr := repo.Update(input.AdrUUID, adrDoc, etag); updateErr != nil {
				_, _ = store.Rename(input.AdrUUID, stored.Filename, input.Filename)
				return nil, api.MapRepositoryError(updateErr)
			}
		}
	}
	return &api.RenameAdrAttachmentOutput{Body: attachmentToBody(*stored)}, nil
}

// renameAttachmentReferences rewrites only Markdown link destinations that
// reference oldRef, preserving the relative or canonical form and any fragment.
// Code fences and longer filenames sharing oldRef as a prefix are untouched.
func renameAttachmentReferences(body string, oldRef, newRef adr.AttachmentRef) string {
	return bodylinks.Walk(body, func(m bodylinks.LinkMatch) (string, bool) {
		ref, ok := adr.ParseAttachmentRef(m.Destination)
		if !ok || !strings.EqualFold(ref.Owner, oldRef.Owner) || ref.Name != oldRef.Name {
			return m.Destination, false
		}
		suffix := bodylinks.FragmentSuffix(m.Destination)
		trimmed := strings.ToLower(strings.TrimSpace(strings.Trim(m.Destination, "<>")))
		if strings.HasPrefix(trimmed, "adr://attachment/") {
			return newRef.Ref() + suffix, true
		}
		return newRef.Path() + suffix, true
	})
}

// DeleteAdrAttachment removes one attachment. The owner ADR does not have to
// exist, so an orphan found by lint can be deleted.
func (h *APIHandler) DeleteAdrAttachment(_ context.Context, input *api.DeleteAdrAttachmentInput) (*api.DeleteAdrAttachmentOutput, error) {
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	if err := store.Delete(input.AdrUUID, input.Filename); err != nil {
		return nil, mapAttachmentError(err)
	}
	return &api.DeleteAdrAttachmentOutput{}, nil
}

// templateToBody converts a stored template to its API representation.
func templateToBody(t adrtemplate.Template) api.ADRTemplateBody {
	return api.ADRTemplateBody{Name: t.Name, Path: t.Path, Content: string(t.Content)}
}

// mapTemplateError converts template store errors to Huma HTTP errors.
func mapTemplateError(err error) error {
	if errors.Is(err, adrtemplate.ErrTemplateNotFound) {
		return api.ProblemError(404, "template/not_found", err.Error())
	}
	if errors.Is(err, adrtemplate.ErrTemplateConflict) {
		return api.ProblemError(412, "template/conflict", err.Error())
	}
	if errors.Is(err, fsutil.ErrUnsafePath) {
		return api.ProblemError(400, "template/unsafe_path", err.Error())
	}
	return api.ProblemError(500, "template/internal_error", err.Error())
}

// GetAdrTemplate returns the editable ADR template.
func (h *APIHandler) GetAdrTemplate(ctx context.Context, input *api.GetAdrTemplateInput) (*api.GetAdrTemplateOutput, error) {
	templates, err := h.projectTemplates()
	if err != nil {
		return nil, err
	}
	t, err := templates.ReadByName(input.Name)
	if err != nil {
		return nil, mapTemplateError(err)
	}
	return &api.GetAdrTemplateOutput{Body: templateToBody(t), ETag: api.FormatETag(adr.ETag(adrtemplate.ETag(t.Content)))}, nil
}

// UpdateAdrTemplate validates and writes the ADR template.
func (h *APIHandler) UpdateAdrTemplate(ctx context.Context, input *api.UpdateAdrTemplateInput) (*api.UpdateAdrTemplateOutput, error) {
	templates, err := h.projectTemplates()
	if err != nil {
		return nil, err
	}
	content := []byte(input.Body.Content)
	if hasErrorFindings(adr.LintTemplate(content)) {
		return nil, huma.Error400BadRequest("ADR template validation failed")
	}
	t, etag, err := templates.WriteByName(input.Name, content, string(api.ParseIfMatch(input.IfMatch)))
	if err != nil {
		return nil, mapTemplateError(err)
	}
	return &api.UpdateAdrTemplateOutput{Body: templateToBody(t), ETag: api.FormatETag(adr.ETag(etag))}, nil
}

// ValidateAdrTemplate lints a template draft without writing it.
func (h *APIHandler) ValidateAdrTemplate(ctx context.Context, input *api.ValidateAdrTemplateInput) (*api.ValidateAdrTemplateOutput, error) {
	findings := adr.LintTemplate([]byte(input.Body.Content))
	return &api.ValidateAdrTemplateOutput{Body: findingsToBody(findings)}, nil
}

// ResetAdrTemplate replaces the template with the embedded default.
func (h *APIHandler) ResetAdrTemplate(ctx context.Context, input *api.ResetAdrTemplateInput) (*api.ResetAdrTemplateOutput, error) {
	templates, err := h.projectTemplates()
	if err != nil {
		return nil, err
	}
	t, etag, err := templates.ResetByName(input.Name)
	if err != nil {
		return nil, mapTemplateError(err)
	}
	return &api.ResetAdrTemplateOutput{Body: templateToBody(t), ETag: api.FormatETag(adr.ETag(etag))}, nil
}

// configWired reports whether the config endpoints have their project context.
func (h *APIHandler) configWired() bool {
	return h.projectRoot != ""
}

// configToBody projects a loaded config onto the API representation.
func configToBody(cfg *config.Config) api.ConfigBody {
	templates := make([]api.ConfigTemplateRefBody, 0, len(cfg.Templates))
	for _, t := range cfg.Templates {
		templates = append(templates, api.ConfigTemplateRefBody{Name: t.Name, Path: t.Path})
	}
	providerDefaults := make(map[string]api.AIProviderDefaultsBody, len(config.AIProviders))
	providerDescriptors := make([]api.AIProviderDescriptorBody, 0, len(config.AIProviders))
	for _, name := range config.AIProviders {
		defaults := config.ProviderDefaultModels(name)
		defaultsBody := api.AIProviderDefaultsBody{
			ChatModel:      defaults.ChatModel,
			SummaryModel:   defaults.SummaryModel,
			SearchModel:    defaults.SearchModel,
			EmbeddingModel: defaults.EmbeddingModel,
		}
		providerDefaults[name] = defaultsBody
		descriptor, ok := config.ProviderDescriptorFor(name)
		if !ok {
			providerDescriptors = append(providerDescriptors, api.AIProviderDescriptorBody{ID: name, Defaults: defaultsBody})
			continue
		}
		planLabelKeys := make(map[string]string, len(descriptor.PlanLabelKeys))
		for plan, key := range descriptor.PlanLabelKeys {
			planLabelKeys[plan] = key
		}
		providerDescriptors = append(providerDescriptors, api.AIProviderDescriptorBody{
			ID:            descriptor.ID,
			LabelKey:      descriptor.LabelKey,
			KeyURL:        descriptor.KeyURL,
			Defaults:      defaultsBody,
			DefaultPlan:   descriptor.DefaultPlan,
			Plans:         append([]string(nil), descriptor.Plans...),
			PlanLabelKeys: planLabelKeys,
			Selectable:    descriptor.Selectable,
			Keyless:       descriptor.Keyless,
		})
	}
	webSearchProviderDescriptors := make([]api.WebSearchProviderDescriptorBody, 0, len(config.WebSearchProviders))
	for _, descriptor := range config.WebSearchProviderDescriptors() {
		webSearchProviderDescriptors = append(webSearchProviderDescriptors, api.WebSearchProviderDescriptorBody{
			ID:          descriptor.ID,
			LabelKey:    descriptor.LabelKey,
			KeyURL:      descriptor.KeyURL,
			RequiresKey: descriptor.RequiresKey,
		})
	}
	serverPrompts := make([]api.AIPromptBody, 0, len(prompts.ReadOnly()))
	for _, entry := range prompts.ReadOnly() {
		serverPrompts = append(serverPrompts, api.AIPromptBody{ID: entry.ID, Content: entry.Content})
	}
	return api.ConfigBody{
		Version:                 cfg.Version,
		ProjectID:               cfg.ProjectID,
		AdrDir:                  cfg.AdrDir,
		Templates:               templates,
		Labels:                  cfg.EffectiveLabels(),
		AIProvider:              cfg.AIProvider,
		AIOpencodePlan:          cfg.AIOpenCodePlan,
		AIKeyScope:              cfg.AIKeyScope,
		AIProviderDefaults:      providerDefaults,
		AIEnabled:               cfg.AIEnabled,
		AIEmbeddingModel:        cfg.EffectiveAIEmbeddingModel(),
		AIChatModel:             cfg.EffectiveAIChatModel(),
		AISummaryModel:          cfg.EffectiveAISummaryModel(),
		AIChatSystemPrompt:      cfg.AIChatSystemPrompt,
		AICompactionPrompt:      cfg.AICompactionPrompt,
		AISearchModel:           cfg.EffectiveAISearchModel(),
		AISearchPrompt:          cfg.AISearchPrompt,
		AISearchAnswerPrompt:    cfg.AISearchAnswerPrompt,
		AICostCapUSD:            cfg.AICostCapUSD,
		AIRunTimeoutSeconds:     cfg.AIRunTimeoutSeconds,
		AIWebSearchProvider:     cfg.AIWebSearchProvider,
		Attachments:             api.ConfigAttachmentsBody{MaxFileBytes: cfg.Attachments.MaxFileBytes},
		WatcherEnabled:          cfg.WatcherEnabled,
		SidecarAutoUpdate:       cfg.SidecarAutoUpdateOn(),
		WatcherDebounceMS:       cfg.WatcherDebounceMS,
		AIAutoKeepOldestChanges: cfg.AutoKeepOldestChanges(),
		PendingChangeLimit:      changes.PendingLimit,
		PromptDefaults: api.AIPromptDefaultsBody{
			ChatSystem:   config.DefaultAIChatSystemPrompt,
			SearchRerank: config.DefaultAISearchPrompt,
			SearchAnswer: config.DefaultAISearchAnswerPrompt,
		},
		PromptLimits: api.AIPromptLimitsBody{
			ChatSystem:   config.MaxAIChatSystemPromptBytes,
			Compaction:   config.MaxAICompactionPromptBytes,
			SearchRerank: config.MaxAISearchPromptBytes,
			SearchAnswer: config.MaxAISearchAnswerPromptBytes,
		},
		ServerPrompts:                serverPrompts,
		WebSearchProviders:           append([]string(nil), config.WebSearchProviders...),
		WebSearchProviderDescriptors: webSearchProviderDescriptors,
		SupportedAIProviders:         append([]string(nil), config.AIProviders...),
		AIProviderDescriptors:        providerDescriptors,
	}
}

// configTemplatesFromBody converts the request template list to config form.
func configTemplatesFromBody(templates []api.ConfigTemplateRefBody) []config.TemplateRef {
	if len(templates) == 0 {
		return nil
	}
	out := make([]config.TemplateRef, 0, len(templates))
	for _, t := range templates {
		out = append(out, config.TemplateRef{Name: t.Name, Path: t.Path})
	}
	return out
}

// templateRefListed reports whether ref (name and path) is already part of refs.
func templateRefListed(refs []config.TemplateRef, ref config.TemplateRef) bool {
	for _, existing := range refs {
		if existing.Name == ref.Name && existing.Path == ref.Path {
			return true
		}
	}
	return false
}

// GetConfig returns the project configuration from disk.
func (h *APIHandler) GetConfig(ctx context.Context, input *api.GetConfigInput) (*api.GetConfigOutput, error) {
	if !h.configWired() {
		return nil, huma.Error500InternalServerError("project config not wired")
	}

	// Serialize with UpdateConfig so the ETag and body come from the same
	// write generation.
	h.configMu.Lock()
	defer h.configMu.Unlock()

	// Remove prompt keys that only store the built-in default, so a future
	// default update reaches uncustomised projects. Best-effort: a read-only
	// project still serves its configuration.
	_ = config.CleanDefaultPrompts(h.projectRoot)
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	etag, err := configETag(h.projectRoot)
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.GetConfigOutput{
		Body: configToBody(cfg),
		ETag: api.FormatETag(etag),
	}, nil
}

// configETag combines config.yml and the personal settings file so a manual
// edit of either file invalidates the settings form.
func configETag(projectRoot string) (adr.ETag, error) {
	configData, err := fsutil.ReadFileWithinRoot(projectRoot, config.ConfigPath(projectRoot))
	if err != nil {
		return "", fmt.Errorf("read config: %w", err)
	}
	aiData, err := config.ReadAISettingsFile(projectRoot)
	if err != nil && !errors.Is(err, config.ErrMissingProjectID) {
		return "", fmt.Errorf("read ai-settings: %w", err)
	}
	combined := make([]byte, 0, len(configData)+len(aiData)+1)
	combined = append(combined, configData...)
	combined = append(combined, 0)
	combined = append(combined, aiData...)
	return adr.ComputeETag(combined), nil
}

// UpdateConfig validates and persists the editable project configuration.
func (h *APIHandler) UpdateConfig(ctx context.Context, input *api.UpdateConfigInput) (*api.UpdateConfigOutput, error) {
	if !h.configWired() {
		return nil, huma.Error500InternalServerError("project config not wired")
	}

	h.configMu.Lock()
	defer h.configMu.Unlock()

	// Load also creates the personal settings file when missing, so the ETag
	// describes the files the form will actually edit.
	cfg, err := config.Load(h.projectRoot)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	etag, err := configETag(h.projectRoot)
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	if strings.TrimSpace(input.IfMatch) == "" {
		return nil, huma.Error428PreconditionRequired("If-Match header is required")
	}
	expectedETag := api.ParseIfMatch(input.IfMatch)
	if expectedETag != etag {
		return nil, huma.Error412PreconditionFailed("config was modified since it was read")
	}

	previous := *cfg
	previousTemplates := cfg.Templates
	cfg.AdrDir = input.Body.AdrDir
	cfg.Templates = configTemplatesFromBody(input.Body.Templates)
	if input.Body.Labels != nil {
		cfg.SetLabels(input.Body.Labels)
	}
	cfg.AIProvider = input.Body.AIProvider
	cfg.AIOpenCodePlan = input.Body.AIOpencodePlan
	cfg.AIKeyScope = input.Body.AIKeyScope
	cfg.AIEnabled = input.Body.AIEnabled
	cfg.AIEmbeddingModel = input.Body.AIEmbeddingModel
	cfg.AIChatModel = input.Body.AIChatModel
	cfg.AISummaryModel = input.Body.AISummaryModel
	cfg.AIChatSystemPrompt = input.Body.AIChatSystemPrompt
	cfg.AISearchModel = input.Body.AISearchModel
	cfg.AISearchPrompt = input.Body.AISearchPrompt
	cfg.AISearchAnswerPrompt = input.Body.AISearchAnswerPrompt
	cfg.AICostCapUSD = input.Body.AICostCapUSD
	cfg.AIRunTimeoutSeconds = input.Body.AIRunTimeoutSeconds
	// ai_compaction_prompt stays config-file-only: it has a solid default and no
	// settings-page control. Existing values are preserved.
	cfg.AIWebSearchProvider = input.Body.AIWebSearchProvider
	cfg.Attachments.MaxFileBytes = input.Body.Attachments.MaxFileBytes
	if input.Body.WatcherEnabled != nil {
		cfg.WatcherEnabled = input.Body.WatcherEnabled
	}
	if input.Body.SidecarAutoUpdate != nil {
		cfg.SidecarAutoUpdate = input.Body.SidecarAutoUpdate
	}
	if input.Body.AIAutoKeepOldestChanges != nil {
		cfg.AIAutoKeepOldestChanges = input.Body.AIAutoKeepOldestChanges
	}
	cfg.ApplyDefaults()
	// Validate rejects negative run limits; 0 is valid and disables the limit.
	if err := cfg.Validate(h.projectRoot); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	if err := h.validateAIModelSelection(ctx, cfg, &previous, input.Body.ModelValidation); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	// Reject an ADR directory that does not exist. The shared config
	// validation deliberately stays load-tolerant so an already-broken config
	// can still be read and repaired, but a new value must point at a real
	// directory; otherwise every ADR read fails with a 500.
	absAdrDir := cfg.AdrDirAbs(h.projectRoot)
	var adrExists bool
	if cfg.AllowLinkedAdrDir {
		if _, err := fsutil.ResolveLinkedDir(absAdrDir); err == nil {
			adrExists = true
		}
	} else if _, exists, err := fsutil.ResolveDirWithinRoot(h.projectRoot, absAdrDir); err == nil {
		adrExists = exists
	}
	if !adrExists {
		return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("adr_dir %q does not exist or is not a directory", cfg.AdrDir))
	}
	// Newly registered or re-pointed templates get a default file so the
	// registry is usable immediately. Previously the config was saved without
	// creating the file, so editing the new template answered 404 until the
	// user reset it to the embedded default.
	store := adrtemplate.NewStore(cfg.AdrDirAbs(h.projectRoot), cfg.Templates)
	for _, ref := range cfg.Templates {
		if templateRefListed(previousTemplates, ref) {
			continue
		}
		if err := store.EnsureByName(ref.Name); err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
	}
	// Re-check the ETag immediately before the write so an external edit made
	// while validation/model lookup was running cannot be overwritten.
	if currentETag, err := configETag(h.projectRoot); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	} else if currentETag != expectedETag {
		return nil, huma.Error412PreconditionFailed("config was modified since it was read")
	}
	if err := config.Save(cfg, h.projectRoot); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	h.applyRuntimeConfigChange(cfg)
	if h.sidecarUpdater != nil {
		if previous.SidecarAutoUpdateOn() && !cfg.SidecarAutoUpdateOn() {
			h.sidecarUpdater.CancelRunning(ctx)
		}
		h.sidecarUpdater.Trigger()
	}
	savedETag, err := configETag(h.projectRoot)
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.UpdateConfigOutput{
		Body: configToBody(cfg),
		ETag: api.FormatETag(savedETag),
	}, nil
}

// aiKeyTarget resolves the provider, scope, and keychain account for a key
// operation. Requested provider/scope values let Settings operate on a staged
// selection before Save. An empty Account means no provider is configured yet,
// so no key may be read or written.
func (h *APIHandler) aiKeyTarget(requestedProvider, requestedScope string, ensureProjectID bool) (aiKeyTarget, error) {
	cfg, err := h.loadConfig()
	if err != nil {
		return aiKeyTarget{}, huma.Error422UnprocessableEntity(err.Error())
	}
	provider := strings.TrimSpace(requestedProvider)
	if provider == "" {
		provider = strings.TrimSpace(cfg.AIProvider)
	}
	scope := strings.TrimSpace(requestedScope)
	if scope == "" {
		scope = strings.TrimSpace(cfg.AIKeyScope)
	}
	if scope == "" {
		scope = config.AIKeyScopeGlobal
	}
	if !config.IsSupportedAIKeyScope(scope) {
		return aiKeyTarget{}, huma.Error422UnprocessableEntity("unsupported AI key scope")
	}
	if provider == "" {
		return aiKeyTarget{Scope: scope}, nil
	}
	if !config.IsSupportedAIProvider(provider) {
		return aiKeyTarget{}, huma.Error422UnprocessableEntity("unsupported AI provider")
	}
	target := aiKeyTarget{Provider: provider, Scope: scope}
	if scope == config.AIKeyScopeProject {
		projectID := strings.TrimSpace(cfg.ProjectID)
		if projectID == "" && ensureProjectID {
			projectID, err = config.EnsureProjectID(h.projectRoot)
			if err != nil {
				return aiKeyTarget{}, huma.Error422UnprocessableEntity(err.Error())
			}
		}
		if projectID != "" {
			target.Account = secrets.ProjectAIKeyAccount(projectID, provider)
		}
		return target, nil
	}
	target.Account = secrets.GlobalAIKeyAccount(provider)
	return target, nil
}

type aiKeyTarget struct {
	Provider string
	Scope    string
	Account  string
}

func (t aiKeyTarget) status(configured bool) api.AIKeyStatusBody {
	return api.AIKeyStatusBody{Provider: t.Provider, Scope: t.Scope, Configured: configured}
}

func (h *APIHandler) keyEndpointsWired() error {
	if h.secrets == nil {
		return huma.Error500InternalServerError("secret store not wired")
	}
	if h.projectRoot == "" {
		return huma.Error500InternalServerError("project config not wired")
	}
	return nil
}

// GetAIKeyStatus reports whether a key is configured for the saved provider and
// scope. A project-scoped read never creates a project ID.
func (h *APIHandler) GetAIKeyStatus(ctx context.Context, input *api.GetAIKeyStatusInput) (*api.GetAIKeyStatusOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	target, err := h.aiKeyTarget(input.Provider, input.Scope, false)
	if err != nil {
		return nil, err
	}
	configured := false
	if target.Account != "" {
		configured, err = h.secrets.IsSet(target.Account)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
	}
	if !configured && providerKeyConfiguredFromEnv(target.Provider) {
		configured = true
	}
	return &api.GetAIKeyStatusOutput{Body: target.status(configured)}, nil
}

// SetAIKey stores the provider API key in the OS keychain.
func (h *APIHandler) SetAIKey(ctx context.Context, input *api.SetAIKeyInput) (*api.SetAIKeyOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Body.APIKey) == "" {
		return nil, huma.Error422UnprocessableEntity("apiKey is required")
	}
	h.configMu.Lock()
	target, err := h.aiKeyTarget(input.Body.Provider, input.Body.Scope, true)
	h.configMu.Unlock()
	if err != nil {
		return nil, err
	}
	if target.Account == "" {
		return nil, huma.Error422UnprocessableEntity("choose an AI provider first")
	}
	if err := h.secrets.Set(target.Account, input.Body.APIKey); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	if h.sidecarUpdater != nil {
		h.sidecarUpdater.Trigger()
	}
	return &api.SetAIKeyOutput{Body: target.status(true)}, nil
}

// DeleteAIKey removes the stored provider API key.
func (h *APIHandler) DeleteAIKey(ctx context.Context, input *api.DeleteAIKeyInput) (*api.DeleteAIKeyOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	h.configMu.Lock()
	target, err := h.aiKeyTarget(input.Provider, input.Scope, true)
	h.configMu.Unlock()
	if err != nil {
		return nil, err
	}
	if target.Account == "" {
		return nil, huma.Error422UnprocessableEntity("choose an AI provider first")
	}
	if err := h.secrets.Delete(target.Account); err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.DeleteAIKeyOutput{Body: target.status(providerKeyConfiguredFromEnv(target.Provider))}, nil
}

// webSearchKeyProvider is the provider whose key the dedicated write-only
// web-search key endpoints manage. Wikipedia needs no key.
const webSearchKeyProvider = config.WebSearchProviderTavily

func webSearchKeyStatus(configured bool) api.WebSearchKeyStatusBody {
	return api.WebSearchKeyStatusBody{Provider: webSearchKeyProvider, Configured: configured}
}

// webSearchKeyFromEnv returns the process-wide TAVILY_API_KEY fallback. The
// variable has no project ID and is shared by every project on the host.
func webSearchKeyFromEnv() (string, bool) {
	name := config.WebSearchProviderEnvKey(webSearchKeyProvider)
	if name == "" {
		return "", false
	}
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", false
	}
	return value, true
}

// webSearchKeyAccount returns the project-scoped keychain account for the
// web-search provider key. A status read never creates a missing project ID;
// set and delete ensure one so the account is always scoped by project ID.
func (h *APIHandler) webSearchKeyAccount(cfg *config.Config, ensureProjectID bool) (string, error) {
	projectID := strings.TrimSpace(cfg.ProjectID)
	if projectID == "" && ensureProjectID {
		var err error
		projectID, err = config.EnsureProjectID(h.projectRoot)
		if err != nil {
			return "", err
		}
	}
	if projectID == "" {
		return "", nil
	}
	return secrets.WebSearchKeyAccount(projectID, webSearchKeyProvider), nil
}

// resolvedWebSearchKey prefers the project-scoped keychain entry and falls
// back to TAVILY_API_KEY when no project key is stored.
func (h *APIHandler) resolvedWebSearchKey(cfg *config.Config) (string, bool) {
	account, err := h.webSearchKeyAccount(cfg, false)
	if err == nil && account != "" && h.secrets != nil {
		if key, keyErr := h.secrets.Get(account); keyErr == nil && strings.TrimSpace(key) != "" {
			return key, true
		}
	}
	return webSearchKeyFromEnv()
}

// GetWebSearchKeyStatus reports whether the web-search provider key is stored
// for this project or supplied by the environment. It never returns the key.
func (h *APIHandler) GetWebSearchKeyStatus(ctx context.Context, input *api.GetWebSearchKeyStatusInput) (*api.GetWebSearchKeyStatusOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	configured := false
	account, err := h.webSearchKeyAccount(cfg, false)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	if account != "" {
		configured, err = h.secrets.IsSet(account)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
	}
	if !configured {
		_, configured = webSearchKeyFromEnv()
	}
	return &api.GetWebSearchKeyStatusOutput{Body: webSearchKeyStatus(configured)}, nil
}

// SetWebSearchKey stores the Tavily API key for this project in the OS
// keychain. The project ID is generated on first use when the project predates
// project-scoped credentials.
func (h *APIHandler) SetWebSearchKey(ctx context.Context, input *api.SetWebSearchKeyInput) (*api.SetWebSearchKeyOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Body.APIKey) == "" {
		return nil, huma.Error422UnprocessableEntity("apiKey is required")
	}
	h.configMu.Lock()
	defer h.configMu.Unlock()
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	account, err := h.webSearchKeyAccount(cfg, true)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	if account == "" {
		return nil, huma.Error500InternalServerError("project ID is unavailable")
	}
	if err := h.secrets.Set(account, input.Body.APIKey); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.SetWebSearchKeyOutput{Body: webSearchKeyStatus(true)}, nil
}

// DeleteWebSearchKey removes the stored web-search key for this project. When
// TAVILY_API_KEY remains set the status stays configured.
func (h *APIHandler) DeleteWebSearchKey(ctx context.Context, input *api.DeleteWebSearchKeyInput) (*api.DeleteWebSearchKeyOutput, error) {
	if err := h.keyEndpointsWired(); err != nil {
		return nil, err
	}
	h.configMu.Lock()
	defer h.configMu.Unlock()
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	account, err := h.webSearchKeyAccount(cfg, true)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	if account != "" {
		err := h.secrets.Delete(account)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return nil, huma.Error500InternalServerError(err.Error())
		}
	}
	_, configured := webSearchKeyFromEnv()
	return &api.DeleteWebSearchKeyOutput{Body: webSearchKeyStatus(configured)}, nil
}

func findingsToBody(findings []adr.Finding) []api.FindingBody {
	out := make([]api.FindingBody, 0, len(findings))
	for _, f := range findings {
		out = append(out, findingToBody(f))
	}
	return out
}

func (h *APIHandler) lintInFlight(repo *adr.FSAdrRepository, a *adr.ADR, replace bool) ([]adr.Finding, error) {
	corpus, err := adr.NewCorpus(repo)
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return nil, err
	}
	inventory, err := store.Inventory()
	if err != nil {
		return nil, huma.Error500InternalServerError(fmt.Sprintf("read attachment inventory: %v", err))
	}
	findings := adr.LintOneInFlightWithAttachmentsConfigured(corpus, a, replace, inventory, h.allowedLabels())

	// Filename findings are file-level, not field-level: report them so the SPA
	// can show the pending rename banner. The path is the one the write will
	// use: the current file for an update (deferred renames), the canonical
	// filename for a create.
	var path string
	if replace {
		if p, pathErr := repo.FilePath(a.Frontmatter.ID); pathErr == nil {
			path = p
		}
	} else {
		path = filepath.Join(repo.Dir(), adr.CanonicalFilename(a))
	}
	if path != "" {
		entry := &adr.FSAdr{ADR: *a, Path: path}
		findings = append(findings, repo.ValidateFilenameConsistency(entry)...)
	}
	return findings, nil
}

// Ensure api.Handler interface compliance.
var _ api.Handler = (*APIHandler)(nil)
