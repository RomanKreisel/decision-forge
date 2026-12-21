package uistate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func linkDirForUIStateTest(t *testing.T, target, link string) {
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

func TestStateRootLinksFailClosed(t *testing.T) {
	t.Run("linked state dir", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		outsideFile := filepath.Join(outside, "ui-state.yml")
		if err := os.WriteFile(outsideFile, []byte("theme: dark\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkDirForUIStateTest(t, outside, Dir(root))
		store := NewStore(root)
		if _, err := store.Load(); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Load err = %v, want ErrUnsafePath", err)
		}
		theme := "light"
		if _, err := store.Patch(Patch{Theme: &theme}); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Patch err = %v, want ErrUnsafePath", err)
		}
		if data, err := os.ReadFile(outsideFile); err != nil || string(data) != "theme: dark\n" {
			t.Fatalf("outside ui-state changed: %q %v", data, err)
		}
	})

	t.Run("linked ui-state file", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(Dir(root), 0o755); err != nil {
			t.Fatal(err)
		}
		outsideFile := filepath.Join(t.TempDir(), "ui-state.yml")
		if err := os.WriteFile(outsideFile, []byte("theme: dark\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outsideFile, Path(root)); err != nil {
			t.Skipf("file symlinks are unavailable: %v", err)
		}
		store := NewStore(root)
		if _, err := store.Load(); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Load err = %v, want ErrUnsafePath", err)
		}
		theme := "light"
		if _, err := store.Patch(Patch{Theme: &theme}); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Patch err = %v, want ErrUnsafePath", err)
		}
		if data, err := os.ReadFile(outsideFile); err != nil || string(data) != "theme: dark\n" {
			t.Fatalf("outside ui-state changed: %q %v", data, err)
		}
	})
}
