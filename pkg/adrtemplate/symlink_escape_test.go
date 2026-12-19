package adrtemplate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func linkDirectoryForTemplateTest(t *testing.T, target, link string) {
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

func TestTemplateStoreRejectsSymlinkedDirectoryOutsideADRDir(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "adr")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	const outsideContent = "---\nid: <uuid-v4>\nstatus: <status>\ndate: <YYYY-MM-DD>\n---\n\n# <concise statement of what was decided>\n\nOUTSIDE-TEMPLATE-CONTENT\n"
	if err := os.WriteFile(filepath.Join(outside, "adr-template.md"), []byte(outsideContent), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForTemplateTest(t, outside, filepath.Join(adrDir, "templates"))

	store := NewStore(adrDir, []config.TemplateRef{{Name: DefaultTemplateName, Path: DefaultTemplatePath}})
	tpl, err := store.Read()
	if err == nil {
		t.Fatalf("TemplateStore.Read followed a symlinked directory outside adr_dir and returned %q", string(tpl.Content))
	}
	if strings.Contains(string(tpl.Content), "OUTSIDE-TEMPLATE-CONTENT") {
		t.Fatalf("TemplateStore.Read leaked outside content: %q", string(tpl.Content))
	}
}
