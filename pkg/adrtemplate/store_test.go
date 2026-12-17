package adrtemplate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func defaultStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}
	store := NewStore(dir, []config.TemplateRef{
		{Name: DefaultTemplateName, Path: DefaultTemplatePath},
	})
	return store, dir
}

func TestStore_ReadReturnsDefaultTemplate(t *testing.T) {
	store, _ := defaultStore(t)

	tmpl, err := store.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tmpl.Name != DefaultTemplateName {
		t.Errorf("Name = %q, want %q", tmpl.Name, DefaultTemplateName)
	}
	if tmpl.Path != DefaultTemplatePath {
		t.Errorf("Path = %q, want %q", tmpl.Path, DefaultTemplatePath)
	}
	if string(tmpl.Content) != string(Content) {
		t.Error("Read content differs from the embedded default")
	}
}

func TestStore_ReadMissingFileIsNotFound(t *testing.T) {
	store := NewStore(t.TempDir(), []config.TemplateRef{
		{Name: DefaultTemplateName, Path: DefaultTemplatePath},
	})

	_, err := store.Read()
	if !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("Read error = %v, want ErrTemplateNotFound", err)
	}
}

func TestStore_NoConfiguredTemplateIsNotFound(t *testing.T) {
	store := NewStore(t.TempDir(), nil)

	_, err := store.Read()
	if !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("Read error = %v, want ErrTemplateNotFound", err)
	}
}

func TestStore_WriteRejectsStaleETag(t *testing.T) {
	store, dir := defaultStore(t)

	_, _, err := store.Write([]byte("# changed\n"), "stale")
	if !errors.Is(err, ErrTemplateConflict) {
		t.Fatalf("Write error = %v, want ErrTemplateConflict", err)
	}

	onDisk, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(DefaultTemplatePath)))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(onDisk) != string(Content) {
		t.Error("a rejected write modified the template")
	}
}

func TestStore_WriteAndReset(t *testing.T) {
	store, dir := defaultStore(t)

	current, err := store.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	updated, etag, err := store.Write([]byte("# Changed template\n"), ETag(current.Content))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if updated.Name != DefaultTemplateName {
		t.Errorf("Name = %q, want %q", updated.Name, DefaultTemplateName)
	}
	if etag != ETag([]byte("# Changed template\n")) {
		t.Errorf("ETag = %q, want the content hash", etag)
	}

	onDisk, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(DefaultTemplatePath)))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(onDisk) != "# Changed template\n" {
		t.Errorf("template on disk = %q, want the updated content", onDisk)
	}

	reset, resetETag, err := store.Reset()
	if err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if string(reset.Content) != string(Content) {
		t.Error("Reset did not restore the embedded default content")
	}
	if resetETag != ETag(Content) {
		t.Errorf("Reset ETag = %q, want the default content hash", resetETag)
	}

	onDisk, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(DefaultTemplatePath)))
	if err != nil {
		t.Fatalf("ReadFile after reset: %v", err)
	}
	if string(onDisk) != string(Content) {
		t.Error("Reset did not write the embedded default to disk")
	}
}

func TestStore_RejectsPathOutsideAdrDir(t *testing.T) {
	store := NewStore(t.TempDir(), []config.TemplateRef{
		{Name: "escape", Path: "../outside.md"},
	})

	_, err := store.Read()
	if err == nil {
		t.Fatal("Read succeeded for a template outside the ADR directory")
	}
}
