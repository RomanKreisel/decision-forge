package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteFileAtomic_WritesContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")

	if err := WriteFileAtomic(path, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "version: 1\n" {
		t.Errorf("content = %q, want %q", got, "version: 1\n")
	}
}

func TestWriteFileAtomic_OverwritesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("old content that is longer\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	if err := WriteFileAtomic(path, []byte("new\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "new\n" {
		t.Errorf("content = %q, want %q", got, "new\n")
	}
}

func TestWriteFileAtomic_LeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	if err := WriteFileAtomic(path, []byte("data\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".df-") && strings.HasSuffix(entry.Name(), ".tmp") {
			t.Errorf("leftover temp file %q", entry.Name())
		}
	}
}

func TestWriteFileAtomic_ModeHonored(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose POSIX permission bits")
	}
	path := filepath.Join(t.TempDir(), "config.yml")

	if err := WriteFileAtomic(path, []byte("data\n"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode = %o, want 600", got)
	}
}

func TestWriteFileAtomic_MissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "config.yml")
	if err := WriteFileAtomic(path, []byte("data\n"), 0o644); err == nil {
		t.Fatal("WriteFileAtomic succeeded for a missing directory")
	}
}

func TestWriteFileIfChanged_SkipsIdenticalContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "openapi.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat before: %v", err)
	}

	changed, err := WriteFileIfChanged(path, []byte("{}\n"), 0o644)
	if err != nil {
		t.Fatalf("WriteFileIfChanged: %v", err)
	}
	if changed {
		t.Error("reported a write for identical content")
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("mtime changed for identical content")
	}
}

func TestWriteFileIfChanged_ReplacesChangedContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "openapi.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	changed, err := WriteFileIfChanged(path, []byte(`{"new":true}`+"\n"), 0o644)
	if err != nil {
		t.Fatalf("WriteFileIfChanged: %v", err)
	}
	if !changed {
		t.Error("reported no write for changed content")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != `{"new":true}`+"\n" {
		t.Errorf("content = %q", got)
	}
}

func TestWriteFileIfChanged_WritesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "openapi.json")

	changed, err := WriteFileIfChanged(path, []byte("data\n"), 0o644)
	if err != nil {
		t.Fatalf("WriteFileIfChanged: %v", err)
	}
	if !changed {
		t.Error("reported no write for a missing file")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "data\n" {
		t.Errorf("content = %q, want %q", got, "data\n")
	}
}

func TestWriteFileIfChanged_PropagatesReadError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	changed, err := WriteFileIfChanged(path, []byte("data\n"), 0o644)
	if err == nil {
		t.Fatal("expected an error when the target is a directory")
	}
	if changed {
		t.Error("reported a write despite the read error")
	}
}
