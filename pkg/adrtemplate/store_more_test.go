package adrtemplate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestResolveTemplateReturnsConfiguredContent(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "templates", "custom.md")
	if err := os.WriteFile(path, []byte("# Custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	templates := []config.TemplateRef{{Name: "Custom", Path: "templates/custom.md"}}

	resolvedPath, content, err := ResolveTemplate(dir, templates, "Custom")
	if err != nil {
		t.Fatalf("ResolveTemplate: %v", err)
	}
	wantPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	if resolvedPath != wantPath {
		t.Errorf("path = %q, want %q", resolvedPath, wantPath)
	}
	if string(content) != "# Custom\n" {
		t.Errorf("content = %q", content)
	}

	if _, _, err := ResolveTemplate(dir, templates, "Missing"); err == nil {
		t.Fatal("ResolveTemplate succeeded for an unknown template")
	}
	if _, _, err := ResolveTemplate(dir, []config.TemplateRef{{Name: "Escape", Path: "../outside.md"}}, "Escape"); err == nil {
		t.Fatal("ResolveTemplate accepted a template outside the ADR directory")
	}
}

func TestStoreEnsureByNameCreatesOnceWithoutOverwriting(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, []config.TemplateRef{
		{Name: "Custom", Path: "templates/custom.md"},
	})

	if err := store.EnsureByName("Custom"); err != nil {
		t.Fatalf("EnsureByName: %v", err)
	}
	path := filepath.Join(dir, "templates", "custom.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ensured template: %v", err)
	}
	if string(data) != string(Content) {
		t.Error("EnsureByName did not create the embedded default content")
	}

	if err := os.WriteFile(path, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureByName("Custom"); err != nil {
		t.Fatalf("second EnsureByName: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "edited" {
		t.Error("EnsureByName overwrote an existing template")
	}

	if err := store.EnsureByName("Missing"); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("EnsureByName(Missing) error = %v, want ErrTemplateNotFound", err)
	}
}

func TestStoreEnsureByNameRejectsNonRegularTarget(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, []config.TemplateRef{
		{Name: "Custom", Path: "templates/custom.md"},
	})
	if err := os.MkdirAll(filepath.Join(dir, "templates", "custom.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := store.EnsureByName("Custom"); err == nil {
		t.Fatal("EnsureByName accepted a directory as the template file")
	}
}

func TestStorePathByNameReturnsRelativeSlashPath(t *testing.T) {
	store, _ := defaultStore(t)

	path, err := store.PathByName("")
	if err != nil {
		t.Fatalf("PathByName: %v", err)
	}
	if path != DefaultTemplatePath {
		t.Fatalf("PathByName = %q, want %q", path, DefaultTemplatePath)
	}
	if _, err := store.PathByName("Missing"); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("PathByName(Missing) error = %v, want ErrTemplateNotFound", err)
	}
}

func TestStoreCreateAndDeleteByNameWithObserver(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, []config.TemplateRef{
		{Name: "Custom", Path: "templates/custom.md"},
	})
	var events []ContentWrite
	store.SetContentWriteObserver(func(event ContentWrite) {
		events = append(events, event)
	})

	created, etag, err := store.CreateByName("Custom", []byte("# Created\n"))
	if err != nil {
		t.Fatalf("CreateByName: %v", err)
	}
	if created.Name != "Custom" || created.Path != "templates/custom.md" || etag != ETag([]byte("# Created\n")) {
		t.Fatalf("created = %+v etag=%q", created, etag)
	}
	if _, _, err := store.CreateByName("Custom", []byte("again")); !errors.Is(err, ErrTemplateAlreadyExists) {
		t.Fatalf("duplicate CreateByName error = %v, want ErrTemplateAlreadyExists", err)
	}

	if err := store.DeleteByName("Custom", "stale"); !errors.Is(err, ErrTemplateConflict) {
		t.Fatalf("DeleteByName stale error = %v, want ErrTemplateConflict", err)
	}
	if err := store.DeleteByName("Custom", etag); err != nil {
		t.Fatalf("DeleteByName: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "templates", "custom.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("template still exists after delete: %v", err)
	}
	if err := store.DeleteByName("Custom", etag); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("DeleteByName missing error = %v, want ErrTemplateNotFound", err)
	}

	if len(events) != 2 {
		t.Fatalf("observer events = %+v, want create and delete", events)
	}
	if events[0].Name != "Custom" || events[0].Path != "templates/custom.md" || events[0].Deleted || events[0].NewContent != "# Created\n" {
		t.Errorf("create event = %+v", events[0])
	}
	if events[1].Name != "Custom" || events[1].Path != "templates/custom.md" || !events[1].Deleted {
		t.Errorf("delete event = %+v", events[1])
	}
}

func TestStoreSuppressesObserverDuringScopedWrites(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, []config.TemplateRef{
		{Name: DefaultTemplateName, Path: DefaultTemplatePath},
		{Name: "Suppressed", Path: "templates/suppressed.md"},
	})
	var events []ContentWrite
	store.SetContentWriteObserver(func(event ContentWrite) {
		events = append(events, event)
	})

	_, etag, err := store.CreateByNameSuppressed("Suppressed", []byte("# Suppressed\n"))
	if err != nil {
		t.Fatalf("suppressed create: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("observer received %+v while suppressed", events)
	}

	if err := store.DeleteByName("Suppressed", etag); err != nil {
		t.Fatalf("DeleteByName: %v", err)
	}
	if len(events) != 1 || !events[0].Deleted {
		t.Fatalf("observer after unsuppressed delete = %+v, want one delete event", events)
	}

	if _, _, err := store.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("observer after unsuppressed reset = %+v, want two events", events)
	}

	store.SetContentWriteObserver(nil)
	if _, _, err := store.Reset(); err != nil {
		t.Fatalf("Reset with nil observer: %v", err)
	}
}
