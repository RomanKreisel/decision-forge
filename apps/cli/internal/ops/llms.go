package ops

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/llms"
)

type projectLLMSBuild struct {
	content  []byte
	warnings []string
	target   string
	relPath  string
}

func buildProjectLLMS(proj *Project) (*projectLLMSBuild, error) {
	entries, diagnostics, err := proj.Repo.LoadFullWithDiagnostics()
	if err != nil {
		return nil, fmt.Errorf("load ADRs: %w", err)
	}
	if len(diagnostics) > 0 {
		d := diagnostics[0]
		return nil, fmt.Errorf("load ADRs: %s: %s: %s", filepath.Base(d.Path), d.Kind, d.Message)
	}
	adrs := make([]*adr.ADR, 0, len(entries))
	paths := make(map[string]string, len(entries))
	filenames := make(map[string]string, len(entries))
	for _, entry := range entries {
		adrs = append(adrs, &entry.ADR)
		id := entry.Frontmatter.ID
		if id == "" {
			continue
		}
		rel, relErr := filepath.Rel(proj.AdrDir, entry.Path)
		if relErr != nil {
			rel = filepath.Base(entry.Path)
		}
		paths[id] = filepath.ToSlash(rel)
		filenames[strings.ToLower(filepath.Base(entry.Path))] = id
	}
	graph := adr.BuildReferenceGraph(adrs, filenames)
	content, warnings := llms.BuildProject(adrs, paths, graph, proj.EffectiveLabels())
	target := filepath.Join(proj.AdrDir, "llms.txt")
	relPath, relErr := filepath.Rel(proj.Root, target)
	if relErr != nil || strings.HasPrefix(relPath, "..") {
		relPath = target
	}
	return &projectLLMSBuild{
		content:  content,
		warnings: warnings,
		target:   target,
		relPath:  filepath.ToSlash(relPath),
	}, nil
}

func printLLMSWarnings(env Env, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(env.Stderr, "warning: %s\n", warning)
	}
}

func llmsAgentSnippet(relPath string) string {
	return fmt.Sprintf("When working on architecture or behavior, read `%s` first. It lists the current accepted architecture decisions and the records they reference. Only accepted ADRs are binding; follow their links for details.", relPath)
}

// RunLLMSGenerate writes <adr_dir>/llms.txt when its content changed.
func RunLLMSGenerate(env Env) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	build, err := buildProjectLLMS(proj)
	if err != nil {
		return err
	}
	changed, err := fsutil.WriteFileIfChangedWithinRoot(proj.AdrDir, build.target, build.content, 0o644)
	if err != nil {
		return fmt.Errorf("write %s: %w", build.relPath, err)
	}
	printLLMSWarnings(env, build.warnings)
	if changed {
		fmt.Fprintf(env.Stdout, "Wrote %s\n", build.relPath)
	} else {
		fmt.Fprintf(env.Stdout, "Unchanged %s\n", build.relPath)
	}
	fmt.Fprintf(env.Stdout, "\nAdd this to AGENTS.md:\n%s\n", llmsAgentSnippet(build.relPath))
	return nil
}

// RunLLMSCheck verifies that <adr_dir>/llms.txt matches the rendered content.
func RunLLMSCheck(env Env) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	build, err := buildProjectLLMS(proj)
	if err != nil {
		return err
	}
	printLLMSWarnings(env, build.warnings)
	existing, err := fsutil.ReadFileWithinRoot(proj.AdrDir, build.target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s is missing; run `dfcli llms generate`", build.relPath)
		}
		return fmt.Errorf("read %s: %w", build.relPath, err)
	}
	if !bytes.Equal(existing, build.content) {
		return fmt.Errorf("%s is out of date; run `dfcli llms generate`", build.relPath)
	}
	fmt.Fprintf(env.Stdout, "%s is up to date\n", build.relPath)
	return nil
}
