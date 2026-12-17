package main

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupNodeModules(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	nmDir := filepath.Join(dir, "node_modules", "swagger-ui-dist")
	if err := os.MkdirAll(nmDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(nmDir, name), data, 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return nmDir
}

func TestAcquire_CopiesFromNodeModules(t *testing.T) {
	jsContent := []byte("// swagger-ui-bundle.js content")
	cssContent := []byte("/* swagger-ui.css content */")
	nmDir := setupNodeModules(t, map[string][]byte{
		"swagger-ui-bundle.js": jsContent,
		"swagger-ui.css":       cssContent,
	})

	targetDir := t.TempDir()
	if err := acquire(nmDir, targetDir); err != nil {
		t.Fatalf("acquire: %v", err)
	}

	for name, want := range map[string][]byte{
		"swagger-ui-bundle.js": jsContent,
		"swagger-ui.css":       cssContent,
	} {
		got, err := os.ReadFile(filepath.Join(targetDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestAcquire_MissingNodeModules_FailsClosed(t *testing.T) {
	targetDir := t.TempDir()
	missingDir := filepath.Join(t.TempDir(), "nonexistent")

	err := acquire(missingDir, targetDir)
	if err == nil {
		t.Fatal("expected error for missing node_modules, got nil")
	}
	if !strings.Contains(err.Error(), "npm ci") {
		t.Errorf("error = %q, want mention of 'npm ci'", err.Error())
	}

	for _, name := range assetFiles {
		if _, err := os.Stat(filepath.Join(targetDir, name)); !os.IsNotExist(err) {
			t.Errorf("output file %s should not exist when source is missing", name)
		}
	}
}

func TestAcquire_PreservesBytes(t *testing.T) {
	big := make([]byte, 64*1024)
	if _, err := rand.Read(big); err != nil {
		t.Fatalf("rand: %v", err)
	}
	css := make([]byte, 32*1024)
	if _, err := rand.Read(css); err != nil {
		t.Fatalf("rand: %v", err)
	}

	nmDir := setupNodeModules(t, map[string][]byte{
		"swagger-ui-bundle.js": big,
		"swagger-ui.css":       css,
	})

	targetDir := t.TempDir()
	if err := acquire(nmDir, targetDir); err != nil {
		t.Fatalf("acquire: %v", err)
	}

	gotJS, err := os.ReadFile(filepath.Join(targetDir, "swagger-ui-bundle.js"))
	if err != nil {
		t.Fatalf("read js: %v", err)
	}
	if !bytes.Equal(gotJS, big) {
		t.Error("swagger-ui-bundle.js: bytes not preserved")
	}

	gotCSS, err := os.ReadFile(filepath.Join(targetDir, "swagger-ui.css"))
	if err != nil {
		t.Fatalf("read css: %v", err)
	}
	if !bytes.Equal(gotCSS, css) {
		t.Error("swagger-ui.css: bytes not preserved")
	}
}

func TestAcquire_NoOpWhenIdentical(t *testing.T) {
	content := []byte("identical content for both files")
	nmDir := setupNodeModules(t, map[string][]byte{
		"swagger-ui-bundle.js": content,
		"swagger-ui.css":       content,
	})

	targetDir := t.TempDir()
	if err := acquire(nmDir, targetDir); err != nil {
		t.Fatalf("first acquire: %v", err)
	}

	jsPath := filepath.Join(targetDir, "swagger-ui-bundle.js")
	cssPath := filepath.Join(targetDir, "swagger-ui.css")

	jsInfo, err := os.Stat(jsPath)
	if err != nil {
		t.Fatalf("stat js: %v", err)
	}
	cssInfo, err := os.Stat(cssPath)
	if err != nil {
		t.Fatalf("stat css: %v", err)
	}

	if err := acquire(nmDir, targetDir); err != nil {
		t.Fatalf("second acquire: %v", err)
	}

	jsInfo2, err := os.Stat(jsPath)
	if err != nil {
		t.Fatalf("stat js after: %v", err)
	}
	cssInfo2, err := os.Stat(cssPath)
	if err != nil {
		t.Fatalf("stat css after: %v", err)
	}

	if !jsInfo.ModTime().Equal(jsInfo2.ModTime()) {
		t.Error("swagger-ui-bundle.js was rewritten despite identical content")
	}
	if !cssInfo.ModTime().Equal(cssInfo2.ModTime()) {
		t.Error("swagger-ui.css was rewritten despite identical content")
	}
}

func TestFindRepoRootFrom_FindsGoMod(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module test\n"), 0644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	deep := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deep, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	got, ok := findRepoRootFrom(deep)
	if !ok {
		t.Fatal("findRepoRootFrom returned false, want true")
	}
	if got != root {
		t.Errorf("findRepoRootFrom = %q, want %q", got, root)
	}
}

func TestFindRepoRootFrom_NoGoMod_ReturnsFalse(t *testing.T) {
	dir := t.TempDir()
	got, ok := findRepoRootFrom(dir)
	if ok {
		t.Errorf("findRepoRootFrom returned (%q, true), want false", got)
	}
}
