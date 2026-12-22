package adrsummary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/parallel"
)

func withSummaryHook[T any](t *testing.T, target *T, replacement T) {
	t.Helper()
	original := *target
	*target = replacement
	t.Cleanup(func() { *target = original })
}

func sidecarWritePath(path string) bool {
	return strings.Contains(path, string(filepath.Separator)+DirName+string(filepath.Separator))
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseExportModeCoverage(t *testing.T) {
	cases := []struct {
		in      string
		want    ExportMode
		wantErr bool
	}{
		{"off", ExportOff, false},
		{"auto", ExportAuto, false},
		{"require", ExportRequire, false},
		{"", ExportAuto, false},
		{"bogus", "", true},
	}
	for _, tc := range cases {
		got, err := ParseExportMode(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("ParseExportMode(%q) = %q, %v; want %q, err=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestResolveForExportCoverage(t *testing.T) {
	t.Run("missing model", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Missing Model Decision", "Body.")
		service := NewService(dir, "   ", &fakeCompleter{})
		if _, err := service.ResolveForExport(context.Background(), []string{id}, ExportRequire, true); err == nil || !strings.Contains(err.Error(), "no ADR summary model") {
			t.Fatalf("require without model error = %v", err)
		}
		resolution, err := service.ResolveForExport(context.Background(), []string{id}, ExportAuto, true)
		if err != nil || resolution.Used || !strings.Contains(resolution.Reason, "no ADR summary model") {
			t.Fatalf("auto without model = %+v, err=%v", resolution, err)
		}
	})

	t.Run("empty mode and cached summaries", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Cached Decision", "Body.")
		completer := &fakeCompleter{}
		service := NewService(dir, "model", completer)
		if _, err := service.GenerateIDs(context.Background(), []string{id}, true); err != nil {
			t.Fatal(err)
		}
		calls := completer.calls
		resolution, err := service.ResolveForExport(context.Background(), []string{id}, "", true)
		if err != nil || !resolution.Used || resolution.Summaries[id].Summary == "" {
			t.Fatalf("empty-mode resolution = %+v, err=%v", resolution, err)
		}
		if completeness := completer.calls; completeness != calls {
			t.Fatalf("cached resolution called provider: %d -> %d", calls, completeness)
		}
	})

	t.Run("cached root error", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Broken Cache Decision", "Body.")
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("not a directory"), 0o644); err != nil {
			t.Fatal(err)
		}
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.ResolveForExport(context.Background(), nil, ExportAuto, true); err == nil {
			t.Fatal("ResolveForExport accepted a non-directory summary cache root")
		}
	})

	t.Run("generation error", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Provider Failure Decision", "Body.")
		service := NewService(dir, "model", &fakeCompleter{lastError: errors.New("provider down")})
		if _, err := service.ResolveForExport(context.Background(), []string{id}, ExportRequire, true); err == nil || !strings.Contains(err.Error(), "provider down") {
			t.Fatalf("require generation error = %v", err)
		}
		resolution, err := service.ResolveForExport(context.Background(), []string{id}, ExportAuto, true)
		if err != nil || resolution.Used || !strings.Contains(resolution.Reason, "generation failed") {
			t.Fatalf("auto generation error = %+v, err=%v", resolution, err)
		}
	})

	t.Run("incomplete requested ids", func(t *testing.T) {
		dir := t.TempDir()
		_, realID, _ := writeTestADR(t, dir, 0, "Existing Decision", "Body.")
		missingID := "00000000-0000-4000-8000-999999999999"
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.ResolveForExport(context.Background(), []string{realID, missingID}, ExportRequire, false); err == nil || !strings.Contains(err.Error(), missingID) {
			t.Fatalf("require incomplete error = %v", err)
		}
		resolution, err := service.ResolveForExport(context.Background(), []string{realID, missingID}, ExportAuto, false)
		if err != nil || resolution.Used || !strings.Contains(resolution.Reason, "incomplete") {
			t.Fatalf("auto incomplete = %+v, err=%v", resolution, err)
		}
	})

	t.Run("generated summaries used", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Generated Decision", "Body.")
		service := NewService(dir, "model", &fakeCompleter{})
		resolution, err := service.ResolveForExport(context.Background(), []string{id}, ExportAuto, true)
		if err != nil || !resolution.Used || resolution.Summaries[id].Summary == "" || resolution.Reason != "generated summaries" {
			t.Fatalf("generated resolution = %+v, err=%v", resolution, err)
		}
	})
}

func TestCachedAndGenerateIDsErrorCoverage(t *testing.T) {
	t.Run("cached validation error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := NewService(dir, "model", nil).Cached(nil); err == nil {
			t.Fatal("Cached accepted a non-directory cache root")
		}
	})

	t.Run("cached and generate document errors", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		service := NewService(missing, "model", &fakeCompleter{})
		if _, _, err := service.Cached(nil); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Cached missing dir error = %v", err)
		}
		if _, err := service.GenerateIDs(context.Background(), nil, true); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("GenerateIDs missing dir error = %v", err)
		}
	})

	t.Run("generate validation errors", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := NewService(dir, "model", nil).GenerateIDs(context.Background(), nil, true); err == nil {
			t.Fatal("GenerateIDs accepted a nil completer")
		}
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := NewService(dir, "model", &fakeCompleter{}).GenerateIDs(context.Background(), nil, true); err == nil {
			t.Fatal("GenerateIDs accepted a non-directory cache root")
		}
	})

	t.Run("generate reuses cached summaries", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Cached Decision", "Body.")
		completer := &fakeCompleter{}
		service := NewService(dir, "model", completer)
		if _, err := service.GenerateIDs(context.Background(), []string{id}, true); err != nil {
			t.Fatal(err)
		}
		calls := completer.calls
		generated, err := service.GenerateIDs(context.Background(), []string{id}, true)
		if err != nil || generated[id].Summary == "" || completer.calls != calls {
			t.Fatalf("cached GenerateIDs = %+v calls=%d -> %d err=%v", generated, calls, completer.calls, err)
		}
	})

	t.Run("generate provider failure", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Failure Decision", "Body.")
		service := NewService(dir, "model", &fakeCompleter{lastError: errors.New("provider down")})
		if _, err := service.GenerateIDs(context.Background(), []string{id}, true); err == nil || !strings.Contains(err.Error(), "provider down") {
			t.Fatalf("GenerateIDs provider error = %v", err)
		}
	})

	t.Run("generate skips unknown generated ids", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Known Decision", "Body.")
		withSummaryHook(t, &generateSummaryBatch, func(_ *Service, _ context.Context, batch []*document) (map[string]Summary, []*document, error) {
			generated := make(map[string]Summary, len(batch)+1)
			for _, doc := range batch {
				generated[doc.adr.Frontmatter.ID] = Summary{Summary: "known summary"}
			}
			generated["not-in-batch"] = Summary{Summary: "ghost summary"}
			return generated, nil, nil
		})
		service := NewService(dir, "model", &fakeCompleter{})
		generated, err := service.GenerateIDs(context.Background(), []string{id}, true)
		if err != nil || len(generated) != 1 || generated[id].Summary != "known summary" {
			t.Fatalf("GenerateIDs with unknown generated id = %+v, err=%v", generated, err)
		}
	})

	t.Run("generate sidecar write error", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Write Failure Decision", "Body.")
		original := writeFileWithinRoot
		withSummaryHook(t, &writeFileWithinRoot, func(root, path string, data []byte, perm os.FileMode) error {
			if sidecarWritePath(path) {
				return fmt.Errorf("blocked: %w", fsutil.ErrUnsafePath)
			}
			return original(root, path, data, perm)
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.GenerateIDs(context.Background(), []string{id}, true); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("GenerateIDs write error = %v, want ErrUnsafePath", err)
		}
	})

	t.Run("generate stops after cancellation between batches", func(t *testing.T) {
		dir := t.TempDir()
		for i := 0; i < 13; i++ {
			writeTestADR(t, dir, i, fmt.Sprintf("Batch %02d", i), "Body.")
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
			cancel()
			return defaultSummaryResponse(inputs), nil
		}}
		service := NewService(dir, "model", completer)
		if _, err := service.GenerateIDs(ctx, nil, true); err == nil || !strings.Contains(err.Error(), "no summary") {
			t.Fatalf("GenerateIDs after mid-run cancellation error = %v", err)
		}
		if completer.calls != 1 {
			t.Fatalf("completer calls = %d, want one canceled batch", completer.calls)
		}
	})
}

func TestEnrichMissingCorpusErrorCoverage(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	service := NewService(missing, "model", &fakeCompleter{})
	if _, err := service.Enrich(context.Background()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Enrich missing dir error = %v", err)
	}
}

type summaryErrorContext struct {
	context.Context
	done chan struct{}
	err  error
}

func (c *summaryErrorContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *summaryErrorContext) Done() <-chan struct{}       { return c.done }
func (c *summaryErrorContext) Err() error {
	select {
	case <-c.done:
		return c.err
	default:
		return nil
	}
}

func TestEnrichLimitedCachedErrorCoverage(t *testing.T) {
	dir := t.TempDir()
	writeTestADR(t, dir, 0, "Limited Decision", "Body.")
	if err := os.WriteFile(filepath.Join(dir, DirName), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(dir, "model", &fakeCompleter{}).EnrichLimited(context.Background(), 2); err == nil {
		t.Fatal("EnrichLimited accepted an invalid cache root")
	}
}

func TestServiceCoreValidationAndDocumentsCoverage(t *testing.T) {
	t.Run("SetWorkers clamps", func(t *testing.T) {
		service := NewService(t.TempDir(), "model", nil)
		service.SetWorkers(0)
		if service.workers != 1 {
			t.Fatalf("SetWorkers(0) = %d, want 1", service.workers)
		}
		service.SetWorkers(-4)
		if service.workers != 1 {
			t.Fatalf("SetWorkers(-4) = %d, want 1", service.workers)
		}
		service.SetWorkers(3)
		if service.workers != 3 {
			t.Fatalf("SetWorkers(3) = %d, want 3", service.workers)
		}
	})

	t.Run("SidecarStatus errors and missing directory", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Status Decision", "Body.")
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := NewService(dir, "model", nil).SidecarStatus(); err == nil {
			t.Fatal("SidecarStatus accepted a non-directory cache root")
		}

		missing := filepath.Join(t.TempDir(), "missing")
		status, err := NewService(missing, "model", nil).SidecarStatus()
		if err != nil || status.Total != 0 || status.UpToDate != 0 {
			t.Fatalf("SidecarStatus missing dir = %+v, err=%v", status, err)
		}

		readDir := t.TempDir()
		writeTestADR(t, readDir, 0, "Status Read Decision", "Body.")
		original := readFileWithinRoot
		withSummaryHook(t, &readFileWithinRoot, func(root, path string) ([]byte, error) {
			if strings.EqualFold(filepath.Ext(path), ".md") {
				return nil, errors.New("read boom")
			}
			return original(root, path)
		})
		if _, err := NewService(readDir, "model", nil).SidecarStatus(); err == nil || !strings.Contains(err.Error(), "read boom") {
			t.Fatalf("SidecarStatus read error = %v", err)
		}
	})

	t.Run("readDocuments rejects unsafe and invalid entries", func(t *testing.T) {
		t.Run("unsafe read error", func(t *testing.T) {
			dir := t.TempDir()
			writeTestADR(t, dir, 0, "Unsafe Read Decision", "Body.")
			original := readFileWithinRoot
			withSummaryHook(t, &readFileWithinRoot, func(root, path string) ([]byte, error) {
				if strings.EqualFold(filepath.Ext(path), ".md") {
					return nil, fmt.Errorf("unsafe: %w", fsutil.ErrUnsafePath)
				}
				return original(root, path)
			})
			if _, err := readDocuments(dir); err == nil || !strings.Contains(err.Error(), "symlink or junction") {
				t.Fatalf("readDocuments unsafe error = %v", err)
			}
		})

		if _, err := readDocuments(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("readDocuments missing dir error = %v", err)
		}

		skipDir := t.TempDir()
		_, validID, _ := writeTestADR(t, skipDir, 0, "Valid Decision", "Body.")
		if err := os.WriteFile(filepath.Join(skipDir, "README.md"), []byte("readme"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skipDir, "bad.md"), []byte("not an ADR"), 0o644); err != nil {
			t.Fatal(err)
		}
		noID := "---\nstatus: accepted\ndate: 2026-01-01\n---\n\n# No ID\n\nBody.\n"
		if err := os.WriteFile(filepath.Join(skipDir, "noid.md"), []byte(noID), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skipDir, "notes.txt"), []byte("ignored"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(skipDir, "folder.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		documents, err := readDocuments(skipDir)
		if err != nil || len(documents) != 1 || documents[0].adr.Frontmatter.ID != validID {
			t.Fatalf("readDocuments skip = %v, err=%v", documents, err)
		}
	})

	t.Run("directory validation errors", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := validateCacheRoot(notDir); err == nil {
			t.Fatal("validateCacheRoot accepted a file")
		}
		if _, err := readDocuments(notDir); err == nil {
			t.Fatal("readDocuments accepted a file")
		}
	})
}

func TestEnsureGitignoreCoverage(t *testing.T) {
	t.Run("empty path", func(t *testing.T) {
		if err := EnsureGitignore("   "); err == nil || !strings.Contains(err.Error(), "empty") {
			t.Fatalf("EnsureGitignore(empty) = %v", err)
		}
	})

	t.Run("file path", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := EnsureGitignore(notDir); err == nil {
			t.Fatal("EnsureGitignore accepted a file")
		}
	})

	t.Run("lexical parent escape", func(t *testing.T) {
		base := t.TempDir()
		weird := base + string(os.PathSeparator) + "missing" + string(os.PathSeparator) + ".."
		if err := EnsureGitignore(weird); err == nil {
			t.Fatal("EnsureGitignore accepted a path escaping its parent")
		}
	})

	t.Run("missing directory", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		if err := EnsureGitignore(missing); err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("EnsureGitignore(missing) = %v", err)
		}
	})

	t.Run("unreadable gitignore", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".gitignore"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := EnsureGitignore(dir); err == nil || !strings.Contains(err.Error(), "read corpus .gitignore") {
			t.Fatalf("EnsureGitignore directory error = %v", err)
		}
	})

	t.Run("write error", func(t *testing.T) {
		dir := t.TempDir()
		withSummaryHook(t, &writeFileWithinRoot, func(_, _ string, _ []byte, _ os.FileMode) error {
			return errors.New("write boom")
		})
		if err := EnsureGitignore(dir); err == nil || !strings.Contains(err.Error(), "write corpus .gitignore") {
			t.Fatalf("EnsureGitignore write error = %v", err)
		}
	})

	t.Run("preserves existing content without trailing newline", func(t *testing.T) {
		dir := t.TempDir()
		ignorePath := filepath.Join(dir, ".gitignore")
		if err := os.WriteFile(ignorePath, []byte("local/"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := EnsureGitignore(dir); err != nil {
			t.Fatal(err)
		}
		content := string(mustRead(t, ignorePath))
		if !strings.Contains(content, "local/\n\n# DecisionForge LLM ADR summary sidecars\n"+IgnorePattern+"\n") {
			t.Fatalf("EnsureGitignore content = %q", content)
		}
	})
}

func TestSidecarPathAndReadWriteCoverage(t *testing.T) {
	t.Run("empty model slug", func(t *testing.T) {
		adrPath := filepath.Join(t.TempDir(), "adr.md")
		if got := sidecarPath(adrPath, "!!!"); !strings.Contains(got, ".summary.model-") {
			t.Fatalf("sidecarPath empty slug = %q", got)
		}
		if got := previewSidecarPath(adrPath, "!!!"); !strings.Contains(got, ".preview.model-") {
			t.Fatalf("previewSidecarPath empty slug = %q", got)
		}
	})

	t.Run("read sidecar failures", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := readSidecar(notDir, filepath.Join(notDir, "a.md"), "model", "hash"); ok {
			t.Fatal("readSidecar accepted a file root")
		}
		if _, ok := readPreviewSidecar(notDir, filepath.Join(notDir, "a.md"), "model", "hash"); ok {
			t.Fatal("readPreviewSidecar accepted a file root")
		}

		dir := t.TempDir()
		adrPath := filepath.Join(dir, "a.md")
		if err := os.MkdirAll(filepath.Join(dir, DirName), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sidecarPath(adrPath, "model"), []byte("not json"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := readSidecar(dir, adrPath, "model", "hash"); ok {
			t.Fatal("readSidecar accepted invalid JSON")
		}
		if err := os.WriteFile(previewSidecarPath(adrPath, "model"), []byte("not json"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := readPreviewSidecar(dir, adrPath, "model", "hash"); ok {
			t.Fatal("readPreviewSidecar accepted invalid JSON")
		}

		emptySummary := sidecar{
			SchemaVersion: schemaVersion, Model: "model", PromptHash: summaryPromptHash,
			SHA256: "hash", Summary: "   ",
		}
		writeJSONFile(t, sidecarPath(adrPath, "model"), emptySummary)
		if _, ok := readSidecar(dir, adrPath, "model", "hash"); ok {
			t.Fatal("readSidecar accepted an empty summary")
		}
		emptyPreview := previewSidecar{
			SchemaVersion: schemaVersion, Model: "model", PromptHash: previewPromptHash,
			SHA256: "hash", Preview: "   ",
		}
		writeJSONFile(t, previewSidecarPath(adrPath, "model"), emptyPreview)
		if _, ok := readPreviewSidecar(dir, adrPath, "model", "hash"); ok {
			t.Fatal("readPreviewSidecar accepted an empty preview")
		}
	})

	t.Run("write preview sidecar failures", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writePreviewSidecar(notDir, filepath.Join(notDir, "a.md"), "model", "hash", "Preview."); err == nil {
			t.Fatal("writePreviewSidecar accepted a file root")
		}

		dir := t.TempDir()
		adrPath := filepath.Join(dir, "a.md")
		if err := writePreviewSidecar(dir, adrPath, "model", "hash", "   "); err == nil {
			t.Fatal("writePreviewSidecar accepted an empty preview")
		}

		withSummaryHook(t, &jsonMarshalIndent, func(any, string, string) ([]byte, error) {
			return nil, errors.New("marshal boom")
		})
		if err := writePreviewSidecar(dir, adrPath, "model", "hash", "Preview."); err == nil || !strings.Contains(err.Error(), "encode ADR preview sidecar") {
			t.Fatalf("writePreviewSidecar marshal error = %v", err)
		}
	})

	t.Run("write preview sidecar filesystem failures", func(t *testing.T) {
		dir := t.TempDir()
		adrPath := filepath.Join(dir, "a.md")
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writePreviewSidecar(dir, adrPath, "model", "hash", "Preview."); err == nil {
			t.Fatal("writePreviewSidecar accepted a non-directory cache root")
		}

		checkDir := t.TempDir()
		withSummaryHook(t, &checkPathWithinRoot, func(string, string) (string, error) {
			return "", errors.New("check boom")
		})
		if err := writePreviewSidecar(checkDir, filepath.Join(checkDir, "a.md"), "model", "hash", "Preview."); err == nil || !strings.Contains(err.Error(), "summary sidecar path") {
			t.Fatalf("writePreviewSidecar check error = %v", err)
		}
	})

	t.Run("write sidecar failures", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writeSidecar(notDir, filepath.Join(notDir, "a.md"), "model", "hash", Summary{Summary: "Summary."}); err == nil {
			t.Fatal("writeSidecar accepted a file root")
		}

		dir := t.TempDir()
		adrPath := filepath.Join(dir, "a.md")
		if err := writeSidecar(dir, adrPath, "model", "hash", Summary{Summary: "   "}); err == nil {
			t.Fatal("writeSidecar accepted an empty summary")
		}

		withSummaryHook(t, &jsonMarshalIndent, func(any, string, string) ([]byte, error) {
			return nil, errors.New("marshal boom")
		})
		if err := writeSidecar(dir, adrPath, "model", "hash", Summary{Summary: "Summary."}); err == nil || !strings.Contains(err.Error(), "encode ADR summary sidecar") {
			t.Fatalf("writeSidecar marshal error = %v", err)
		}
	})

	t.Run("write sidecar filesystem failures", func(t *testing.T) {
		dir := t.TempDir()
		adrPath := filepath.Join(dir, "a.md")
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writeSidecar(dir, adrPath, "model", "hash", Summary{Summary: "Summary."}); err == nil {
			t.Fatal("writeSidecar accepted a non-directory cache root")
		}

		checkDir := t.TempDir()
		withSummaryHook(t, &checkPathWithinRoot, func(string, string) (string, error) {
			return "", errors.New("check boom")
		})
		if err := writeSidecar(checkDir, filepath.Join(checkDir, "a.md"), "model", "hash", Summary{Summary: "Summary."}); err == nil || !strings.Contains(err.Error(), "summary sidecar path") {
			t.Fatalf("writeSidecar check error = %v", err)
		}
	})

	t.Run("ensure sidecar directory branches", func(t *testing.T) {
		notDir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ensureSidecarDir(notDir, filepath.Join(notDir, "a.md")); err == nil {
			t.Fatal("ensureSidecarDir accepted a file root")
		}

		blocked := t.TempDir()
		if err := os.WriteFile(filepath.Join(blocked, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ensureSidecarDir(blocked, filepath.Join(blocked, "a.md")); err == nil {
			t.Fatal("ensureSidecarDir accepted a file cache root")
		}

		failing := t.TempDir()
		t.Run("mkdir failure", func(t *testing.T) {
			withSummaryHook(t, &mkdirAllWithinRoot, func(string, string, os.FileMode) error {
				return errors.New("mkdir boom")
			})
			if _, err := ensureSidecarDir(failing, filepath.Join(failing, "a.md")); err == nil || !strings.Contains(err.Error(), "mkdir boom") {
				t.Fatalf("ensureSidecarDir mkdir error = %v", err)
			}
		})

		original := mkdirAllWithinRoot
		vanishing := t.TempDir()
		t.Run("revalidation failure", func(t *testing.T) {
			withSummaryHook(t, &mkdirAllWithinRoot, func(root, dir string, perm os.FileMode) error {
				if err := original(root, dir, perm); err != nil {
					return err
				}
				if err := os.RemoveAll(dir); err != nil {
					return err
				}
				return os.WriteFile(dir, []byte("file"), 0o644)
			})
			if _, err := ensureSidecarDir(vanishing, filepath.Join(vanishing, "a.md")); err == nil {
				t.Fatal("ensureSidecarDir did not revalidate the created directory")
			}
		})

		noop := t.TempDir()
		t.Run("directory not created", func(t *testing.T) {
			withSummaryHook(t, &mkdirAllWithinRoot, func(string, string, os.FileMode) error {
				return nil
			})
			if _, err := ensureSidecarDir(noop, filepath.Join(noop, "a.md")); err == nil || !strings.Contains(err.Error(), "was not created") {
				t.Fatalf("ensureSidecarDir missing creation error = %v", err)
			}
		})
	})
}

func TestPreviewErrorBranchesCoverage(t *testing.T) {
	t.Run("read documents error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		service := NewService(missing, "model", &fakeCompleter{})
		id := "00000000-0000-4000-8000-000000000001"
		if _, err := service.Preview(context.Background(), id); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Preview missing dir error = %v", err)
		}
	})

	t.Run("encode input error", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Encode Failure Decision", "Body.")
		withSummaryHook(t, &jsonMarshal, func(any) ([]byte, error) {
			return nil, errors.New("marshal boom")
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.Preview(context.Background(), id); err == nil || !strings.Contains(err.Error(), "encode ADR preview input") {
			t.Fatalf("Preview encode error = %v", err)
		}
	})

	t.Run("sidecar write error", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Write Failure Decision", "Body.")
		completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
			return "A generated preview.", nil
		}}
		original := writeFileWithinRoot
		withSummaryHook(t, &writeFileWithinRoot, func(root, path string, data []byte, perm os.FileMode) error {
			if sidecarWritePath(path) {
				return fmt.Errorf("blocked: %w", fsutil.ErrUnsafePath)
			}
			return original(root, path, data, perm)
		})
		service := NewService(dir, "model", completer)
		if _, err := service.Preview(context.Background(), id); !errors.Is(err, fsutil.ErrUnsafePath) || !strings.Contains(err.Error(), "write ADR preview sidecar") {
			t.Fatalf("Preview sidecar write error = %v", err)
		}
	})
}

func TestRecalculateAndEnrichCoverageBranches(t *testing.T) {
	t.Run("RecalculateOne validation error", func(t *testing.T) {
		dir := t.TempDir()
		path, _, _ := writeTestADR(t, dir, 0, "Recalculate Validation Decision", "Body.")
		if err := os.WriteFile(filepath.Join(dir, DirName), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.RecalculateOne(context.Background(), path); err == nil {
			t.Fatal("RecalculateOne accepted a non-directory cache root")
		}
	})

	t.Run("RecalculateOne gitignore error", func(t *testing.T) {
		dir := t.TempDir()
		path, _, _ := writeTestADR(t, dir, 0, "Recalculate Ignore Decision", "Body.")
		if err := os.Mkdir(filepath.Join(dir, ".gitignore"), 0o755); err != nil {
			t.Fatal(err)
		}
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.RecalculateOne(context.Background(), path); err == nil || !strings.Contains(err.Error(), "prepare summary sidecars") {
			t.Fatalf("RecalculateOne ignore error = %v", err)
		}
	})

	t.Run("RecalculateOne unusable generation result", func(t *testing.T) {
		dir := t.TempDir()
		path, _, _ := writeTestADR(t, dir, 0, "Recalculate Unusable Decision", "Body.")
		withSummaryHook(t, &generateSummaryBatch, func(*Service, context.Context, []*document) (map[string]Summary, []*document, error) {
			return map[string]Summary{"other": {Summary: "other summary"}}, nil, nil
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.RecalculateOne(context.Background(), path); err == nil || !strings.Contains(err.Error(), "no usable") {
			t.Fatalf("RecalculateOne unusable error = %v", err)
		}
	})

	t.Run("RecalculateOne write error", func(t *testing.T) {
		dir := t.TempDir()
		path, _, _ := writeTestADR(t, dir, 0, "Recalculate Write Decision", "Body.")
		original := writeFileWithinRoot
		withSummaryHook(t, &writeFileWithinRoot, func(root, dest string, data []byte, perm os.FileMode) error {
			if sidecarWritePath(dest) {
				return errors.New("write boom")
			}
			return original(root, dest, data, perm)
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.RecalculateOne(context.Background(), path); err == nil || !strings.Contains(err.Error(), "write summary sidecar") {
			t.Fatalf("RecalculateOne write error = %v", err)
		}
	})

	t.Run("Recalculate write error and cancellation", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Recalculate Error Decision", "Body.")
		original := writeFileWithinRoot
		withSummaryHook(t, &writeFileWithinRoot, func(root, dest string, data []byte, perm os.FileMode) error {
			if sidecarWritePath(dest) {
				return errors.New("write boom")
			}
			return original(root, dest, data, perm)
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.Recalculate(context.Background()); err == nil || !strings.Contains(err.Error(), "write summary sidecar") {
			t.Fatalf("Recalculate write error = %v", err)
		}
	})

	t.Run("Recalculate gitignore error", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Recalculate Ignore Error Decision", "Body.")
		if err := os.Mkdir(filepath.Join(dir, ".gitignore"), 0o755); err != nil {
			t.Fatal(err)
		}
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.Recalculate(context.Background()); err == nil || !strings.Contains(err.Error(), "prepare summary sidecars") {
			t.Fatalf("Recalculate ignore error = %v", err)
		}
	})

	t.Run("Enrich skips writing when gitignore cannot be prepared", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Readonly List Decision", "Body.")
		if err := os.Mkdir(filepath.Join(dir, ".gitignore"), 0o755); err != nil {
			t.Fatal(err)
		}
		completer := &fakeCompleter{}
		service := NewService(dir, "model", completer)
		summaries, written, err := service.EnrichWithProgress(context.Background(), nil)
		if err != nil || len(summaries) != 1 || summaries[id].Summary == "" || written != 0 {
			t.Fatalf("Enrich with unreadable gitignore = %v written=%d err=%v", summaries, written, err)
		}
		if completer.calls != 1 {
			t.Fatalf("completer calls = %d, want 1", completer.calls)
		}
	})

	t.Run("Enrich generate encode error", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Encode Summary Decision", "Body.")
		withSummaryHook(t, &jsonMarshal, func(any) ([]byte, error) {
			return nil, errors.New("marshal boom")
		})
		service := NewService(dir, "model", &fakeCompleter{})
		if _, err := service.Enrich(context.Background()); err == nil || !strings.Contains(err.Error(), "encode ADR summary input") {
			t.Fatalf("Enrich encode error = %v", err)
		}
	})

	t.Run("Enrich context cancellation during provider failure", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Canceled Failure Decision", "Body.")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
			cancel()
			return "", errors.New("provider down")
		}}
		service := NewService(dir, "model", completer)
		if _, err := service.Enrich(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Enrich canceled error = %v, want context.Canceled", err)
		}
	})

	t.Run("Enrich per-ADR fallback cancellation", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Fallback First Decision", "Body.")
		writeTestADR(t, dir, 1, "Fallback Second Decision", "Body.")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
			calls++
			if len(inputs) == 2 {
				return defaultSummaryResponse(inputs[:1]), nil
			}
			if calls < 4 {
				return `{"summaries":[]}`, nil
			}
			cancel()
			return "", errors.New("single failure")
		}}
		service := NewService(dir, "model", completer)
		if _, err := service.Enrich(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Enrich fallback canceled error = %v, want context.Canceled", err)
		}
	})

	t.Run("Enrich success then context cancellation", func(t *testing.T) {
		dir := t.TempDir()
		_, id, _ := writeTestADR(t, dir, 0, "Success Then Canceled Decision", "Body.")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
			cancel()
			return defaultSummaryResponse(inputs), nil
		}}
		service := NewService(dir, "model", completer)
		summaries, err := service.Enrich(ctx)
		if !errors.Is(err, context.Canceled) || summaries[id].Summary == "" {
			t.Fatalf("Enrich success cancellation = %v, err=%v", summaries, err)
		}
	})

	t.Run("Enrich limiter failure cancels sender", func(t *testing.T) {
		dir := t.TempDir()
		for i := 0; i < 13; i++ {
			writeTestADR(t, dir, i, fmt.Sprintf("Limiter %02d", i), "Body.")
		}
		limiter := parallel.New(1)
		limiter <- struct{}{}
		customErr := errors.New("custom limiter failure")
		ctx := &summaryErrorContext{Context: context.Background(), done: make(chan struct{}), err: customErr}
		entered := make(chan struct{}, 1)
		withSummaryHook(t, &batchCanceled, func(context.Context) bool {
			select {
			case entered <- struct{}{}:
			default:
			}
			return false
		})
		completer := &fakeCompleter{}
		service := NewService(dir, "model", completer)
		service.SetLimiter(limiter)
		done := make(chan error, 1)
		go func() {
			_, err := service.Enrich(ctx)
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("summary worker did not start")
		}
		close(ctx.done)
		select {
		case err := <-done:
			if !errors.Is(err, customErr) {
				t.Fatalf("Enrich limiter error = %v, want custom failure", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Enrich did not stop after limiter failure")
		}
		if completer.calls != 0 {
			t.Fatalf("completer calls = %d, want 0", completer.calls)
		}
	})

	t.Run("Enrich worker skips batch canceled before start", func(t *testing.T) {
		dir := t.TempDir()
		writeTestADR(t, dir, 0, "Canceled Before Start Decision", "Body.")
		withSummaryHook(t, &batchCanceled, func(context.Context) bool { return true })
		completer := &fakeCompleter{}
		service := NewService(dir, "model", completer)
		summaries, err := service.Enrich(context.Background())
		if err != nil || len(summaries) != 0 || completer.calls != 0 {
			t.Fatalf("Enrich skipped batch = %v calls=%d err=%v", summaries, completer.calls, err)
		}
	})

	t.Run("Enrich partial batch contract and unknown generated id", func(t *testing.T) {
		dir := t.TempDir()
		_, firstID, _ := writeTestADR(t, dir, 0, "Partial First Decision", "Body.")
		_, secondID, _ := writeTestADR(t, dir, 1, "Partial Second Decision", "Body.")
		withSummaryHook(t, &generateSummaryBatch, func(_ *Service, _ context.Context, batch []*document) (map[string]Summary, []*document, error) {
			generated := map[string]Summary{
				batch[0].adr.Frontmatter.ID: {Summary: "first summary"},
				"not-in-batch":              {Summary: "ghost summary"},
			}
			return generated, batch[1:], nil
		})
		service := NewService(dir, "model", &fakeCompleter{})
		summaries, err := service.Enrich(context.Background())
		var partial *incompleteSummaryBatchError
		if !errors.As(err, &partial) || partial.Requested != 2 || partial.Retries != maxSummaryRetries {
			t.Fatalf("Enrich partial error = %v", err)
		}
		if summaries[firstID].Summary != "first summary" {
			t.Fatalf("summaries = %+v, want first summary", summaries)
		}
		if _, ok := summaries[secondID]; ok {
			t.Fatalf("summaries unexpectedly include pending ADR: %+v", summaries)
		}
	})
}

func TestParseGeneratedAndHelpersCoverage(t *testing.T) {
	doc := func(id string) *document {
		return &document{adr: &adr.ADR{Frontmatter: adr.Frontmatter{ID: id}}}
	}
	batch := []*document{doc("d1"), doc("d2")}

	if _, err := parseGenerated("{bad json}", batch); err == nil || !strings.Contains(err.Error(), "decode ADR summaries") {
		t.Fatalf("parseGenerated decode error = %v", err)
	}

	got, err := parseGenerated(`{"summaries":[{"id":"ghost","summary":"x"},{"id":"d1","summary":"   "},{"id":"d2","summary":"ok"},{"id":"d2","summary":"duplicate"}]}`, batch)
	if err != nil || len(got) != 1 || got["d2"].Summary != "ok" {
		t.Fatalf("parseGenerated mixed entries = %+v, err=%v", got, err)
	}

	if _, err := parseGenerated(`{"summaries":[{"id":"ghost","summary":"x"},{"id":"d1","summary":"  "}]}`, []*document{doc("d1")}); err == nil || !strings.Contains(err.Error(), "no usable") {
		t.Fatalf("parseGenerated no usable error = %v", err)
	}

	fenced := "```json\n{\"summaries\":[{\"id\":\"d1\",\"summary\":\"fenced\"}]}\n```"
	got, err = parseGenerated(fenced, []*document{doc("d1")})
	if err != nil || got["d1"].Summary != "fenced" {
		t.Fatalf("parseGenerated fenced = %+v, err=%v", got, err)
	}
	if extractJSON("no JSON here") != "" {
		t.Fatal("extractJSON returned data for text without braces")
	}

	if got := truncateRunes("abcdef", 3); got != "abc…" {
		t.Fatalf("truncateRunes = %q, want abc…", got)
	}

	effective := &document{adr: &adr.ADR{Body: strings.Repeat("x", maxBatchChars+1)}}
	small := &document{adr: &adr.ADR{Body: "y"}}
	batches := batchDocuments([]*document{effective, small})
	if len(batches) != 2 || len(batches[0]) != 1 || len(batches[1]) != 1 {
		t.Fatalf("batchDocuments large body = %d batches", len(batches))
	}

	setCompleterSession(nil, "session")
	setCompleterSession(&fakeCompleter{}, "")
}
