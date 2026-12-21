package ops

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func linkDirForOpsTest(t *testing.T, target, link string) {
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

func TestRunInitRejectsLinkedStateRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	linkDirForOpsTest(t, outside, config.ConfigDir(root))
	env, _, _ := fakeEnv(t, root)
	err := RunInit(env, InitOptions{AdrDir: "docs/adr", ProjectRoot: root})
	if !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("RunInit err = %v, want ErrUnsafePath", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "docs", "adr")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("RunInit created the corpus despite rejecting the linked state root: %v", statErr)
	}
	entries, readErr := os.ReadDir(outside)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("RunInit wrote into the linked outside directory: %v", entries)
	}
}

func TestRunInitRejectsLinkedADRDir(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirForOpsTest(t, outside, filepath.Join(root, "docs", "adr"))
	env, _, _ := fakeEnv(t, root)
	err := RunInit(env, InitOptions{AdrDir: "docs/adr", ProjectRoot: root})
	if !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("RunInit err = %v, want ErrUnsafePath", err)
	}
}
