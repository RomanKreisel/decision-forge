package uistate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadReturnsDefaultsWhenMissing(t *testing.T) {
	t.Parallel()
	state, err := NewStore(t.TempDir()).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if state != Defaults() {
		t.Fatalf("state = %+v, want %+v", state, Defaults())
	}
}

func TestPatchRoundTripsAndPreservesUnknownKeys(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	original := "# preferences\nfutureField: keep-me\n"
	if err := os.WriteFile(Path(root), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewStore(root)
	state, err := store.Patch(Patch{Theme: new("dark"), ChatMode: new("read"), ReviewMode: new("file"), AdrPreviewCollapsed: new(true), SearchAnswerCollapsed: new(true), AdrTocCollapsed: new(false)})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if state.Theme != "dark" || state.ChatMode != "read" || state.ReviewMode != "file" || !state.AdrPreviewCollapsed || !state.SearchAnswerCollapsed || state.AdrTocCollapsed {
		t.Fatalf("state = %+v, want the patch applied", state)
	}
	if state.Language != DefaultLanguage || state.EditorMode != DefaultEditorMode || state.EditorTab != DefaultEditorTab {
		t.Fatalf("state = %+v, want untouched fields at their defaults", state)
	}
	data, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "futureField: keep-me") {
		t.Errorf("unknown key was dropped:\n%s", data)
	}
	if !strings.Contains(string(data), "theme: dark") {
		t.Errorf("theme was not persisted:\n%s", data)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if reloaded != state {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, state)
	}
}

func TestPatchInvalidValueWritesNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := NewStore(root)
	_, err := store.Patch(Patch{Theme: new("neon")})
	if err == nil {
		t.Fatal("invalid patch must fail")
	}
	if !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("error = %v, want ErrInvalidValue", err)
	}
	if _, statErr := os.Stat(Path(root)); !os.IsNotExist(statErr) {
		t.Fatalf("invalid patch created %s", Path(root))
	}
}

func TestLoadFallsBackToDefaultsForInvalidValues(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "theme: neon\nlanguage: fr\neditorMode: wysiwyg\neditorTab: sidebar\nchatMode: edit\n"
	if err := os.WriteFile(Path(root), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := NewStore(root).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := State{Theme: DefaultTheme, Language: DefaultLanguage, EditorMode: "wysiwyg", EditorTab: DefaultEditorTab, ChatMode: "edit", ReviewMode: DefaultReviewMode, AdrTocCollapsed: true}
	if state != want {
		t.Fatalf("state = %+v, want %+v", state, want)
	}
}

func TestPathIsOutsideTheChatDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if !strings.HasSuffix(Path(root), filepath.Join(".decision-forge", "ui-state.yml")) {
		t.Fatalf("Path = %s, want the project state file", Path(root))
	}
}
