package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func linkFileForADRTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
}

func TestRewriteReferencesSkipsSymlinkedMarkdown(t *testing.T) {
	dir := t.TempDir()
	const renamedUUID = "33333333-3333-4333-8333-333333333333"
	outside := filepath.Join(t.TempDir(), "outside.md")
	outsideContent := "---\nid: 22222222-2222-4222-8222-222222222222\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Outside\n\n[old](old-name_11111111-1111-4111-8111-111111111111.md)\n"
	if err := os.WriteFile(outside, []byte(outsideContent), 0o644); err != nil {
		t.Fatal(err)
	}
	linkFileForADRTest(t, outside, filepath.Join(dir, "linked_22222222-2222-4222-8222-222222222222.md"))

	var reported []adrdom.Diagnostic
	rewritten, err := rewriteReferences(dir, renamedUUID, "old-name_11111111-1111-4111-8111-111111111111.md", "new-name_"+renamedUUID+".md", func(d adrdom.Diagnostic) {
		reported = append(reported, d)
	})
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}
	if len(rewritten) != 0 {
		t.Fatalf("rewritten = %v, want none", rewritten)
	}
	if len(reported) == 0 || !strings.Contains(reported[0].Message, "read referenced file") {
		t.Fatalf("reported = %+v, want read failure diagnostic", reported)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != outsideContent {
		t.Fatalf("outside file changed: %q %v", data, err)
	}
}

func TestRemoveSidecarsRefusesLinkedCacheDirectories(t *testing.T) {
	for _, tc := range []struct {
		name   string
		subdir string
		infix  string
		remove func(string) error
	}{
		{"embeddings", embeddingSidecarDir, embeddingSidecarInfix, RemoveEmbeddingCacheSidecars},
		{"summaries", summarySidecarDir, summarySidecarInfix, RemoveSummaryCacheSidecars},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			adrPath := filepath.Join(dir, "one_11111111-1111-4111-8111-111111111111.md")
			if err := os.WriteFile(adrPath, []byte("---\nid: 11111111-1111-4111-8111-111111111111\nstatus: accepted\ndate: 2026-01-01\n---\n\n# One\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			precious := filepath.Join(outside, filepath.Base(adrPath)+tc.infix+"model.json")
			if err := os.WriteFile(precious, []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			linkDirectoryForAttachmentTest(t, outside, filepath.Join(dir, tc.subdir))
			if err := tc.remove(adrPath); err != nil {
				t.Fatalf("remove sidecars returned error: %v", err)
			}
			if _, err := os.Stat(precious); err != nil {
				t.Fatalf("outside sidecar was removed through a linked cache dir: %v", err)
			}
		})
	}
}

func TestLoadWithDiagnosticsRejectsLinkedCorpusRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	linkDirectoryForAttachmentTest(t, outside, filepath.Join(root, "adr"))
	repo := NewFSAdrRepository(filepath.Join(root, "adr"))
	if _, _, err := repo.LoadWithDiagnostics(); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("LoadWithDiagnostics err = %v, want ErrUnsafePath", err)
	}
}
