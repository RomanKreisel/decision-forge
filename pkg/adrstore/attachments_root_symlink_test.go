package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentStoreRejectsSymlinkedAttachmentsRoot(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "adr")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outside, testOwner), 0o755); err != nil {
		t.Fatal(err)
	}
	const outsideContent = "OUTSIDE-ROOT-ATTACHMENT"
	if err := os.WriteFile(filepath.Join(outside, testOwner, "data.txt"), []byte(outsideContent), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForAttachmentTest(t, outside, filepath.Join(adrDir, adrdom.AttachmentsDirName))

	store := NewAttachmentStore(adrDir, 10*1024*1024)
	_, data, err := store.Get(testOwner, "data.txt")
	if err == nil {
		t.Fatalf("AttachmentStore.Get followed a symlinked attachments root and returned %q", string(data))
	}
	if strings.Contains(string(data), outsideContent) {
		t.Fatalf("AttachmentStore.Get leaked outside content: %q", string(data))
	}
	if _, err := store.Upload(testOwner, "new.bin", []byte("new bytes")); err == nil {
		t.Fatal("AttachmentStore.Upload wrote through a symlinked attachments root")
	}
	if _, err := os.Stat(filepath.Join(outside, testOwner, "new.bin")); !os.IsNotExist(err) {
		t.Fatalf("Upload created a file outside the attachments directory: %v", err)
	}
	if _, err := store.Inventory(); err == nil {
		t.Fatal("AttachmentStore.Inventory accepted a symlinked attachments root")
	}
	if err := store.DeleteAll(testOwner); err == nil {
		t.Fatal("AttachmentStore.DeleteAll accepted a symlinked attachments root")
	}
	if _, err := os.Stat(filepath.Join(outside, testOwner, "data.txt")); err != nil {
		t.Fatalf("DeleteAll removed outside content: %v", err)
	}
}
