package fsutil_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// deniedCalls maps an import path to the package-level functions that must not
// be called outside pkg/fsutil and the reviewed allowlist. Every runtime file
// access goes through the root-scoped helpers in pkg/fsutil so confinement is
// enforced mechanically rather than per call site.
var deniedCalls = map[string]map[string]bool{
	"os": {
		"ReadFile": true, "WriteFile": true, "Open": true, "OpenFile": true,
		"Create": true, "CreateTemp": true, "MkdirTemp": true, "Mkdir": true,
		"MkdirAll": true, "Stat": true, "Lstat": true, "ReadDir": true,
		"Remove": true, "RemoveAll": true, "Rename": true, "Chmod": true,
		"Chown": true, "Truncate": true, "Symlink": true, "Readlink": true,
		"Link": true, "EvalSymlinks": true, "DirFS": true, "Chdir": true,
	},
	"io/ioutil": {
		"ReadFile": true, "WriteFile": true, "ReadDir": true, "TempFile": true,
		"TempDir": true,
	},
	"path/filepath": {
		"Walk": true, "WalkDir": true, "Glob": true,
	},
	"io/fs": {
		"WalkDir": true,
	},
	"net/http": {
		"Dir": true, "FileServer": true,
	},
}

// guardAllowlist lists reviewed non-test files that may call raw filesystem
// operations, each with the reason it is outside the project-confinement rule.
var guardAllowlist = map[string]string{
	"pkg/version/gen.go":                   "build-time generator",
	"pkg/adrtemplate/gen.go":               "build-time generator",
	"pkg/api/specgen.go":                   "build-time OpenAPI generator",
	"pkg/rag/eval/main.go":                 "developer evaluation tool",
	"pkg/ai/provider/fake/fake.go":         "test-support scripted provider",
	"apps/launcher/main_windows.go":        "OS config and local-app-data only",
	"apps/cli/internal/ops/api_export.go":  "server-created OS temp export artifacts",
	"apps/cli/internal/ops/export_jobs.go": "server-created OS temp export artifacts",
	"pkg/export/sink.go":                   "user-chosen output directory validated by ValidateOutputDir",
}

func guardAllowedPath(rel string) bool {
	if strings.HasPrefix(rel, "pkg/fsutil/") {
		return true
	}
	_, ok := guardAllowlist[rel]
	return ok
}

type guardViolation struct {
	path string
	line int
	call string
}

// findRawFileCalls parses one Go source file and reports denied package-level
// calls outside the allowlist. Import aliases are resolved through the file's
// import declarations so renamed imports cannot bypass the guard.
func findRawFileCalls(displayPath string, src []byte) ([]guardViolation, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, displayPath, src, 0)
	if err != nil {
		return nil, err
	}
	imports := map[string]string{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := ""
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "" {
			parts := strings.Split(path, "/")
			name = parts[len(parts)-1]
		}
		if name == "_" || name == "." {
			continue
		}
		imports[name] = path
	}
	var violations []guardViolation
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		importPath, ok := imports[ident.Name]
		if !ok {
			return true
		}
		if deniedCalls[importPath][sel.Sel.Name] {
			pos := fset.Position(call.Pos())
			violations = append(violations, guardViolation{
				path: displayPath,
				line: pos.Line,
				call: importPath + "." + sel.Sel.Name,
			})
		}
		return true
	})
	return violations, nil
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root (go.mod)")
		}
		dir = parent
	}
}

func TestRuntimeFileAccessUsesFsutil(t *testing.T) {
	root := findRepoRoot(t)
	var violations []guardViolation
	scanRoots := []string{"pkg", filepath.Join("apps", "cli"), filepath.Join("apps", "launcher")}
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "tmp": true, ".cache": true,
		"dist": true, "plans": true, "reviews": true, "web-ui": true,
	}
	for _, scanRoot := range scanRoots {
		absRoot := filepath.Join(root, scanRoot)
		err := filepath.WalkDir(absRoot, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if skipDirs[entry.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if guardAllowedPath(rel) {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			found, err := findRawFileCalls(rel, src)
			if err != nil {
				return err
			}
			violations = append(violations, found...)
			return nil
		})
		if err != nil {
			t.Fatalf("scan %s: %v", scanRoot, err)
		}
	}
	if len(violations) > 0 {
		var b strings.Builder
		b.WriteString("runtime file access must go through pkg/fsutil or a reviewed guardAllowlist entry:\n")
		for _, v := range violations {
			b.WriteString(v.path + ":" + strconv.Itoa(v.line) + ": " + v.call + "\n")
		}
		t.Fatal(b.String())
	}
}

func TestGuardMatcherSelfTest(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "raw os.ReadFile",
			src:  "package x\nimport \"os\"\nfunc f() { _, _ = os.ReadFile(\"x\") }\n",
			want: []string{"os.ReadFile"},
		},
		{
			name: "aliased import",
			src:  "package x\nimport o \"os\"\nfunc f() { _ = o.Remove(\"x\") }\n",
			want: []string{"os.Remove"},
		},
		{
			name: "method on os variable is not package call",
			src:  "package x\nimport \"os\"\nfunc f() { _, _ = os.Stdin.Stat() }\n",
			want: nil,
		},
		{
			name: "fsutil helper is allowed",
			src:  "package x\nimport f \"github.com/romankreisel/decision-forge/pkg/fsutil\"\nfunc g() { _, _ = f.ReadFileWithinRoot(\"r\", \"p\") }\n",
			want: nil,
		},
		{
			name: "walk and temp",
			src:  "package x\nimport (\n \"io/ioutil\"\n \"path/filepath\"\n)\nfunc f() { _ = filepath.Walk(\".\", nil); _, _ = ioutil.TempDir(\"\", \"x\") }\n",
			want: []string{"path/filepath.Walk", "io/ioutil.TempDir"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findRawFileCalls(tc.name, []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("violations = %+v, want %v", got, tc.want)
			}
			for i, want := range tc.want {
				if got[i].call != want {
					t.Fatalf("violation %d = %q, want %q", i, got[i].call, want)
				}
			}
		})
	}
}
