package adrsummary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/sessionid"
	"github.com/romankreisel/decision-forge/pkg/parallel"
)

type fakeCompleter struct {
	calls      int
	model      string
	inputs     [][]summaryInput
	respond    func(inputs []summaryInput) (string, error)
	lastError  error
	sessionIDs []string
}

func (f *fakeCompleter) SetSessionID(id string) {
	f.sessionIDs = append(f.sessionIDs, id)
}

func (f *fakeCompleter) CompleteChat(_ context.Context, model string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	f.calls++
	f.model = model
	var inputs []summaryInput
	for _, message := range messages {
		if message.Role == provider.RoleUser {
			_ = json.Unmarshal([]byte(message.Content), &inputs)
		}
	}
	f.inputs = append(f.inputs, inputs)
	if f.lastError != nil {
		return "", provider.Usage{}, f.lastError
	}
	if f.respond != nil {
		text, err := f.respond(inputs)
		return text, provider.Usage{}, err
	}
	return defaultSummaryResponse(inputs), provider.Usage{}, nil
}

func defaultSummaryResponse(inputs []summaryInput) string {
	type generated struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
	}
	response := struct {
		Summaries []generated `json:"summaries"`
	}{Summaries: make([]generated, 0, len(inputs))}
	for _, input := range inputs {
		response.Summaries = append(response.Summaries, generated{
			ID:      input.ID,
			Summary: "Summary of " + input.Title + ".",
		})
	}
	encoded, _ := json.Marshal(response)
	return string(encoded)
}

func writeTestADR(t *testing.T, dir string, index int, title, body string) (string, string, []byte) {
	t.Helper()
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", index+1)
	filename := fmt.Sprintf("%s_%s.md", strings.ToLower(strings.ReplaceAll(title, " ", "-")), id)
	content := fmt.Sprintf("---\nid: %q\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n\n---\n\n# %s\n\n%s\n", id, title, body)
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write ADR: %v", err)
	}
	return path, id, []byte(content)
}

type blockingSummaryCompleter struct {
	mu       sync.Mutex
	active   int
	max      int
	sessions []string
	started  chan struct{}
	release  chan struct{}
}

func (b *blockingSummaryCompleter) SetSessionID(id string) {
	b.mu.Lock()
	b.sessions = append(b.sessions, id)
	b.mu.Unlock()
}

func (b *blockingSummaryCompleter) CompleteChat(ctx context.Context, _ string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	b.mu.Lock()
	b.active++
	if b.active > b.max {
		b.max = b.active
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.active--
		b.mu.Unlock()
	}()
	select {
	case b.started <- struct{}{}:
	case <-ctx.Done():
		return "", provider.Usage{}, ctx.Err()
	}
	select {
	case <-b.release:
	case <-ctx.Done():
		return "", provider.Usage{}, ctx.Err()
	}
	var inputs []summaryInput
	for _, message := range messages {
		if message.Role == provider.RoleUser {
			_ = json.Unmarshal([]byte(message.Content), &inputs)
		}
	}
	return defaultSummaryResponse(inputs), provider.Usage{}, nil
}

func TestEnrichRunsBatchesConcurrentlyWithOneSession(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 30; i++ {
		writeTestADR(t, dir, i, fmt.Sprintf("Decision %02d", i), "Body.")
	}
	completer := &blockingSummaryCompleter{started: make(chan struct{}, 4), release: make(chan struct{})}
	service := NewService(dir, "model", completer)
	service.SetWorkers(4)
	service.SetLimiter(parallel.New(4))

	done := make(chan error, 1)
	go func() {
		_, err := service.Enrich(context.Background())
		done <- err
	}()
	for i := 0; i < 3; i++ {
		select {
		case <-completer.started:
		case <-time.After(15 * time.Second):
			t.Fatal("summary workers did not start concurrently")
		}
	}
	close(completer.release)
	if err := <-done; err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	completer.mu.Lock()
	maxConcurrent := completer.max
	sessions := append([]string(nil), completer.sessions...)
	completer.mu.Unlock()
	if maxConcurrent < 2 {
		t.Fatalf("max concurrent summaries = %d, want at least 2", maxConcurrent)
	}
	if len(sessions) != 1 || sessions[0] == "" {
		t.Fatalf("sessions = %v, want one non-empty shared session", sessions)
	}
}

func TestEnsureForOnlySummarizesRequestedADRs(t *testing.T) {
	dir := t.TempDir()
	firstPath, firstID, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite for storage.")
	secondPath, secondID, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go for the service.")
	thirdPath, thirdID, _ := writeTestADR(t, dir, 2, "Third Decision", "Use Postgres for reporting.")
	completer := &fakeCompleter{}
	service := NewService(dir, "openai/chat-model", completer)

	summaries, err := service.EnsureFor(context.Background(), []string{firstID, thirdID})
	if err != nil {
		t.Fatalf("EnsureFor: %v", err)
	}
	if len(summaries) != 2 || summaries[firstID].Summary == "" || summaries[thirdID].Summary == "" {
		t.Fatalf("summaries = %+v, want only the two requested ADRs", summaries)
	}
	if _, ok := summaries[secondID]; ok {
		t.Fatalf("summaries include the unrequested ADR %s", secondID)
	}
	if completer.calls != 1 || len(completer.inputs[0]) != 2 {
		t.Fatalf("completer calls = %d inputs = %v, want one batch of the two requested ADRs", completer.calls, completer.inputs)
	}
	for _, input := range completer.inputs[0] {
		if input.ID == secondID {
			t.Fatalf("unrequested ADR %s was sent to the provider", secondID)
		}
	}
	if _, err := os.Stat(sidecarPath(firstPath, "openai/chat-model")); err != nil {
		t.Errorf("requested sidecar missing: %v", err)
	}
	if _, err := os.Stat(sidecarPath(thirdPath, "openai/chat-model")); err != nil {
		t.Errorf("requested sidecar missing: %v", err)
	}
	if _, err := os.Stat(sidecarPath(secondPath, "openai/chat-model")); !os.IsNotExist(err) {
		t.Errorf("unrequested sidecar exists or stat failed unexpectedly: %v", err)
	}

	// A later request for the remaining ADR generates only that one.
	if _, err := service.EnsureFor(context.Background(), []string{secondID}); err != nil {
		t.Fatalf("second EnsureFor: %v", err)
	}
	if completer.calls != 2 || len(completer.inputs[1]) != 1 || completer.inputs[1][0].ID != secondID {
		t.Fatalf("second batch = %v (calls %d), want only %s", completer.inputs, completer.calls, secondID)
	}
}

func TestEnsureForRunsBatchesConcurrently(t *testing.T) {
	dir := t.TempDir()
	ids := make([]string, 0, 36)
	for i := 0; i < 36; i++ {
		_, id, _ := writeTestADR(t, dir, i, fmt.Sprintf("Scoped %02d", i), "Body.")
		ids = append(ids, id)
	}
	completer := &blockingSummaryCompleter{started: make(chan struct{}, 4), release: make(chan struct{})}
	service := NewService(dir, "model", completer)
	service.SetWorkers(4)
	service.SetLimiter(parallel.New(4))

	done := make(chan error, 1)
	go func() {
		summaries, err := service.EnsureFor(context.Background(), ids[:30])
		if err == nil && len(summaries) != 30 {
			err = fmt.Errorf("summaries = %d, want 30", len(summaries))
		}
		done <- err
	}()
	for i := 0; i < 3; i++ {
		select {
		case <-completer.started:
		case <-time.After(15 * time.Second):
			t.Fatal("filtered summary workers did not start concurrently")
		}
	}
	close(completer.release)
	if err := <-done; err != nil {
		t.Fatalf("EnsureFor: %v", err)
	}
	completer.mu.Lock()
	maxConcurrent := completer.max
	completer.mu.Unlock()
	if maxConcurrent < 2 {
		t.Fatalf("max concurrent summaries = %d, want at least 2", maxConcurrent)
	}
}

func TestEnrichRetriesOnlyMissingSummaries(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		writeTestADR(t, dir, i, fmt.Sprintf("Retry %02d", i), "Body.")
	}
	attempt := 0
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		attempt++
		if attempt == 1 {
			return defaultSummaryResponse(inputs[:len(inputs)-1]), nil
		}
		return defaultSummaryResponse(inputs), nil
	}}
	summaries, err := NewService(dir, "model", completer).Enrich(context.Background())
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(summaries) != 6 {
		t.Fatalf("summaries = %d, want 6", len(summaries))
	}
	if completer.calls != 2 {
		t.Fatalf("calls = %d, want initial plus one retry", completer.calls)
	}
	if attempt != 2 {
		t.Fatalf("attempts = %d, want 2", attempt)
	}
}

func TestEnrichRetriesStillMissingADRsIndividually(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		writeTestADR(t, dir, i, fmt.Sprintf("Retry %02d", i), "Body.")
	}
	singleCalls := 0
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		if len(inputs) > 1 {
			return defaultSummaryResponse(inputs[:len(inputs)-1]), nil
		}
		singleCalls++
		if singleCalls <= maxSummaryRetries {
			return `{"summaries":[]}`, nil
		}
		return defaultSummaryResponse(inputs), nil
	}}
	summaries, err := NewService(dir, "model", completer).Enrich(context.Background())
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(summaries) != 6 {
		t.Fatalf("summaries = %d, want 6", len(summaries))
	}
	// Three batch attempts (the initial request plus two retries), then one
	// successful single-ADR fallback request.
	if completer.calls != maxSummaryRetries+2 {
		t.Fatalf("calls = %d, want batch retries plus one single-ADR call", completer.calls)
	}
}

func TestEnrichStopsAfterTwoMissingSummaryRetriesAndPerADRFallback(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		writeTestADR(t, dir, i, fmt.Sprintf("Retry %02d", i), "Body.")
	}
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		return defaultSummaryResponse(inputs[:len(inputs)-1]), nil
	}}
	summaries, err := NewService(dir, "model", completer).Enrich(context.Background())
	if err == nil {
		t.Fatal("Enrich succeeded despite a permanently missing summary")
	}
	var partial *incompleteSummaryBatchError
	if !errors.As(err, &partial) {
		t.Fatalf("error = %v, want incompleteSummaryBatchError", err)
	}
	if partial.Requested != 6 || partial.Received != 5 || partial.Retries != maxSummaryRetries {
		t.Fatalf("partial = %+v", partial)
	}
	if len(summaries) != 5 {
		t.Fatalf("summaries = %d, want the 5 accepted summaries", len(summaries))
	}
	if completer.calls != (maxSummaryRetries+1)*2 {
		t.Fatalf("calls = %d, want batch attempts plus per-ADR attempts", completer.calls)
	}
}

func TestEnrichCachesModelSpecificSidecarsAndReusesThem(t *testing.T) {
	dir := t.TempDir()
	firstPath, firstID, firstContent := writeTestADR(t, dir, 0, "First Decision", "Use SQLite for storage.")
	_, secondID, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go for the service.")
	completer := &fakeCompleter{}
	service := NewService(dir, "openai/chat-model", completer)

	summaries, err := service.Enrich(context.Background())
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(summaries) != 2 || summaries[firstID].Summary == "" || summaries[secondID].Summary == "" {
		t.Fatalf("summaries = %+v, want both ADRs", summaries)
	}
	if completer.calls != 1 || len(completer.inputs[0]) != 2 {
		t.Fatalf("completer calls = %d inputs = %v, want one batch of two", completer.calls, completer.inputs)
	}
	wantSession := sessionid.ADRs([]string{firstID, secondID})
	if len(completer.sessionIDs) != 1 || completer.sessionIDs[0] != wantSession {
		t.Fatalf("sessions = %v, want one batch-scoped %q", completer.sessionIDs, wantSession)
	}

	sidecarFile := sidecarPath(firstPath, "openai/chat-model")
	if filepath.Dir(sidecarFile) != filepath.Join(dir, DirName) {
		t.Errorf("sidecar dir = %q, want hidden %s subdirectory", filepath.Dir(sidecarFile), DirName)
	}
	data, err := os.ReadFile(sidecarFile)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var cached sidecar
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatalf("decode sidecar: %v", err)
	}
	digest := sha256.Sum256(firstContent)
	if cached.SchemaVersion != schemaVersion || cached.Model != "openai/chat-model" ||
		cached.SHA256 != hex.EncodeToString(digest[:]) || cached.GeneratedAt.IsZero() ||
		cached.Summary == "" {
		t.Errorf("sidecar metadata = %+v", cached)
	}
	ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), IgnorePattern) {
		t.Errorf(".gitignore = %q, error = %v; want %s", ignore, err, IgnorePattern)
	}

	if _, err := service.Enrich(context.Background()); err != nil {
		t.Fatalf("second Enrich: %v", err)
	}
	if completer.calls != 1 {
		t.Errorf("cached listing made %d provider calls, want 1 total", completer.calls)
	}

	changed := strings.Replace(string(firstContent), "Use SQLite for storage.", "Use Postgres for storage.", 1)
	if err := os.WriteFile(firstPath, []byte(changed), 0o644); err != nil {
		t.Fatalf("update ADR: %v", err)
	}
	if _, err := service.Enrich(context.Background()); err != nil {
		t.Fatalf("third Enrich: %v", err)
	}
	if completer.calls != 2 || len(completer.inputs[1]) != 1 || completer.inputs[1][0].ID != firstID {
		t.Fatalf("changed ADR batch = %v (calls %d), want only the changed ADR", completer.inputs, completer.calls)
	}

	otherModel := NewService(dir, "openai/other-model", completer)
	if _, err := otherModel.Enrich(context.Background()); err != nil {
		t.Fatalf("other-model Enrich: %v", err)
	}
	if completer.calls != 3 || len(completer.inputs[2]) != 2 {
		t.Fatalf("model-change batch = %v (calls %d), want both ADRs", completer.inputs, completer.calls)
	}
	if _, err := os.Stat(sidecarPath(firstPath, "openai/chat-model")); err != nil {
		t.Errorf("old model sidecar was removed: %v", err)
	}
}

func TestEnrichRecognizesKeyedSummaryResponse(t *testing.T) {
	dir := t.TempDir()
	_, firstID, _ := writeTestADR(t, dir, 0, "Keyed Decision", "Body.")
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		return `{"` + inputs[0].ID + `":{"summary":"A keyed summary.","labels":["Keyed Label"]}}`, nil
	}}
	summaries, err := NewService(dir, "model", completer).Enrich(context.Background())
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if summaries[firstID].Summary != "A keyed summary." {
		t.Errorf("summary = %+v", summaries[firstID])
	}
}

func TestEnrichKeepsCachedEntriesWhenGenerationFails(t *testing.T) {
	dir := t.TempDir()
	_, stableID, _ := writeTestADR(t, dir, 0, "Stable Decision", "Stable body.")
	changingPath, changingID, _ := writeTestADR(t, dir, 1, "Changing Decision", "Original body.")
	completer := &fakeCompleter{}
	service := NewService(dir, "model", completer)
	if _, err := service.Enrich(context.Background()); err != nil {
		t.Fatalf("first Enrich: %v", err)
	}

	if err := os.WriteFile(changingPath, []byte(strings.Replace(string(mustRead(t, changingPath)), "Original body.", "Changed body.", 1)), 0o644); err != nil {
		t.Fatalf("change ADR: %v", err)
	}
	completer.lastError = fmt.Errorf("provider down")
	summaries, err := service.Enrich(context.Background())
	if err == nil {
		t.Fatal("Enrich error = nil, want provider failure")
	}
	if _, ok := summaries[changingID]; ok {
		t.Errorf("generated entry for changed ADR present despite provider failure")
	}
	if summaries[stableID].Summary == "" {
		t.Errorf("cached summary for unchanged ADR was dropped: %+v", summaries)
	}
}

func TestEnrichSkipsInvalidProviderOutput(t *testing.T) {
	dir := t.TempDir()
	writeTestADR(t, dir, 0, "Decision", "Body.")
	completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "not JSON at all", nil
	}}
	summaries, err := NewService(dir, "model", completer).Enrich(context.Background())
	if err == nil {
		t.Fatal("Enrich error = nil, want decode failure")
	}
	if len(summaries) != 0 {
		t.Errorf("summaries = %+v, want none", summaries)
	}
	entries, readErr := os.ReadDir(filepath.Join(dir, DirName))
	if readErr == nil && len(entries) > 0 {
		t.Errorf("invalid output wrote %d sidecars", len(entries))
	}
}

func TestEnsureGitignorePreservesExistingRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(path, []byte("# User rule\nlocal/\n/.summaries\n"), 0o644); err != nil {
		t.Fatalf("seed ignore rules: %v", err)
	}
	if err := EnsureGitignore(dir); err != nil {
		t.Fatalf("EnsureGitignore: %v", err)
	}
	content := string(mustRead(t, path))
	if !strings.Contains(content, "# User rule\nlocal/") {
		t.Errorf("existing rules lost:\n%s", content)
	}
	if strings.Count(content, ".summaries") != 1 {
		t.Errorf("summary rule duplicated:\n%s", content)
	}
}

func TestRecalculateRegeneratesCachedSummaries(t *testing.T) {
	dir := t.TempDir()
	writeTestADR(t, dir, 0, "First Decision", "Use SQLite for storage.")
	writeTestADR(t, dir, 1, "Second Decision", "Use Go for the service.")
	completer := &fakeCompleter{}
	service := NewService(dir, "openai/chat-model", completer)

	if _, err := service.Enrich(context.Background()); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if completer.calls != 1 {
		t.Fatalf("Enrich calls = %d, want 1", completer.calls)
	}

	written, err := service.Recalculate(context.Background())
	if err != nil {
		t.Fatalf("Recalculate: %v", err)
	}
	if written != 2 {
		t.Errorf("recalculated %d sidecars, want 2", written)
	}
	if completer.calls != 2 || len(completer.inputs[1]) != 2 {
		t.Fatalf("recalculate batch = %v (calls %d), want all ADRs ignoring the cache", completer.inputs, completer.calls)
	}
}

func TestRecalculateOneWritesOnlyTheGivenADRSidecar(t *testing.T) {
	dir := t.TempDir()
	firstPath, firstID, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite for storage.")
	secondPath, _, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go for the service.")
	completer := &fakeCompleter{}
	service := NewService(dir, "openai/chat-model", completer)

	summary, err := service.RecalculateOne(context.Background(), firstPath)
	if err != nil {
		t.Fatalf("RecalculateOne: %v", err)
	}
	if summary.Summary == "" {
		t.Error("summary is empty")
	}
	if completer.calls != 1 || len(completer.inputs[0]) != 1 || completer.inputs[0][0].ID != firstID {
		t.Fatalf("summary batches = %v (calls %d), want only %s", completer.inputs, completer.calls, firstID)
	}
	if _, err := os.Stat(sidecarPath(firstPath, "openai/chat-model")); err != nil {
		t.Errorf("first sidecar missing: %v", err)
	}
	if _, err := os.Stat(sidecarPath(secondPath, "openai/chat-model")); !os.IsNotExist(err) {
		t.Errorf("second sidecar was written before its ADR: %v", err)
	}
}

func TestRecalculateOneRetriesTransientEmptyResponse(t *testing.T) {
	dir := t.TempDir()
	firstPath, _, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite for storage.")
	attempt := 0
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		attempt++
		if attempt <= maxSummaryRetries {
			return `{"summaries":[]}`, nil
		}
		return defaultSummaryResponse(inputs), nil
	}}
	service := NewService(dir, "openai/chat-model", completer)

	if _, err := service.RecalculateOne(context.Background(), firstPath); err != nil {
		t.Fatalf("RecalculateOne: %v", err)
	}
	if completer.calls != maxSummaryRetries+1 {
		t.Fatalf("calls = %d, want initial request plus %d retries", completer.calls, maxSummaryRetries)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestPreviewCachesOneADRAndReusesIt(t *testing.T) {
	dir := t.TempDir()
	_, id, _ := writeTestADR(t, dir, 0, "Preview Decision", "Use SQLite for storage.")
	completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "The team chose SQLite.\n\nIt keeps deployment local.", nil
	}}
	service := NewService(dir, "openai/chat-model", completer)

	preview, err := service.Preview(context.Background(), id)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview != "The team chose SQLite. It keeps deployment local." {
		t.Fatalf("preview = %q", preview)
	}
	if completer.calls != 1 {
		t.Fatalf("calls = %d, want 1", completer.calls)
	}
	if len(completer.sessionIDs) != 1 || completer.sessionIDs[0] != sessionid.ADR(id) {
		t.Fatalf("sessions = %v, want the ADR-scoped %q", completer.sessionIDs, sessionid.ADR(id))
	}

	second, err := service.Preview(context.Background(), id)
	if err != nil {
		t.Fatalf("Preview (cached): %v", err)
	}
	if second != preview || completer.calls != 1 {
		t.Fatalf("cached preview = %q, calls = %d", second, completer.calls)
	}
}
