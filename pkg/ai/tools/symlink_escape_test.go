package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkDirectoryForTest(t *testing.T, target, link string) {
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

func TestReadProjectFileRejectsInProjectLink(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const content = "IN-PROJECT-SECRET"
	if err := os.WriteFile(filepath.Join(realDir, "doc.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForTest(t, realDir, filepath.Join(root, "linked"))

	registry := NewRegistry(Deps{
		ProjectRoot: func() (string, error) { return root, nil },
	})
	raw, ok := registry.Get(Namespace + "read_project_file")
	if !ok {
		t.Fatal("read_project_file tool is not registered")
	}
	tool := raw.(*Tool)
	result, err := tool.Run(context.Background(), `{"path":"linked/doc.txt"}`)
	if err == nil {
		t.Fatalf("read_project_file followed an in-project link and returned %q", result.Content)
	}
	if strings.Contains(result.Content, content) {
		t.Fatalf("read_project_file leaked content through an in-project link: %q", result.Content)
	}
	if _, err := tool.Run(context.Background(), `{"path":".hidden/file.txt"}`); err == nil {
		t.Fatal("read_project_file accepted a dot-directory component")
	}
	if _, err := tool.Run(context.Background(), `{"path":"secret.txt"}`); err == nil {
		t.Fatal("read_project_file accepted a secret-like file name")
	}
}

func TestReadProjectFileRejectsSymlinkedDirectoryOutsideRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	const secret = "TOP-SECRET-OUTSIDE-PROJECT"
	if err := os.WriteFile(filepath.Join(outside, "outside-data.txt"), []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForTest(t, outside, filepath.Join(root, "linked"))

	registry := NewRegistry(Deps{
		ProjectRoot: func() (string, error) { return root, nil },
	})
	raw, ok := registry.Get(Namespace + "read_project_file")
	if !ok {
		t.Fatal("read_project_file tool is not registered")
	}
	tool := raw.(*Tool)
	result, err := tool.Run(context.Background(), `{"path":"linked/outside-data.txt"}`)
	if err == nil {
		t.Fatalf("read_project_file followed a symlinked directory outside the project root and returned %q", result.Content)
	}
	if strings.Contains(result.Content, secret) {
		t.Fatalf("read_project_file leaked the outside file content: %q", result.Content)
	}
}
