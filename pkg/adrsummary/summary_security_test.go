package adrsummary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func linkDirectoryForSummaryTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("directory symlinks and junctions are unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func TestSummaryServiceRejectsSymlinkedSummariesRoot(t *testing.T) {
	dir := t.TempDir()
	path, _, content := writeTestADR(t, dir, 0, "Outside Cache", "Use SQLite.")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "precious.dat"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	digest := sha256.Sum256(content)
	external := sidecar{
		SchemaVersion: schemaVersion, Model: "test/model", PromptHash: summaryPromptHash,
		SHA256: hex.EncodeToString(digest[:]), GeneratedAt: time.Now().UTC(),
		Summary: "OUTSIDE-CACHED-SUMMARY",
	}
	encoded, err := json.MarshalIndent(external, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, filepath.Base(sidecarPath(path, "test/model"))), append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForSummaryTest(t, outside, filepath.Join(dir, DirName))

	completer := &fakeCompleter{}
	service := NewService(dir, "test/model", completer)
	if _, err := service.Enrich(context.Background()); err == nil {
		t.Fatal("Enrich accepted a symlinked .summaries root")
	}
	if completer.calls != 0 {
		t.Fatalf("Enrich called the provider after rejecting the symlinked .summaries root: %d calls", completer.calls)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "precious.dat" && !strings.Contains(entry.Name(), filepath.Base(sidecarPath(path, "test/model"))) {
			t.Fatalf("Enrich wrote a file into the linked outside directory: %s", entry.Name())
		}
	}
	if _, err := service.Recalculate(context.Background()); err == nil {
		t.Fatal("Recalculate succeeded with a symlinked .summaries root")
	}
}

func TestPreviewRejectsSymlinkedSummariesRoot(t *testing.T) {
	dir := t.TempDir()
	writeTestADR(t, dir, 0, "Preview Outside", "Use SQLite.")
	outside := t.TempDir()
	linkDirectoryForSummaryTest(t, outside, filepath.Join(dir, DirName))
	completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "A generated preview.", nil
	}}
	service := NewService(dir, "test/model", completer)
	id := "00000000-0000-4000-8000-000000000001"
	if _, err := service.Preview(context.Background(), id); err == nil {
		t.Fatal("Preview accepted a symlinked .summaries root")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("Preview wrote into the linked outside directory: %v", entries)
	}
}

func TestSummarySidecarIncludesPromptHashAndInvalidatesOnChange(t *testing.T) {
	dir := t.TempDir()
	path, id, _ := writeTestADR(t, dir, 0, "Prompt Identity", "Use SQLite.")
	completer := &fakeCompleter{}
	service := NewService(dir, "test/model", completer)
	if _, err := service.EnsureFor(context.Background(), []string{id}); err != nil {
		t.Fatalf("EnsureFor: %v", err)
	}
	sidecarFile := sidecarPath(path, "test/model")
	data, err := os.ReadFile(sidecarFile)
	if err != nil {
		t.Fatal(err)
	}
	var cached sidecar
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	if cached.PromptHash == "" || cached.PromptHash != summaryPromptHash {
		t.Fatalf("sidecar promptHash = %q, want %q", cached.PromptHash, summaryPromptHash)
	}
	cached.PromptHash = "stale-prompt-hash"
	encoded, err := json.MarshalIndent(cached, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecarFile, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.EnsureFor(context.Background(), []string{id}); err != nil {
		t.Fatalf("second EnsureFor: %v", err)
	}
	if completer.calls != 2 {
		t.Fatalf("completer calls = %d, want cache invalidation after prompt hash change", completer.calls)
	}
	rewritten, err := os.ReadFile(sidecarFile)
	if err != nil {
		t.Fatal(err)
	}
	var after sidecar
	if err := json.Unmarshal(rewritten, &after); err != nil {
		t.Fatal(err)
	}
	if after.PromptHash != summaryPromptHash {
		t.Fatalf("rewritten promptHash = %q, want %q", after.PromptHash, summaryPromptHash)
	}
}

func TestPreviewSidecarIncludesPromptHashAndInvalidatesOnChange(t *testing.T) {
	dir := t.TempDir()
	path, id, _ := writeTestADR(t, dir, 0, "Preview Identity", "Use SQLite.")
	completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "A generated preview.", nil
	}}
	service := NewService(dir, "test/model", completer)
	if _, err := service.Preview(context.Background(), id); err != nil {
		t.Fatalf("Preview: %v", err)
	}
	sidecarFile := previewSidecarPath(path, "test/model")
	data, err := os.ReadFile(sidecarFile)
	if err != nil {
		t.Fatal(err)
	}
	var cached previewSidecar
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	if cached.PromptHash != previewPromptHash {
		t.Fatalf("preview promptHash = %q, want %q", cached.PromptHash, previewPromptHash)
	}
	cached.PromptHash = "stale-prompt-hash"
	encoded, err := json.MarshalIndent(cached, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecarFile, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Preview(context.Background(), id); err != nil {
		t.Fatalf("second Preview: %v", err)
	}
	if completer.calls != 2 {
		t.Fatalf("completer calls = %d, want cache invalidation after prompt hash change", completer.calls)
	}
}
