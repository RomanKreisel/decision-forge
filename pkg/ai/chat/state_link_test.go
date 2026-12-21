package chat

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

func linkDirectoryForChatTest(t *testing.T, target, link string) {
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

func TestChatRejectsLinkedStateRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	precious := filepath.Join(outside, "transcript.jsonl")
	if err := os.WriteFile(precious, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForChatTest(t, outside, filepath.Join(root, ".decision-forge"))
	service := NewService(root, nil, nil, nil, nil)
	if _, err := service.History(); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("History err = %v, want ErrUnsafePath", err)
	}
	if err := service.Clear(); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("Clear err = %v, want ErrUnsafePath", err)
	}
	if _, err := service.Chat(context.Background(), "hi", nil); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("Chat err = %v, want ErrUnsafePath", err)
	}
	if data, err := os.ReadFile(precious); err != nil || string(data) != "keep" {
		t.Fatalf("outside chat state changed: %q %v", data, err)
	}
}

func TestChatRejectsLinkedChatDirectory(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, ".decision-forge")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	linkDirectoryForChatTest(t, outside, filepath.Join(state, "chat"))
	service := NewService(root, nil, nil, nil, nil)
	if _, err := service.History(); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("History err = %v, want ErrUnsafePath", err)
	}
}
