package export

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
		want string
	}{
		{"project root", project, "project root itself"},
		{"adr dir", adrDir, "ADR directory"},
		{"inside adr dir", filepath.Join(adrDir, "site"), "ADR directory"},
		{"ancestor of adr dir", filepath.Join(project, "docs"), "contains the ADR directory"},
		{"state dir", state, ".decision-forge state directory"},
		{"inside state dir", filepath.Join(state, "site"), ".decision-forge state directory"},
		{"ancestor of project", base, "contains the project root"},
		{"filesystem root", root, "filesystem root"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOutputDir(project, adrDir, tc.out)
			if err == nil {
				t.Fatalf("ValidateOutputDir accepted %s", tc.out)
			}
			if !errors.Is(err, ErrInvalidOption) {
				t.Fatalf("err = %v, want ErrInvalidOption", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want reason containing %q", err, tc.want)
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

func TestValidateOutputDirAllowsProjectSubdirectoriesWithoutLinks(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	adrDir := filepath.Join(project, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{
		filepath.Join(project, "public", "adr"),
		filepath.Join(project, "_site", "adr"),
	} {
		if err := ValidateOutputDir(project, adrDir, out); err != nil {
			t.Fatalf("ValidateOutputDir rejected project subdirectory %s: %v", out, err)
		}
	}
}

func TestValidateOutputDirAllowsProjectSubdirectoryThroughPathAlias(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	project := filepath.Join(real, "project")
	adrDir := filepath.Join(project, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	linkDirectoryForExportTest(t, real, alias)
	aliasedProject := filepath.Join(alias, "project")

	existing := filepath.Join(aliasedProject, "_site", "adr")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOutputDir(project, adrDir, existing); err != nil {
		t.Fatalf("ValidateOutputDir rejected existing aliased project subdirectory: %v", err)
	}
	missing := filepath.Join(aliasedProject, "public", "adr")
	if err := ValidateOutputDir(project, adrDir, missing); err != nil {
		t.Fatalf("ValidateOutputDir rejected missing aliased project subdirectory: %v", err)
	}

	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForExportTest(t, outside, filepath.Join(project, "site"))
	linked := filepath.Join(aliasedProject, "site", "adr")
	err := ValidateOutputDir(project, adrDir, linked)
	if err == nil {
		t.Fatal("ValidateOutputDir accepted a linked subdirectory through the aliased project root")
	}
	if !strings.Contains(err.Error(), "symlink or junction") {
		t.Fatalf("err = %v, want clear symlink/junction reason", err)
	}
}

func TestValidateOutputDirRejectsLinkedSubdirectoryInsideProject(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	adrDir := filepath.Join(project, "docs", "adr")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{adrDir, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkDirectoryForExportTest(t, outside, filepath.Join(project, "site"))
	err := ValidateOutputDir(project, adrDir, filepath.Join(project, "site", "adr"))
	if err == nil {
		t.Fatal("ValidateOutputDir accepted an output path through a link inside the project")
	}
	if !strings.Contains(err.Error(), "symlink or junction") {
		t.Fatalf("err = %v, want clear symlink/junction reason", err)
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
	err := ValidateOutputDir(project, adrDir, link)
	if err == nil {
		t.Fatal("ValidateOutputDir accepted a linked output resolving into adr_dir")
	}
	if !strings.Contains(err.Error(), "real directory") {
		t.Fatalf("err = %v, want clear reason that the output is not a real directory", err)
	}
}

func TestValidateOutputTargetRequiresEmptyOrMissingDirectory(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "missing", "site")
	if err := ValidateOutputTarget(missing, false); err != nil {
		t.Fatalf("ValidateOutputTarget rejected missing output: %v", err)
	}
	empty := filepath.Join(base, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOutputTarget(empty, false); err != nil {
		t.Fatalf("ValidateOutputTarget rejected empty output: %v", err)
	}

	nonEmpty := filepath.Join(base, "nonempty")
	if err := os.MkdirAll(nonEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ValidateOutputTarget(nonEmpty, false)
	if err == nil {
		t.Fatal("ValidateOutputTarget accepted a non-empty directory")
	}
	if !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("err = %v, want ErrInvalidOption", err)
	}
	for _, want := range []string{"not empty", "keep.txt", "empty or new directory"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want reason containing %q", err, want)
		}
	}

	file := filepath.Join(base, "out.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = ValidateOutputTarget(file, false)
	if err == nil {
		t.Fatal("ValidateOutputTarget accepted a regular file")
	}
	if !strings.Contains(err.Error(), "must be a directory") {
		t.Fatalf("err = %v, want clear non-directory reason", err)
	}

	target := filepath.Join(base, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "linked-out")
	linkDirectoryForExportTest(t, target, link)
	err = ValidateOutputTarget(link, false)
	if err == nil {
		t.Fatal("ValidateOutputTarget accepted a linked directory")
	}
	if !strings.Contains(err.Error(), "must be a directory") {
		t.Fatalf("err = %v, want clear linked-directory reason", err)
	}
}

func TestValidateOutputTargetForceReplacesOnlyManagedExport(t *testing.T) {
	base := t.TempDir()
	managed := filepath.Join(base, "managed")
	if err := os.MkdirAll(managed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(managed, "export-manifest.json"), []byte(`{"files":[{"path":"index.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(managed, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOutputTarget(managed, false); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("ValidateOutputTarget without force err = %v, want not-empty reason", err)
	}
	if err := ValidateOutputTarget(managed, true); err != nil {
		t.Fatalf("ValidateOutputTarget with force rejected managed export: %v", err)
	}

	foreign := filepath.Join(base, "foreign")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ValidateOutputTarget(foreign, true)
	if err == nil {
		t.Fatal("ValidateOutputTarget with force accepted a non-managed directory")
	}
	if !strings.Contains(err.Error(), "managed export") {
		t.Fatalf("err = %v, want reason mentioning managed export", err)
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
