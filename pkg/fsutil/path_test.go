package fsutil

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkDirectoryForPathTest(t *testing.T, target, link string) {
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

func TestCheckPathWithinRootRejectsLinkedDirectory(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForPathTest(t, outside, filepath.Join(root, "linked"))

	if _, _, err := ResolveDirWithinRoot(root, filepath.Join(root, "linked")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveDirWithinRoot linked dir err = %v, want ErrUnsafePath", err)
	}
	if _, err := ResolveFileWithinRoot(root, filepath.Join(root, "linked", "secret.txt")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveFileWithinRoot through linked dir err = %v, want ErrUnsafePath", err)
	}
	// A missing tail below a linked parent must not be treated as safe either.
	if _, _, err := ResolveDirWithinRoot(root, filepath.Join(root, "linked", "new")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveDirWithinRoot missing tail through link err = %v, want ErrUnsafePath", err)
	}
}

func TestResolveDirWithinRootAllowsRealAndMissingDirectories(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, exists, err := ResolveDirWithinRoot(root, realDir); err != nil || !exists {
		t.Fatalf("ResolveDirWithinRoot real dir = exists %v err %v", exists, err)
	}
	if _, exists, err := ResolveDirWithinRoot(root, filepath.Join(root, "next", "adr")); err != nil || exists {
		t.Fatalf("ResolveDirWithinRoot missing dir = exists %v err %v", exists, err)
	}
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveDirWithinRoot(root, file); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveDirWithinRoot file err = %v, want ErrUnsafePath", err)
	}
	if _, err := ResolveFileWithinRoot(root, file); err != nil {
		t.Fatalf("ResolveFileWithinRoot regular file err = %v", err)
	}
	if _, err := ResolveFileWithinRoot(root, filepath.Join(root, "missing", "file.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ResolveFileWithinRoot missing err = %v, want os.ErrNotExist", err)
	}
	if !IsWithinDir(root, realDir) || IsWithinDir(root, filepath.Join(root, "..", "outside")) {
		t.Fatal("IsWithinDir returned unexpected result")
	}
}
