package ops

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func setupProject(t *testing.T) (root string, orgDir string) {
	t.Helper()
	root = t.TempDir()

	if err := config.WriteDefaultConfig(root, "docs/adr"); err != nil {
		t.Fatalf("WriteDefaultConfig: %v", err)
	}

	orgDir = filepath.Join(root, "docs", "adr")
	if err := adrtemplate.WriteDefaultTemplate(orgDir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}

	return root, orgDir
}

func fakeEnv(t *testing.T, root string) (Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	orgDir := filepath.Join(root, "docs", "adr")
	repo := adrstore.NewFSAdrRepository(orgDir)
	cfg, _ := config.Load(root)
	return Env{
		Stdin:        &bytes.Buffer{},
		Stdout:       stdout,
		Stderr:       stderr,
		EditorRunner: func(c *exec.Cmd) error { return nil },
		IsTTY:        func() bool { return false },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		Project: func() (*Project, error) {
			return &Project{Root: root, AdrDir: orgDir, Config: cfg, Repo: repo}, nil
		},
	}, stdout, stderr
}

func fakeEnvWithStdin(t *testing.T, root, stdinData string) (Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	orgDir := filepath.Join(root, "docs", "adr")
	repo := adrstore.NewFSAdrRepository(orgDir)
	cfg, _ := config.Load(root)
	return Env{
		Stdin:        bytes.NewBufferString(stdinData),
		Stdout:       stdout,
		Stderr:       stderr,
		EditorRunner: func(c *exec.Cmd) error { return nil },
		IsTTY:        func() bool { return true },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		Project: func() (*Project, error) {
			return &Project{Root: root, AdrDir: orgDir, Config: cfg, Repo: repo}, nil
		},
	}, stdout, stderr
}

func createTestADR(t *testing.T, orgDir, title string) string {
	t.Helper()
	repo := adrstore.NewFSAdrRepository(orgDir)

	rendered := adrtemplate.Render(adrtemplate.Content, []adrtemplate.Replacement{
		{Token: "<uuid-v4>", Value: uuid.New().String()},
		{Token: "<concise statement of what was decided>", Value: title},
		{Token: "<status>", Value: "proposed"},
		{Token: "<YYYY-MM-DD>", Value: "2026-06-22"},
	})

	adrObj, err := adr.ParseBytes(rendered)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	created, err := repo.Create(adrObj)
	if err != nil {
		t.Fatalf("repo.Create: %v", err)
	}
	filename, err := repo.Filename(created.Frontmatter.ID)
	if err != nil {
		t.Fatalf("repo.Filename: %v", err)
	}
	return filename
}

// kebabTitle mirrors the repository's canonical filename slug so handwritten
// fixtures satisfy the identity convention. Tests that need a deliberately
// mismatched filename write the file directly instead.
func kebabTitle(title string) string {
	lower := strings.ToLower(title)
	var b strings.Builder
	prevDash := true
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func writeManualADR(t *testing.T, orgDir, slug, id, title, status, date string) string {
	t.Helper()
	_ = slug
	content := fmt.Sprintf(`---
id: "%s"
status: "%s"
supersededBy: ""
date: %s
decision-makers:
  - name: "Roman Kreisel"
    email: "mail@romankreisel.de"

---

# %s

## Context

Context text.
`, id, status, date, title)
	filename := kebabTitle(title) + "_" + id + ".md"
	path := filepath.Join(orgDir, filename)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile %s: %v", filename, err)
	}
	return filename
}

// projectFor returns an Env.Project implementation that resolves the project
// from the given ADR directory by walking up to .decision-forge/config.yml.
func projectFor(adrDir string) func() (*Project, error) {
	return func() (*Project, error) {
		cfg, root, err := config.LoadFromDirWithRoot(adrDir)
		if err != nil {
			return nil, err
		}
		resolved := cfg.AdrDirAbs(root)
		return &Project{Root: root, AdrDir: resolved, Config: cfg, Repo: adrstore.NewFSAdrRepository(resolved)}, nil
	}
}
