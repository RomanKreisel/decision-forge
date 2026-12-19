package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkDirectoryForConfigTest(t *testing.T, target, link string) {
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

func TestResolveAdrDirRejectsLinkedADRDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForConfigTest(t, outside, filepath.Join(root, "docs", "adr"))

	if _, _, err := ResolveAdrDir(root, "docs/adr"); err == nil {
		t.Fatal("ResolveAdrDir accepted a symlinked/junctioned adr_dir")
	}
}

func TestLoadRejectsLinkedADRDirectoryAndTemplateDirectory(t *testing.T) {
	t.Run("adr_dir", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		writeConfig(t, root, "version: 1\nadr_dir: docs/adr\n")
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, outside, filepath.Join(root, "docs", "adr"))
		if _, err := Load(root); err == nil {
			t.Fatal("Load accepted a linked adr_dir")
		}
	})

	t.Run("templates", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "docs", "adr"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, outside, filepath.Join(root, "docs", "adr", "templates"))
		writeConfig(t, root, "version: 1\nadr_dir: docs/adr\ntemplates:\n  - name: Default\n    path: templates/adr-template.md\n")
		if _, err := Load(root); err == nil {
			t.Fatal("Load accepted a template path through a linked directory")
		}
	})
}
