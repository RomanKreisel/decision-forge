package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkDirectoryForAttachmentTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	// Windows blocks symlinks without administrator or Developer Mode, but
	// directory junctions are available to normal users and Go follows them.
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("directory symlinks and junctions are unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func TestAttachmentStoreRejectsSymlinkedOwnerDirectory(t *testing.T) {
	base := t.TempDir()
	attachmentsDir := filepath.Join(base, adrdom.AttachmentsDirName)
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(attachmentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	const outsideContent = "OUTSIDE-ATTACHMENT-CONTENT"
	if err := os.WriteFile(filepath.Join(outside, "data.txt"), []byte(outsideContent), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForAttachmentTest(t, outside, filepath.Join(attachmentsDir, testOwner))

	store := NewAttachmentStore(base, 10*1024*1024)
	_, data, err := store.Get(testOwner, "data.txt")
	if err == nil {
		t.Fatalf("AttachmentStore.Get followed a symlinked owner directory and returned %q", string(data))
	}
	if strings.Contains(string(data), outsideContent) {
		t.Fatalf("AttachmentStore.Get leaked outside content: %q", string(data))
	}
	if _, err := store.Upload(testOwner, "new.bin", []byte("new bytes")); err == nil {
		t.Fatal("AttachmentStore.Upload wrote through a symlinked owner directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.bin")); !os.IsNotExist(err) {
		t.Fatalf("Upload created a file outside the attachments directory: %v", err)
	}
}
