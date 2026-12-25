package adr_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDomainImportsStayPure keeps pkg/adr a pure domain package: parsing,
// validation, lint, and reference rules only. Filesystem, network, and
// confinement primitives live in pkg/adrstore and pkg/fsutil.
func TestDomainImportsStayPure(t *testing.T) {
	denied := map[string]string{
		"os":            "filesystem access",
		"io/fs":         "filesystem access",
		"path/filepath": "filesystem path handling",
		"net/http":      "network access",
		"github.com/romankreisel/decision-forge/pkg/fsutil": "confinement and atomic file I/O",
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		checked++
		for _, spec := range file.Imports {
			imported := strings.Trim(spec.Path.Value, `"`)
			if reason, forbidden := denied[imported]; forbidden {
				t.Errorf("%s imports %q (%s); keep pkg/adr free of infrastructure dependencies", name, imported, reason)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no domain Go files found to check")
	}
}
