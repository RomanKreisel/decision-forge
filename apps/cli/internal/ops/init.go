// Package ops implements the CLI command operations (init, list, lint, create,
// edit, web) over the ADR and config packages.
package ops

import (
	"fmt"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/demopacks"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

// InitOptions configures RunInit.
type InitOptions struct {
	AdrDir      string
	ProjectRoot string
	// Demo seeds the named embedded demo pack ("list" prints the available
	// packs; "" and "none" create an empty project).
	Demo string
}

// RunInit initializes a new DecisionForge project with config and template defaults.
func RunInit(env Env, opts InitOptions) error {
	root := opts.ProjectRoot
	if root == "" {
		return fmt.Errorf("project root is required")
	}

	if opts.Demo == "list" {
		return printDemoPacks(env.Stdout)
	}
	if err := config.ValidateStateRoot(root); err != nil {
		return err
	}

	if config.Exists(root) {
		if demoRequested(opts.Demo) {
			return fmt.Errorf("project already initialized; demo packs are only seeded by the init that creates the project")
		}
		cfg, err := config.Load(root)
		if err != nil {
			return fmt.Errorf("load existing project config: %w", err)
		}
		if err := rag.EnsureCacheGitignore(cfg.AdrDirAbs(root)); err != nil {
			return fmt.Errorf("ensure ADR embedding cache ignore rule: %w", err)
		}
		if err := adrsummary.EnsureGitignore(cfg.AdrDirAbs(root)); err != nil {
			return fmt.Errorf("ensure ADR summary cache ignore rule: %w", err)
		}
		fmt.Fprintln(env.Stdout, "Project already initialized")
		if cfg.ProjectID != "" {
			fmt.Fprintf(env.Stdout, "  Project ID: %s\n", cfg.ProjectID)
		}
		return nil
	}

	if opts.AdrDir == "" {
		opts.AdrDir = "docs/adr"
	}

	var demoPack *demopacks.Pack
	if demoRequested(opts.Demo) {
		pack, err := demopacks.Get(opts.Demo)
		if err != nil {
			return err
		}
		_, absAdrDir, err := config.ResolveAdrDir(root, opts.AdrDir)
		if err != nil {
			return err
		}
		if err := ensureEmptyADRDir(absAdrDir); err != nil {
			return err
		}
		demoPack = &pack
	}

	if err := config.WriteDefaultConfig(root, opts.AdrDir); err != nil {
		return fmt.Errorf("initialize project: %w", err)
	}

	cfg, err := config.Load(root)
	if err != nil {
		return fmt.Errorf("load config after init: %w", err)
	}

	adrDir := cfg.AdrDirAbs(root)
	if err := rag.EnsureCacheGitignore(adrDir); err != nil {
		return fmt.Errorf("ensure ADR embedding cache ignore rule: %w", err)
	}
	if err := adrsummary.EnsureGitignore(adrDir); err != nil {
		return fmt.Errorf("ensure ADR summary cache ignore rule: %w", err)
	}

	if err := adrtemplate.WriteDefaultTemplate(adrDir); err != nil {
		return fmt.Errorf("write adr template: %w", err)
	}

	fmt.Fprintf(env.Stdout, "Initialized DecisionForge project\n  Project ID: %s\n  ADR directory: %s\n  Config: %s\n  Template: %s/templates/adr-template.md\n", cfg.ProjectID, cfg.AdrDir, filepath.Join(root, ".decision-forge", "config.yml"), adrDir)

	if demoPack != nil {
		if err := seedDemoPack(root, adrDir, *demoPack, env.Stdout); err != nil {
			return fmt.Errorf("project initialized, but demo pack seeding failed: %w", err)
		}
	}
	return nil
}
