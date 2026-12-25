package adrstore

import (
	"bytes"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSnapshotCacheDetectsSameSizeSameMtimeExternalEdit(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	uuid := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"

	if _, _, err := repo.GetByUUID(uuid); err != nil {
		t.Fatalf("initial GetByUUID: %v", err)
	}
	path, err := repo.FilePath(uuid)
	if err != nil {
		t.Fatalf("FilePath: %v", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	modified := bytes.Replace(data, []byte("Context"), []byte("Changed"), 1)
	if len(modified) != len(data) {
		t.Fatalf("test edit changed size: %d != %d", len(modified), len(data))
	}
	if err := os.WriteFile(path, modified, 0o644); err != nil {
		t.Fatalf("write edit: %v", err)
	}
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatalf("restore mtime: %v", err)
	}

	updated, etag, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID after external edit: %v", err)
	}
	if !strings.Contains(updated.Body, "## Changed") {
		t.Fatalf("cached snapshot did not observe the manual edit: %q", updated.Body)
	}
	if etag != adrdom.ComputeETag(modified) {
		t.Fatalf("ETag = %q, want hash of the edited bytes %q", etag, adrdom.ComputeETag(modified))
	}
}

func TestSnapshotReusesParsedEntryWhileBytesUnchanged(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	first, _, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("LoadWithDiagnostics: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("fixture corpus is empty")
	}
	// The first entry's bytes are captured with its ETag; an unchanged second
	// load returns the same bytes and hash even when mtime granularity is low.
	fp, err := configFileFingerprintForTest(first[0].Path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if time.Since(fp) > time.Minute {
		t.Fatalf("unexpected fixture mtime age: %v", time.Since(fp))
	}
	second, _, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("second LoadWithDiagnostics: %v", err)
	}
	if len(second) != len(first) {
		t.Fatalf("entry count changed without a file edit: %d != %d", len(second), len(first))
	}
	if second[0].etag != first[0].etag || !bytes.Equal(second[0].data, first[0].data) {
		t.Fatal("unchanged bytes produced a different ETag or raw buffer")
	}
}

func configFileFingerprintForTest(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}
