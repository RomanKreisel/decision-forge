package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/chat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/tools"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/websearch"
)

// Fake script directory resolution: DF_FAKE_SCRIPTS overrides; the fallback
// is the repo-relative default used by tests and demo runs.
const fakeScriptsEnv = "DF_FAKE_SCRIPTS"
const defaultFakeScriptsDir = "testdata/fake-provider-scripts"

// heartbeatInterval is the SSE comment cadence per the SSE ADR.
const heartbeatInterval = 15 * time.Second

// agentRegistry is the agent-loop registry seam (alias for readability).
type agentRegistry = agent.Registry

// chatWiring holds the chat feature's long-lived services. The repository and
// template store are shared with the change tools so an undo acts on the same
// ETag-guarded write path the agent used. Per-run variability (provider key,
// provider selection, config values) is resolved through the factories below,
// so a config edit takes effect on the next run.
type chatWiring struct {
	repo      *adrstore.FSAdrRepository
	templates *adrtemplate.Store
	changes   *changes.Store
	targets   changes.TargetStore
	service   *chat.Service
}

// newChatWiring builds the chat machinery for a project root, installs the
// content-write observers that rebase pending undo chains across app writes,
// and records the chat-state ignore rule so git does not pick it up.
func newChatWiring(h *APIHandler, projectRoot string) (*chatWiring, error) {
	if err := config.ValidateStateRoot(projectRoot); err != nil {
		return nil, err
	}
	stateDir := filepath.Join(projectRoot, ".decision-forge")
	if _, _, err := fsutil.ResolveDirWithinRoot(stateDir, filepath.Join(stateDir, "chat")); err != nil {
		return nil, err
	}
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	templates, err := h.projectTemplates()
	if err != nil {
		return nil, err
	}
	store := h.changeStore()
	targets := changes.NewRepositoryTargets(repo, templates)
	if err := changes.EnsureIgnoreRule(projectRoot); err != nil {
		return nil, err
	}
	if err := store.MigrateLegacy(projectRoot, targets); err != nil {
		return nil, err
	}
	// Startup recovery: settle abandoned write-ahead records left by a process
	// that stopped mid-write. Read endpoints use ReconcileSettled so they never
	// race a live write.
	if err := store.ReconcileAll(targets); err != nil {
		return nil, fmt.Errorf("reconcile change store: %w", err)
	}
	repo.SetContentWriteObserver(func(event adrstore.ContentWrite) {
		_ = store.RebaseAfterWrite(changes.TargetRef{
			Target: changes.TargetADR, ADRUUID: event.UUID, Path: event.Path,
		}, event.NewContent, !event.Deleted)
	})
	templates.SetContentWriteObserver(func(event adrtemplate.ContentWrite) {
		_ = store.RebaseAfterWrite(changes.TargetRef{
			Target: changes.TargetTemplate, TemplateName: event.Name, Path: event.Path,
		}, event.NewContent, !event.Deleted)
	})

	wiring := &chatWiring{repo: repo, templates: templates, changes: store, targets: targets}
	wiring.service = chat.NewService(projectRoot, h.chatProviderFactory, func(run tools.RunInfo) (agentRegistry, error) {
		return h.chatRegistryFactory(wiring, run)
	}, store, targets)
	return wiring, nil
}

// chatProviderFactory resolves the provider for one run through the central AI
// runtime. Chat requires AI enabled and a key; a missing provider or key is
// chat.ErrUnavailable, which the API surfaces as the "unavailable" notice.
func (h *APIHandler) chatProviderFactory(ctx context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
	rt, err := h.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, nil, nil, err
	}
	return rt.Provider, rt.Pricer, rt.Config, nil
}

// chatRegistryFactory resolves the tool registry for one run. Tools whose
// backing service is unavailable are omitted per the tools package rules. The
// registry uses the wiring's repository, template store, and change store, so
// immediate writes and their undo share one guarded state.
func (h *APIHandler) chatRegistryFactory(wiring *chatWiring, run tools.RunInfo) (agentRegistry, error) {
	if h.projectRoot == "" {
		return nil, chat.ErrUnavailable
	}
	deps := tools.Deps{
		Repo: func() (*adrstore.FSAdrRepository, error) {
			return wiring.repo, nil
		},
		Attachments: h.attachmentStore,
		Templates: func() (*adrtemplate.Store, error) {
			return wiring.templates, nil
		},
		Config: func() (*config.Config, error) { return h.loadConfig() },
		ProjectRoot: func() (string, error) {
			return h.projectRoot, nil
		},
		Changes:    wiring.changes,
		Targets:    wiring.targets,
		Run:        run,
		CLIHelp:    h.cliHelp,
		RagSearch:  &resolvingRagSearch{handler: h},
		Summarizer: &resolvingAdrSummaries{handler: h},
		Web:        h.chatWebSearch(),
		NewUUID:    func() string { return uuid.New().String() },
	}
	return tools.NewRegistry(deps), nil
}

// chatWebSearch resolves the configured web-search provider for one run. The
// Wikipedia provider needs no key; Tavily reads this project's keychain
// account and then falls back to TAVILY_API_KEY, and a missing key disables
// search (fetch stays available).
func (h *APIHandler) chatWebSearch() *websearch.Service {
	cfg, err := h.loadConfig()
	if err != nil {
		return websearch.NewService(nil, websearch.NewClient())
	}
	var search websearch.SearchProvider
	switch cfg.AIWebSearchProvider {
	case string(websearch.ProviderTavily):
		if key, ok := h.resolvedWebSearchKey(cfg); ok {
			search = websearch.NewTavily(key)
		}
	default:
		search = websearch.NewWikipedia()
	}
	return websearch.NewService(search, websearch.NewClient())
}

// resolvingRagSearch resolves the RAG service lazily per search so it always
// embeds with the current config and key.
type resolvingRagSearch struct {
	handler *APIHandler
}

// Search implements tools.RagSearcher.
func (r *resolvingRagSearch) Search(ctx context.Context, query string, statuses []string) ([]tools.RagHit, error) {
	rt, err := r.handler.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, err
	}
	if rt.Embedder == nil {
		return nil, errors.New("no embedding provider is configured")
	}
	embeddingModel := rt.Config.EffectiveAIEmbeddingModel()
	if embeddingModel == "" {
		return nil, errors.New("no embedding model is configured")
	}
	repo, err := r.handler.projectRepo()
	if err != nil {
		return nil, err
	}
	index := r.handler.ragVectorIndex(rt.Config.AdrDirAbs(r.handler.projectRoot), embeddingModel)
	service := configuredRagService(rt.Config.AdrDirAbs(r.handler.projectRoot), embeddingModel, rt.Embedder, repo, index)
	result, err := service.Search(ctx, query, statuses)
	if err != nil {
		return nil, err
	}
	hits := make([]tools.RagHit, 0, len(result.Hits))
	for _, hit := range result.Hits {
		hits = append(hits, tools.RagHit{
			ID: hit.ID, Reference: hit.Reference, Title: hit.Title, Status: hit.Status, Date: hit.Date,
			Score: fmt.Sprintf("%.3f", hit.Score),
		})
	}
	return hits, nil
}

// resolvingAdrSummaries resolves the summary service lazily per listing so it
// always reads the current config and provider key.
type resolvingAdrSummaries struct {
	handler *APIHandler
}

// listSummaryDocumentBudget caps how many missing/stale ADRs one list_adrs
// enrichment may send to the provider. Together with the provider call budget
// in the tool layer this prevents a single listing from regenerating the
// whole corpus.
const listSummaryDocumentBudget = 12

// usageRecordingCompleter charges a summary request's tokens to the active
// chat run. Runs without a recorder simply pass usage through.
type usageRecordingCompleter struct {
	inner adrsummary.Completer
}

func (c usageRecordingCompleter) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	text, usage, err := c.inner.CompleteChat(ctx, model, messages, jsonResponseFormat)
	agent.RecordUsage(ctx, model, usage)
	return text, usage, err
}

// Summarize implements tools.AdrSummarizer.
func (r *resolvingAdrSummaries) Summarize(ctx context.Context) (map[string]tools.AdrSummary, error) {
	prov, _, cfg, err := r.handler.chatProviderFactory(ctx)
	if err != nil {
		return nil, err
	}
	model := cfg.EffectiveAISummaryModel()
	if model == "" {
		return nil, errors.New("no ADR summary model is configured")
	}
	var completer adrsummary.Completer
	if prov != nil {
		completer = usageRecordingCompleter{inner: prov}
	}
	service := adrsummary.NewService(cfg.AdrDirAbs(r.handler.projectRoot), model, completer)
	summaries, enrichErr := service.EnrichLimited(ctx, listSummaryDocumentBudget)
	out := make(map[string]tools.AdrSummary, len(summaries))
	for id, summary := range summaries {
		out[id] = tools.AdrSummary{Summary: summary.Summary}
	}
	return out, enrichErr
}

// ---- handler methods ----

// chatService returns the chat wiring or an HTTP error when no project is
// wired (spec generation and unit tests use the bare handler).
func (h *APIHandler) chatService() (*chatWiring, error) {
	if h.projectRoot == "" {
		return nil, huma.Error500InternalServerError("project config not wired")
	}
	if _, err := h.loadConfig(); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	h.runtimeMu.Lock()
	key := h.runtime.fingerprint
	h.runtimeMu.Unlock()

	h.chatMu.Lock()
	defer h.chatMu.Unlock()
	if h.chat != nil && h.chatConfigKey == key {
		return h.chat, nil
	}
	h.chat = nil
	wiring, err := newChatWiring(h, h.projectRoot)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	h.chat = wiring
	h.chatConfigKey = key
	return h.chat, nil
}

// turnToBody projects a persisted chat turn onto the API form.
func turnToBody(turn chat.Turn) api.ChatTurnBody {
	toolsOut := make([]api.ChatToolBody, 0, len(turn.Tools))
	for _, t := range turn.Tools {
		toolsOut = append(toolsOut, chatToolToBody(t))
	}
	partsOut := make([]api.ChatTurnPartBody, 0, len(turn.Parts))
	for _, part := range turn.Parts {
		body := api.ChatTurnPartBody{Kind: part.Kind, Text: part.Text}
		if part.Tool != nil {
			tool := chatToolToBody(*part.Tool)
			body.Tool = &tool
		}
		partsOut = append(partsOut, body)
	}
	body := api.ChatTurnBody{
		Role:      turn.Role,
		Content:   turn.Content,
		Model:     turn.Model,
		Timestamp: turn.Timestamp.Format(time.RFC3339),
		Tools:     toolsOut,
		Parts:     partsOut,
		Usage: api.ChatUsageBody{
			PromptTokens:     turn.Usage.PromptTokens,
			CompletionTokens: turn.Usage.CompletionTokens,
			TotalTokens:      turn.Usage.TotalTokens,
		},
		CostUSD:   turn.CostUSD,
		Cancelled: turn.Cancelled,
	}
	if turn.Error != nil {
		body.Error = &api.ChatErrorBody{Code: turn.Error.Code, Message: turn.Error.Message}
	}
	return body
}

// chatToolToBody projects one tool record onto the API form.
func chatToolToBody(t chat.TurnTool) api.ChatToolBody {
	results := make([]api.ChatResultItemBody, 0, len(t.Results))
	for _, result := range t.Results {
		results = append(results, api.ChatResultItemBody{
			Reference: result.Reference, Title: result.Title, Snippet: result.Snippet, Score: result.Score,
		})
	}
	// Legacy transcripts stored failure text in Summary before Error existed.
	summary, detail := t.Summary, t.Error
	if !t.OK && detail == "" {
		detail, summary = summary, ""
	}
	return api.ChatToolBody{
		Name: t.Name, OK: t.OK, Summary: summary, Error: detail, Detail: t.Detail,
		DurationMs: t.DurationMs, Results: results,
	}
}

// GetChatHistory returns the persisted conversation.
func (h *APIHandler) GetChatHistory(ctx context.Context, input *api.GetChatHistoryInput) (*api.GetChatHistoryOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	turns, err := wiring.service.History()
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	body := make([]api.ChatTurnBody, 0, len(turns))
	for _, turn := range turns {
		body = append(body, turnToBody(turn))
	}
	return &api.GetChatHistoryOutput{Body: body}, nil
}

// ClearChatHistory settles every pending change as kept, discards the undo
// records, and deletes the persisted conversation. Content stays on disk.
func (h *APIHandler) ClearChatHistory(ctx context.Context, input *api.ClearChatHistoryInput) (*api.ClearChatHistoryOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	settled, err := wiring.service.Settle()
	if err != nil {
		if errors.Is(err, chat.ErrRunActive) {
			return nil, huma.Error409Conflict("a chat run is active; wait for it to finish before clearing the conversation")
		}
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.ClearChatHistoryOutput{Body: api.ClearBody{Cleared: true, SettledChanges: settled}}, nil
}

// ChatDecision answers a change.dirty-target question for one live run.
func (h *APIHandler) ChatDecision(ctx context.Context, input *api.ChatDecisionInput) (*api.ChatDecisionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	action := strings.ToLower(strings.TrimSpace(input.Body.Action))
	if action != "save" && action != "decline" {
		return nil, huma.Error400BadRequest("action must be save or decline")
	}
	if strings.TrimSpace(input.Body.RunID) == "" {
		return nil, huma.Error400BadRequest("runId is required")
	}
	if err := wiring.service.Decide(input.Body.RunID, action); err != nil {
		if errors.Is(err, chat.ErrRunNotFound) {
			return nil, huma.Error404NotFound("chat run not found")
		}
		return nil, huma.Error400BadRequest(err.Error())
	}
	return &api.ChatDecisionOutput{Body: api.ChatDecisionResultBody{Accepted: true}}, nil
}

// ChatAnswer delivers a validated answer to a question.asked event for one
// live run.
func (h *APIHandler) ChatAnswer(ctx context.Context, input *api.ChatAnswerInput) (*api.ChatAnswerOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	runID := strings.TrimSpace(input.Body.RunID)
	if runID == "" {
		return nil, huma.Error400BadRequest("runId is required")
	}
	questionID := strings.TrimSpace(input.Body.QuestionID)
	if questionID == "" {
		return nil, huma.Error400BadRequest("questionId is required")
	}
	selected := make([]string, 0, len(input.Body.Selected))
	for _, value := range input.Body.Selected {
		option := strings.TrimSpace(value)
		if option != "" {
			selected = append(selected, option)
		}
	}
	answer := tools.UserAnswer{
		Selected: selected,
		Text:     strings.TrimSpace(input.Body.Text),
		Skipped:  input.Body.Skipped,
	}
	if err := wiring.service.Answer(runID, questionID, answer); err != nil {
		if errors.Is(err, chat.ErrRunNotFound) {
			return nil, huma.Error404NotFound("chat question not found")
		}
		return nil, huma.Error400BadRequest(err.Error())
	}
	return &api.ChatAnswerOutput{Body: api.ChatAnswerResultBody{Accepted: true}}, nil
}

type chatRequestBody struct {
	Message string              `json:"message"`
	Stream  *bool               `json:"stream"`
	Context *chatRequestContext `json:"context"`
	// Mode and DirtyAdrID are also accepted at the top level for older
	// clients; the documented shape puts them inside context.
	Mode       string `json:"mode"`
	DirtyAdrID string `json:"dirtyAdrId"`
}

type chatRequestContext struct {
	AdrID      string `json:"adrId"`
	View       string `json:"view"`
	Mode       string `json:"mode"`
	DirtyAdrID string `json:"dirtyAdrId"`
}

// runContextFromBody merges the documented context object with the older
// top-level mode/dirtyAdrId fields.
func runContextFromBody(body chatRequestBody) *chat.RunContext {
	if body.Context == nil && body.Mode == "" && body.DirtyAdrID == "" {
		return nil
	}
	runContext := &chat.RunContext{}
	if body.Context != nil {
		runContext.AdrID = body.Context.AdrID
		runContext.View = body.Context.View
		runContext.Mode = body.Context.Mode
		runContext.DirtyAdrID = body.Context.DirtyAdrID
	}
	if runContext.Mode == "" {
		runContext.Mode = body.Mode
	}
	if runContext.DirtyAdrID == "" {
		runContext.DirtyAdrID = body.DirtyAdrID
	}
	return runContext
}

const maxChatRequestBytes = 1 << 20

// Chat is the raw HTTP handler of POST /api/ai/chat. stream=true (default)
// answers with an SSE event stream (event: <name>/data: <json> lines, 15 s
// heartbeat comments, terminal event last); stream=false collects the full
// event sequence into one JSON response with the identical persisted outcome.
func (h *APIHandler) Chat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxChatRequestBytes)
	var body chatRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeChatJSONError(w, http.StatusRequestEntityTooLarge, "request_too_large", "chat request body is too large")
			return
		}
		writeChatJSONError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	wiring, err := h.chatService()
	if err != nil {
		writeChatUnavailable(w, body.Stream)
		return
	}
	runContext := runContextFromBody(body)
	events, err := wiring.service.Chat(r.Context(), body.Message, runContext)
	if err != nil {
		switch {
		case errors.Is(err, chat.ErrRunActive):
			writeChatJSONError(w, http.StatusConflict, "run_active", "a chat run is already active")
		case errors.Is(err, chat.ErrEmptyMessage):
			writeChatJSONError(w, http.StatusBadRequest, "invalid_request", "message is empty")
		default:
			// ErrUnavailable and provider-resolution failures surface as the
			// SSE ADR's "unavailable" notice.
			writeChatUnavailable(w, body.Stream)
		}
		return
	}

	if body.Stream != nil && !*body.Stream {
		h.chatJSONFallback(w, events)
		return
	}
	h.chatSSE(w, r, events)
}

// writeChatUnavailable answers with the unavailable notice: an SSE
// run.error event in streaming mode, a 503 JSON error otherwise.
func writeChatUnavailable(w http.ResponseWriter, stream *bool) {
	if stream == nil || *stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		payload, _ := json.Marshal(chat.Event{
			Type:  chat.EventRunError,
			Error: &chat.RunError{Code: "unavailable", Message: "AI chat is unavailable: enable project AI and configure the provider key"},
		})
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", chat.EventRunError, payload)
		return
	}
	writeChatJSONError(w, http.StatusServiceUnavailable, "unavailable",
		"AI chat is unavailable: enable project AI and configure the provider key")
}

// writeChatJSONError writes one RFC 9457 problem response (the JSON fallback
// error shape; streaming runs report errors as run.error SSE events).
func writeChatJSONError(w http.ResponseWriter, status int, code, message string) {
	api.WriteProblem(w, status, code, message)
}

// chatSSE frames the event channel as SSE over POST.
func (h *APIHandler) chatSSE(w http.ResponseWriter, r *http.Request, events <-chan chat.Event) {
	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		writeChatJSONError(w, http.StatusInternalServerError, "provider_error", "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			// The client cancelled: the chat service persists the partial
			// turn; nothing more to write.
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case event, open := <-events:
			if !open {
				// Channel closes after the terminal event.
				return
			}
			payload, err := json.Marshal(event)
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, payload)
			flusher.Flush()
		}
	}
}

// chatJSONFallback collects the full event sequence into one JSON response.
// Persistence is identical because the same chat service produced the events.
func (h *APIHandler) chatJSONFallback(w http.ResponseWriter, events <-chan chat.Event) {
	collected := make([]chat.Event, 0, 16)
	for event := range events {
		collected = append(collected, event)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	payload, err := json.Marshal(collected)
	if err != nil {
		writeChatJSONError(w, http.StatusInternalServerError, "provider_error", err.Error())
		return
	}
	_, _ = w.Write(payload)
}
