package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteIfChangedAndStableReadWithinRoot(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "nested", "file.txt")
	if err := MkdirAllWithinRoot(root, filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	changed, err := WriteFileIfChangedWithinRoot(root, path, []byte("one"), 0o644)
	if err != nil || !changed {
		t.Fatalf("first WriteFileIfChangedWithinRoot = %v, %v", changed, err)
	}
	changed, err = WriteFileIfChangedWithinRoot(root, path, []byte("one"), 0o644)
	if err != nil || changed {
		t.Fatalf("unchanged WriteFileIfChangedWithinRoot = %v, %v", changed, err)
	}
	changed, err = WriteFileIfChangedWithinRoot(root, path, []byte("two"), 0o644)
	if err != nil || !changed {
		t.Fatalf("changed WriteFileIfChangedWithinRoot = %v, %v", changed, err)
	}
	if _, err := WriteFileIfChangedWithinRoot(root, filepath.Join(root, "..", "escape.txt"), []byte("x"), 0o644); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("escape error = %v, want ErrUnsafePath", err)
	}

	data, info, err := ReadFileStableWithinRoot(root, path, 100)
	if err != nil || string(data) != "two" || info == nil || info.Size() != 3 {
		t.Fatalf("ReadFileStableWithinRoot = %q %v %v", data, info, err)
	}
	if _, _, err := ReadFileStableWithinRoot(root, path, 2); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("over-limit stable read = %v, want ErrFileTooLarge", err)
	}
	if _, _, err := ReadFileStableWithinRoot(root, root, 100); err == nil {
		t.Fatal("directory stable read succeeded")
	}
	if _, _, err := ReadFileStableWithinRoot(root, filepath.Join(root, "missing.txt"), 100); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing stable read = %v, want os.ErrNotExist", err)
	}

	if data, err := ReadFileLimitWithinRoot(root, path, 0); err != nil || string(data) != "two" {
		t.Fatalf("unlimited ReadFileLimitWithinRoot = %q %v", data, err)
	}
	if _, err := ReadFileLimitWithinRoot(root, path, 1); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("ReadFileLimitWithinRoot over limit = %v", err)
	}
}

func TestResolveLinkedDirAndAllowMissing(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(filepath.Join(realDir, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, "file.txt")
	if err := os.WriteFile(file, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveLinkedDir(realDir)
	if err != nil || resolved != realDir {
		t.Fatalf("ResolveLinkedDir(real) = %q, %v", resolved, err)
	}
	if _, err := ResolveLinkedDir(file); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveLinkedDir(file) = %v, want ErrUnsafePath", err)
	}
	if _, err := ResolveLinkedDir(filepath.Join(base, "missing")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ResolveLinkedDir(missing) = %v, want ErrUnsafePath", err)
	}

	linkDirectoryForPathTest(t, realDir, filepath.Join(base, "linked"))
	if resolvedLink, err := ResolveLinkedDir(filepath.Join(base, "linked")); err != nil || !strings.HasSuffix(resolvedLink, "real") {
		t.Fatalf("ResolveLinkedDir(link) = %q, %v", resolvedLink, err)
	}
	resolvedMissing, err := ResolvePathAllowMissing(filepath.Join(base, "linked", "future", "dir"))
	if err != nil || resolvedMissing != filepath.Join(realDir, "future", "dir") {
		t.Fatalf("ResolvePathAllowMissing = %q, %v", resolvedMissing, err)
	}
	if resolvedMissing, err := ResolvePathAllowMissing(filepath.Join(base, "absent", "tail")); err != nil || !strings.HasSuffix(resolvedMissing, filepath.Join("absent", "tail")) {
		t.Fatalf("ResolvePathAllowMissing(absent) = %q, %v", resolvedMissing, err)
	}
}

func TestValidateDirNotLinkedAndHidePath(t *testing.T) {
	base := t.TempDir()
	if err := ValidateDirNotLinked(filepath.Join(base, "missing")); err != nil {
		t.Fatalf("ValidateDirNotLinked(missing) = %v", err)
	}
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDirNotLinked(realDir); err != nil {
		t.Fatalf("ValidateDirNotLinked(real) = %v", err)
	}
	file := filepath.Join(base, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDirNotLinked(file); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ValidateDirNotLinked(file) = %v, want ErrUnsafePath", err)
	}
	linkDirectoryForPathTest(t, realDir, filepath.Join(base, "linked"))
	if err := ValidateDirNotLinked(filepath.Join(base, "linked")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ValidateDirNotLinked(link) = %v, want ErrUnsafePath", err)
	}
	HidePath(file)
}

func TestErrBusyFormattingAndUnwrap(t *testing.T) {
	var nilCause *ErrBusy
	if nilCause != nil {
		t.Fatal("unexpected")
	}
	withoutCause := &ErrBusy{Path: "file.txt"}
	if got := withoutCause.Error(); !strings.Contains(got, "file.txt") || !strings.Contains(got, "locked") {
		t.Fatalf("ErrBusy.Error() = %q", got)
	}
	if withoutCause.Unwrap() != nil {
		t.Fatal("Unwrap without cause should be nil")
	}
	cause := errors.New("sharing violation")
	withCause := &ErrBusy{Path: "file.txt", Err: cause}
	if !errors.Is(withCause, cause) || !strings.Contains(withCause.Error(), "sharing violation") {
		t.Fatalf("ErrBusy with cause = %q", withCause.Error())
	}
}
