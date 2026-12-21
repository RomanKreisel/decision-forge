package adrsummary

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func linkDirForSummaryTest(t *testing.T, target, link string) {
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

func TestSummaryRejectsLinkedADRPathAndMarkdownEntry(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	adrContent := "---\nid: 11111111-1111-4111-8111-111111111111\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Outside\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(outside, "outside_11111111-1111-4111-8111-111111111111.md"), []byte(adrContent), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirForSummaryTest(t, outside, filepath.Join(dir, "linked"))
	service := NewService(dir, "model", &fakeCompleter{})
	if _, err := service.RecalculateOne(context.Background(), filepath.Join(dir, "linked", "outside_11111111-1111-4111-8111-111111111111.md")); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("RecalculateOne err = %v, want ErrUnsafePath", err)
	}

	linkDir := t.TempDir()
	linkedFile := filepath.Join(linkDir, "linked.md")
	if err := os.Symlink(filepath.Join(outside, "outside_11111111-1111-4111-8111-111111111111.md"), linkedFile); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
	if _, err := readDocuments(linkDir); !errors.Is(err, fsutil.ErrUnsafePath) && !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("readDocuments err = %v, want link refusal", err)
	}
}
