package adrstore

import (
	"encoding/base64"
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func pngBytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(testPNG)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	return data
}

const (
	testOwner  = "11111111-1111-4111-8111-111111111111"
	otherOwner = "22222222-2222-4222-8222-222222222222"
)

func TestAttachmentStoreUploadListGet(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 10*1024*1024)

	first, err := store.Upload(testOwner, "Architecture Diagram.PNG", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if first.Filename != "architecture-diagram.png" {
		t.Fatalf("filename = %q", first.Filename)
	}
	if first.Owner != testOwner {
		t.Fatalf("owner = %q", first.Owner)
	}
	if first.Ref() != "adr://attachment/"+testOwner+"/architecture-diagram.png" {
		t.Fatalf("ref = %q", first.Ref())
	}
	if first.Path() != "attachments/"+testOwner+"/architecture-diagram.png" {
		t.Fatalf("path = %q", first.Path())
	}
	if !first.Inline || first.ContentType != "image/png" {
		t.Fatalf("type = %q inline = %v", first.ContentType, first.Inline)
	}

	second, err := store.Upload(testOwner, "Architecture Diagram.PNG", pngBytes(t))
	if err != nil {
		t.Fatalf("second upload: %v", err)
	}
	if second.Filename == first.Filename || !strings.Contains(second.Filename, "-2") {
		t.Fatalf("second filename = %q", second.Filename)
	}

	list, err := store.List(testOwner)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list length = %d", len(list))
	}

	got, data, err := store.Get(testOwner, first.Filename)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Filename != first.Filename || len(data) == 0 {
		t.Fatalf("get returned %+v with %d bytes", got, len(data))
	}
}

func TestAttachmentStoreRejectsOversizeAndEmpty(t *testing.T) {
	dir := t.TempDir()

	store := NewAttachmentStore(dir, 10)
	if _, err := store.Upload(testOwner, "large.png", pngBytes(t)); !errors.Is(err, adrdom.ErrAttachmentTooLarge) {
		t.Fatalf("expected too large, got %v", err)
	}

	store = NewAttachmentStore(dir, 10*1024*1024)
	if _, err := store.Upload(testOwner, "empty.png", nil); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
		t.Fatalf("expected invalid for empty file, got %v", err)
	}
}

func TestAttachmentStoreUnknownBinaryIsDownload(t *testing.T) {
	store := NewAttachmentStore(t.TempDir(), 10*1024*1024)
	got, err := store.Upload(testOwner, "unknown.bin", []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if got.ContentType != "application/octet-stream" || got.Inline {
		t.Fatalf("type = %q inline = %v", got.ContentType, got.Inline)
	}
}

func TestAttachmentStoreOwnershipAndTraversal(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 10*1024*1024)

	stored, err := store.Upload(testOwner, "diagram.png", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, _, err := store.Get(otherOwner, stored.Filename); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("expected not found for wrong owner, got %v", err)
	}
	if _, _, err := store.Get(testOwner, "../secret.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
		t.Fatalf("expected invalid for traversal, got %v", err)
	}
	if _, _, err := store.Get(testOwner, "nested/diagram.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
		t.Fatalf("expected invalid for nested name, got %v", err)
	}

	// The same descriptive name is valid in two owner folders.
	if _, err := store.Upload(otherOwner, "diagram.png", pngBytes(t)); err != nil {
		t.Fatalf("same name in another owner: %v", err)
	}
}

func TestAttachmentStoreMissingDirectoryListsEmpty(t *testing.T) {
	store := NewAttachmentStore(t.TempDir(), 10*1024*1024)
	list, err := store.List(testOwner)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %d", len(list))
	}
}

func TestAttachmentStoreWritesUnderOwnerFolder(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 10*1024*1024)
	stored, err := store.Upload(testOwner, "diagram.png", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, attachmentDirName, testOwner, stored.Filename)); err != nil {
		t.Fatalf("stored file missing: %v", err)
	}
}

func TestAttachmentStoreReplace(t *testing.T) {
	store := NewAttachmentStore(t.TempDir(), 10*1024*1024)
	stored, err := store.Upload(testOwner, "diagram.png", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	replacement := append(pngBytes(t), 0x00)
	replaced, err := store.Replace(testOwner, stored.Filename, replacement)
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if replaced.Filename != stored.Filename || replaced.Hash == stored.Hash || replaced.Size != int64(len(replacement)) {
		t.Fatalf("replace returned %+v", replaced)
	}
	if _, err := store.Replace(testOwner, "missing.png", replacement); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestAttachmentStoreDeleteAndDeleteAll(t *testing.T) {
	store := NewAttachmentStore(t.TempDir(), 10*1024*1024)
	first, err := store.Upload(testOwner, "one.png", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := store.Upload(testOwner, "two.png", pngBytes(t)); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if err := store.Delete(testOwner, first.Filename); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := store.Get(testOwner, first.Filename); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	if err := store.Delete(testOwner, "missing.png"); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	if err := store.DeleteAll(testOwner); err != nil {
		t.Fatalf("delete all: %v", err)
	}
	list, err := store.List(testOwner)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %d", len(list))
	}
}

func TestAttachmentStoreRename(t *testing.T) {
	store := NewAttachmentStore(t.TempDir(), 10*1024*1024)
	stored, err := store.Upload(testOwner, "old.png", pngBytes(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := store.Upload(testOwner, "taken.png", pngBytes(t)); err != nil {
		t.Fatalf("upload: %v", err)
	}
	renamed, err := store.Rename(testOwner, stored.Filename, "New Name.PNG")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.Filename != "new-name.png" {
		t.Fatalf("renamed filename = %q", renamed.Filename)
	}
	if _, _, err := store.Get(testOwner, stored.Filename); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("old name still present: %v", err)
	}
	if _, err := store.Rename(testOwner, renamed.Filename, "taken.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
		t.Fatalf("expected collision, got %v", err)
	}
	if _, err := store.Rename(testOwner, "missing.png", "other.png"); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestAttachmentStoreInventory(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 10*1024*1024)
	if _, err := store.Upload(testOwner, "one.png", pngBytes(t)); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := store.Upload(otherOwner, "two.png", pngBytes(t)); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, attachmentDirName, "legacy.png"), pngBytes(t), 0o644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	inventory, err := store.Inventory()
	if err != nil {
		t.Fatalf("inventory: %v", err)
	}
	if !inventory.Owners[testOwner]["one.png"] || !inventory.Owners[otherOwner]["two.png"] {
		t.Fatalf("owners = %+v", inventory.Owners)
	}
	if len(inventory.Legacy) != 1 || inventory.Legacy[0] != "legacy.png" {
		t.Fatalf("legacy = %+v", inventory.Legacy)
	}
}

func TestAttachmentStoreRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 10*1024*1024)
	ownerDir := filepath.Join(dir, attachmentDirName, testOwner)
	if err := os.MkdirAll(ownerDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	target := filepath.Join(dir, "outside.png")
	if err := os.WriteFile(target, pngBytes(t), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	link := filepath.Join(ownerDir, "link.png")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, _, err := store.Get(testOwner, "link.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
		t.Fatalf("expected invalid for symlink, got %v", err)
	}
}
