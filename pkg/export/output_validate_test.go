package export

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateOutputDirRejectsProtectedTargets(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	adrDir := filepath.Join(project, "docs", "adr")
	state := filepath.Join(project, ".decision-forge")
	for _, dir := range []string{adrDir, state} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	root := string(filepath.Separator)
	if volume := filepath.VolumeName(base); volume != "" {
		root = volume + string(filepath.Separator)
	}
	cases := []struct {
		name string
		out  string
	}{
		{"project root", project},
		{"inside project", filepath.Join(project, "public")},
		{"adr dir", adrDir},
		{"inside adr dir", filepath.Join(adrDir, "site")},
		{"state dir", state},
		{"inside state dir", filepath.Join(state, "site")},
		{"ancestor of project", base},
		{"filesystem root", root},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateOutputDir(project, adrDir, tc.out); err == nil {
				t.Fatalf("ValidateOutputDir accepted %s", tc.out)
			}
		})
	}
	if err := ValidateOutputDir(project, adrDir, filepath.Join(base, "site")); err != nil {
		t.Fatalf("ValidateOutputDir rejected safe sibling output: %v", err)
	}
	if err := ValidateOutputDir(project, adrDir, filepath.Join(base, "missing", "site")); err != nil {
		t.Fatalf("ValidateOutputDir rejected safe missing output: %v", err)
	}
}

func TestValidateOutputDirRejectsLinkedOutputIntoProject(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	adrDir := filepath.Join(project, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "site")
	linkDirectoryForExportTest(t, adrDir, link)
	if err := ValidateOutputDir(project, adrDir, link); err == nil {
		t.Fatal("ValidateOutputDir accepted a linked output resolving into adr_dir")
	}
}

func TestDirSinkRejectsLinkedRoot(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "out")
	linkDirectoryForExportTest(t, target, link)
	if _, err := NewDirSink(link); err == nil {
		t.Fatal("NewDirSink accepted a linked output root")
	}
}

func TestValidateManagedTargetRejectsLinksAndUnknownFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "export-manifest.json"), []byte(`{"files":[{"path":"index.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateManagedTarget(root); err != nil {
		t.Fatalf("validateManagedTarget valid output: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "foreign.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateManagedTarget(root); err == nil {
		t.Fatal("validateManagedTarget accepted an unknown file")
	}
	if err := os.Remove(filepath.Join(root, "foreign.txt")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "linked.html")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "index.html.linked")); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
	if err := validateManagedTarget(root); err == nil {
		t.Fatal("validateManagedTarget accepted a linked entry")
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "outside" {
		t.Fatalf("outside file changed: %q %v", data, err)
	}
}

func TestValidateOutputDirErrorIsInvalidOption(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	err := ValidateOutputDir(project, filepath.Join(project, "docs", "adr"), project)
	if !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("err = %v, want ErrInvalidOption", err)
	}
}
