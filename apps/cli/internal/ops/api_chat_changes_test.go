package ops

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/etag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

type projectServer struct {
	srv     *httptest.Server
	root    string
	adrDir  string
	handler *APIHandler
}

func newProjectServer(t *testing.T, configContents string) *projectServer {
	t.Helper()
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	writeProjectConfig(t, root, configContents)
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(startup.AdrDirAbs(root))
	handler := NewAPIHandler(repo,
		WithProjectConfig(root),
		WithSecretStore(secrets.NewMemoryStore()),
	)
	router, _, err := api.NewRouter(handler)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &projectServer{srv: srv, root: root, adrDir: startup.AdrDirAbs(root), handler: handler}
}

func (p *projectServer) createADR(t *testing.T, id, title, body string) {
	t.Helper()
	p.createADRStatus(t, id, title, body, "accepted")
}

func (p *projectServer) createADRStatus(t *testing.T, id, title, body, status string) {
	t.Helper()
	_, err := adrstore.NewFSAdrRepository(p.adrDir).Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: id, Status: status, Date: "2026-11-01", DecisionMakers: []adr.RoleMember{{Name: "A", Email: "a@example.com"}}},
		Title:       title,
		Body:        body,
	})
	if err != nil {
		t.Fatalf("create ADR: %v", err)
	}
}

// appendChange records one immediate write against the real repository and
// simulates the agent's ETag-guarded update.
func appendChange(t *testing.T, wiring *chatWiring, uuid, oldContent, newContent, recordID, groupID string) {
	t.Helper()
	ref := changes.TargetRef{Target: changes.TargetADR, ADRUUID: uuid, Path: uuid + ".md"}
	blocks, err := changes.ComputeBlocks(ref.Path, oldContent, newContent)
	if err != nil {
		t.Fatalf("ComputeBlocks: %v", err)
	}
	diff, added, removed := changes.BuildDiff(ref.Path, ref.Path, oldContent, newContent)
	if err := wiring.changes.AppendRecord(changes.Record{
		ID: recordID, ChainID: changes.ChainID(ref), GroupID: groupID, Timestamp: time.Now().UTC(),
		Operation: changes.OpUpdate, Target: changes.TargetADR, Path: ref.Path, ADRUUID: uuid,
		PreContent: oldContent, PostContent: newContent,
		PreETag: etag.Compute([]byte(oldContent)), PostETag: etag.Compute([]byte(newContent)),
		Blocks: blocks, Diff: diff, Added: added, Removed: removed,
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	newETag, err := wiring.targets.WriteADR(uuid, newContent, etag.Compute([]byte(oldContent)))
	if err != nil {
		t.Fatalf("WriteADR: %v", err)
	}
	_ = newETag
	if err := wiring.changes.MarkApplied(recordID); err != nil {
		t.Fatalf("MarkApplied: %v", err)
	}
}

func rawADR(t *testing.T, wiring *chatWiring, uuid string) (string, string) {
	t.Helper()
	content, tag, exists, err := wiring.targets.ReadADR(uuid)
	if err != nil || !exists {
		t.Fatalf("ReadADR: exists=%v err=%v", exists, err)
	}
	return content, tag
}

func TestUIStateAPIRoundTripAndClearChatKeepsIt(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")

	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ui-state", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET ui-state status = %d, body = %s", resp.StatusCode, body)
	}
	var state api.UIStateBody
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if state.Theme != "system" || state.Language != "auto" || state.EditorMode != "wysiwyg" || state.EditorTab != "write" || state.ChatMode != "edit" {
		t.Fatalf("defaults = %+v", state)
	}

	resp, body = doJSON(t, http.MethodPatch, ps.srv.URL+"/api/ui-state", map[string]string{"theme": "dark", "chatMode": "read"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH ui-state status = %d, body = %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatalf("decode patch: %v", err)
	}
	if state.Theme != "dark" || state.ChatMode != "read" || state.Language != "auto" {
		t.Fatalf("patched state = %+v", state)
	}

	resp, body = doJSON(t, http.MethodPatch, ps.srv.URL+"/api/ui-state", map[string]string{"editorMode": "neon"}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid PATCH status = %d, body = %s, want 400", resp.StatusCode, body)
	}

	resp, body = doJSON(t, http.MethodDelete, ps.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear chat status = %d, body = %s", resp.StatusCode, body)
	}
	if _, err := os.Stat(filepath.Join(ps.root, ".decision-forge", "ui-state.yml")); !os.IsNotExist(err) {
		t.Fatalf("ui-state must not be written into the repository: %v", err)
	}
	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ui-state", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET ui-state after clear chat status = %d, body = %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatalf("decode ui-state after clear: %v", err)
	}
	if state.Theme != "dark" || state.ChatMode != "read" {
		t.Fatalf("clear chat changed ui-state: %+v", state)
	}
}

func TestClearChatSettlesPendingChanges(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Kept", "Body.\n")

	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	oldContent, _ := rawADR(t, wiring, testADRID)
	newContent := oldContent + "\nAgent addition.\n"
	appendChange(t, wiring, testADRID, oldContent, newContent, "clear-record", "clear-group")

	resp, body := doJSON(t, http.MethodDelete, ps.srv.URL+"/api/ai/chat/history", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear chat status = %d, body = %s", resp.StatusCode, body)
	}
	var cleared api.ClearBody
	if err := json.Unmarshal(body, &cleared); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !cleared.Cleared || cleared.SettledChanges != 1 {
		t.Fatalf("cleared = %+v, want one settled change", cleared)
	}
	chains, err := wiring.changes.ListChains()
	if err != nil || len(chains) != 0 {
		t.Fatalf("chains = %+v, err = %v, want the store cleared", chains, err)
	}
	content, _ := rawADR(t, wiring, testADRID)
	if content != newContent {
		t.Fatalf("content = %q, want the applied write kept", content)
	}
}

func TestChangeAPIListsDetailsAndReverts(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Change me", "Body.\n")

	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	oldContent, _ := rawADR(t, wiring, testADRID)
	newContent := strings.Replace(oldContent, "Body.", "First change.", 1)
	if err := wiring.changes.SaveGroup(changes.Group{ID: "group-1", Summary: "one change", Timestamp: time.Now().UTC(), RecordIDs: []string{"record-1"}}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
	appendChange(t, wiring, testADRID, oldContent, newContent, "record-1", "group-1")

	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", resp.StatusCode, body)
	}
	var list api.ListChangesBody
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if list.Revision == 0 || len(list.Groups) != 1 || len(list.Groups[0].Records) != 1 {
		t.Fatalf("list = %+v, want one group and record", list)
	}
	record := list.Groups[0].Records[0]
	if record.ID != "record-1" || record.State != "pending" || !record.Revertible || record.BlockCount == 0 {
		t.Fatalf("record = %+v", record)
	}

	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/record-1", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", resp.StatusCode, body)
	}
	var detail api.ChangeDetailBody
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.ReverseDiff == "" || len(detail.Blocks) == 0 || detail.OldContent != oldContent || detail.NewContent != newContent {
		t.Fatalf("detail = %+v, want blocks, contents, and a reverse diff", detail)
	}

	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/record-1/revert", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revert status = %d, body = %s", resp.StatusCode, body)
	}
	content, _ := rawADR(t, wiring, testADRID)
	if content != oldContent {
		t.Fatalf("content = %q, want the original", content)
	}

	resp, _ = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/missing", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing detail status = %d, want 404", resp.StatusCode)
	}
}

func TestChangeAPIAggregatesOneChangeSetPerFile(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Blocks", "Body.\n")
	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	base, _ := rawADR(t, wiring, testADRID)
	first := strings.Replace(base, "Body.", "First.", 1)
	second := strings.Replace(first, "First.", "Second.", 1)
	appendChange(t, wiring, testADRID, base, first, "overlap-1", "g-overlap")
	appendChange(t, wiring, testADRID, first, second, "overlap-2", "g-overlap")

	// The older record was folded into the aggregate and is no longer offered.
	resp, _ := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/overlap-1/revert", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("older revert status = %d, want 404", resp.StatusCode)
	}

	// The aggregate record reverts the whole file to the accepted baseline.
	resp, body := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/overlap-2/revert", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("aggregate revert status = %d, body = %s", resp.StatusCode, body)
	}
	content, _ := rawADR(t, wiring, testADRID)
	if content != base {
		t.Fatalf("content = %q, want the pre-agent base", content)
	}
	resp, _ = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/overlap-2", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("reverted change set still present: %d", resp.StatusCode)
	}
}

func TestChangeAPIKeepBlockRemovesItFromTheSet(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	ps.createADR(t, testADRID, "Blocks", "Body.\nMiddle.\nMore.\n")
	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	base, _ := rawADR(t, wiring, testADRID)
	next := strings.Replace(strings.Replace(base, "Body.", "Body changed.", 1), "More.", "More changed.", 1)
	appendChange(t, wiring, testADRID, base, next, "blocks-1", "g-blocks")

	resp, body := doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/blocks-1", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", resp.StatusCode, body)
	}
	var detail struct {
		Blocks []struct {
			ID string `json:"id"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if len(detail.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(detail.Blocks))
	}
	firstBlock := detail.Blocks[0].ID

	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/blocks-1/blocks/"+firstBlock+"/keep", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("keep block status = %d, body = %s", resp.StatusCode, body)
	}
	// The kept block is gone from the set and cannot be decided twice.
	resp, _ = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/blocks-1/blocks/"+firstBlock+"/keep", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second keep status = %d, want 404", resp.StatusCode)
	}
	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/changes/blocks-1", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail after keep status = %d, body = %s", resp.StatusCode, body)
	}
	detail.Blocks = nil
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail after keep: %v", err)
	}
	if len(detail.Blocks) != 1 {
		t.Fatalf("blocks after keep = %d, want 1", len(detail.Blocks))
	}

	// Reverting the remaining block restores only that block's old text.
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/changes/blocks-1/blocks/"+detail.Blocks[0].ID+"/revert", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revert block status = %d, body = %s", resp.StatusCode, body)
	}
	content, _ := rawADR(t, wiring, testADRID)
	want := strings.Replace(base, "Body.", "Body changed.", 1)
	if content != want {
		t.Fatalf("content = %q, want only the kept block applied (%q)", content, want)
	}
	if _, err := wiring.changes.GetChain(changes.ChainID(changes.TargetRef{Target: changes.TargetADR, ADRUUID: testADRID, Path: testADRID + ".md"})); !errors.Is(err, changes.ErrNotFound) {
		t.Fatalf("change set error = %v, want it removed", err)
	}
}

func TestRunContextAcceptsContextAndTopLevelMode(t *testing.T) {
	t.Parallel()
	nested := runContextFromBody(chatRequestBody{Context: &chatRequestContext{AdrID: "adr", View: "editor", Mode: "read", DirtyAdrID: "dirty"}})
	if nested.AdrID != "adr" || nested.View != "editor" || nested.Mode != "read" || nested.DirtyAdrID != "dirty" {
		t.Fatalf("nested context = %+v", nested)
	}
	topLevel := runContextFromBody(chatRequestBody{Mode: "edit", DirtyAdrID: "dirty"})
	if topLevel.Mode != "edit" || topLevel.DirtyAdrID != "dirty" {
		t.Fatalf("top-level fields = %+v", topLevel)
	}
	merged := runContextFromBody(chatRequestBody{Mode: "read", Context: &chatRequestContext{AdrID: "adr"}})
	if merged.Mode != "read" || merged.AdrID != "adr" {
		t.Fatalf("merged context = %+v", merged)
	}
	if none := runContextFromBody(chatRequestBody{}); none != nil {
		t.Fatalf("empty body context = %+v, want nil", none)
	}
}

func TestChatDecisionUnknownRunIs404(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	resp, body := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/chat/decision",
		map[string]string{"runId": "missing", "action": "save"}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("decision status = %d, body = %s, want 404", resp.StatusCode, body)
	}
}

func TestChatAnswerValidatesItsRequest(t *testing.T) {
	t.Parallel()
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\n")
	resp, body := doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/chat/answer",
		map[string]any{"runId": "", "questionId": "q1", "selected": []string{"A"}}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing runId status = %d, body = %s, want 400", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/chat/answer",
		map[string]any{"runId": "missing", "questionId": "", "selected": []string{"A"}}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing questionId status = %d, body = %s, want 400", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPost, ps.srv.URL+"/api/ai/chat/answer",
		map[string]any{"runId": "missing", "questionId": "q1", "selected": []string{"A"}}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown run status = %d, body = %s, want 404", resp.StatusCode, body)
	}
}

func writeFakeScript(t *testing.T, dir, name string, script map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(script)
	if err != nil {
		t.Fatalf("marshal script: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), encoded, 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
}

func TestSemanticSearchGatingAndRerank(t *testing.T) {
	disabled := newProjectServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: fake\nai_enabled: false\n")
	resp, body := doJSON(t, http.MethodGet, disabled.srv.URL+"/api/ai/search?q=deployment", nil, nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("AI-off search status = %d, body = %s, want 503", resp.StatusCode, body)
	}

	scripts := t.TempDir()
	writeFakeScript(t, scripts, "rerank.json", map[string]any{
		"trigger":   "Architecture Decision Record",
		"finalText": `{"hits":[{"id":"22222222-2222-4222-8222-222222222222","rating":"high"},{"id":"11111111-1111-4111-8111-111111111111","rating":"low"}]}`,
	})
	writeFakeScript(t, scripts, "answer.json", map[string]any{
		"trigger":   "supplied ADR search candidates",
		"finalText": "Use [Second](adr://22222222-2222-4222-8222-222222222222).",
	})
	t.Setenv(fakeScriptsEnv, scripts)

	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: fake\nai_enabled: true\n")
	ps.createADRStatus(t, "11111111-1111-4111-8111-111111111111", "Alpha deployment", "Body.\n", "accepted")
	ps.createADRStatus(t, "22222222-2222-4222-8222-222222222222", "Second deployment", "Body.\n", "proposed")

	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/search?q=Why%20deployment%3F&status=accepted&status=proposed", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search status = %d, body = %s", resp.StatusCode, body)
	}
	var result api.SearchADRsBody
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Hits) < 2 || result.Hits[0].ID != "22222222-2222-4222-8222-222222222222" || result.Hits[0].Rating != "high" {
		t.Fatalf("hits = %+v, want the model order and rating", result.Hits)
	}
	if result.Answer == "" {
		t.Fatal("question-shaped query must return an answer")
	}
	if result.EligibleCount != 2 {
		t.Errorf("eligibleCount = %d, want 2 for both repeated status params", result.EligibleCount)
	}

	// A narrower filter changes eligibility, and the scripted rerank output no
	// longer matches the candidate set: the endpoint falls back to cosine
	// order with no ratings and no answer.
	resp, body = doJSON(t, http.MethodGet, ps.srv.URL+"/api/ai/search?q=Why%20deployment%3F&status=accepted", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("narrow search status = %d, body = %s", resp.StatusCode, body)
	}
	var fallback api.SearchADRsBody
	if err := json.Unmarshal(body, &fallback); err != nil {
		t.Fatalf("decode fallback: %v", err)
	}
	if fallback.EligibleCount != 1 || len(fallback.Hits) != 1 {
		t.Fatalf("fallback = %+v, want one accepted hit", fallback)
	}
	if fallback.Hits[0].Rating != "" || fallback.Answer != "" {
		t.Fatalf("fallback = %+v, want no rating and no answer", fallback)
	}
}
