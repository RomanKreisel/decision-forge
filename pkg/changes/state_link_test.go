package changes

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

func linkDirForChangesTest(t *testing.T, target, link string) {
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

func TestChangeStoreRejectsLinkedStateRoots(t *testing.T) {
	t.Run("linked state dir", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		linkDirForChangesTest(t, outside, filepath.Join(root, StateDir))
		store := NewStore(root)
		if _, err := store.ListChains(); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("ListChains err = %v, want ErrUnsafePath", err)
		}
		chain := &Chain{ID: "chain-1"}
		if err := store.SaveChain(chain); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("SaveChain err = %v, want ErrUnsafePath", err)
		}
		if err := EnsureIgnoreRule(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("EnsureIgnoreRule err = %v, want ErrUnsafePath", err)
		}
	})

	t.Run("linked chat dir", func(t *testing.T) {
		root := t.TempDir()
		state := filepath.Join(root, StateDir)
		if err := os.MkdirAll(state, 0o755); err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		linkDirForChangesTest(t, outside, filepath.Join(state, chatStateDir))
		store := NewStore(root)
		if _, err := store.ListChains(); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("ListChains err = %v, want ErrUnsafePath", err)
		}
		if err := store.SettleAll(); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("SettleAll err = %v, want ErrUnsafePath", err)
		}
		if err := store.MigrateLegacy(root, nil); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("MigrateLegacy err = %v, want ErrUnsafePath", err)
		}
	})

	t.Run("linked gitignore", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), ".gitignore")
		if err := os.WriteFile(outside, []byte("# outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, ".gitignore")); err != nil {
			t.Skipf("file symlinks are unavailable: %v", err)
		}
		if err := EnsureIgnoreRule(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("EnsureIgnoreRule err = %v, want ErrUnsafePath", err)
		}
		if data, err := os.ReadFile(outside); err != nil || string(data) != "# outside\n" {
			t.Fatalf("outside .gitignore changed: %q %v", data, err)
		}
	})
}
