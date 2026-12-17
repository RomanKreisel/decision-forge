// Command acquire-swagger-ui copies the Swagger UI distribution assets into the
// repository for embedding and serving.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

var assetFiles = []string{
	"swagger-ui-bundle.js",
	"swagger-ui.css",
}

func main() {
	dir := "pkg/api/swagger-ui"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	nodeModulesDir := "node_modules/swagger-ui-dist"
	if root, ok := findRepoRoot(); ok {
		nodeModulesDir = filepath.Join(root, "node_modules", "swagger-ui-dist")
	}

	if err := acquire(nodeModulesDir, dir); err != nil {
		exit("%v", err)
	}
	fmt.Println("[swagger] done")
}

func findRepoRoot() (string, bool) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", false
	}
	return findRepoRootFrom(cwd)
}

func findRepoRootFrom(startDir string) (string, bool) {
	dir := startDir
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func acquire(nodeModulesDir, targetDir string) error {
	if _, err := os.Stat(nodeModulesDir); err != nil {
		return fmt.Errorf("swagger-ui-dist not installed; run 'npm ci' first")
	}

	if v := readVersion(nodeModulesDir); v != "" {
		fmt.Printf("[swagger] swagger-ui-dist version %s\n", v)
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return fmt.Errorf("create target dir: %w", err)
	}

	for _, name := range assetFiles {
		src := filepath.Join(nodeModulesDir, name)
		dst := filepath.Join(targetDir, name)

		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}

		if existing, err := os.ReadFile(dst); err == nil && bytes.Equal(existing, data) {
			fmt.Printf("[swagger] %s unchanged, skipping\n", name)
			continue
		}

		if err := os.WriteFile(dst, data, 0644); err != nil {
			return fmt.Errorf("write %s: %w", dst, err)
		}
		fmt.Printf("[swagger] wrote %s\n", name)
	}
	return nil
}

func readVersion(nodeModulesDir string) string {
	pkgPath := filepath.Join(nodeModulesDir, "package.json")
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return ""
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return ""
	}
	return pkg.Version
}

func exit(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
