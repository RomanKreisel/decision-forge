package ops

import (
	"fmt"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
)

// EditOptions configures RunEdit.
type EditOptions struct {
	Prefix        string
	NoLint        bool
	SuggestLabels bool
}

// RunEdit opens the ADR matching the given UUID prefix in an editor and
// optionally lints it afterward.
func RunEdit(env Env, opts EditOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	repo := proj.Repo

	c, err := adr.NewCorpus(repo)
	if err != nil {
		return err
	}

	adrObj, err := c.ResolveByUUIDPrefix(opts.Prefix)
	if err != nil {
		return err
	}

	filePath, err := repo.FilePath(adrObj.Frontmatter.ID)
	if err != nil {
		return err
	}

	if err := env.openEditor(filePath); err != nil {
		return err
	}

	if err := repo.NormalizeFile(filePath); err != nil {
		return fmt.Errorf("normalize edited ADR: %w", err)
	}

	if !opts.NoLint {
		entries, _, err := repo.LoadFullWithDiagnostics()
		if err != nil {
			return fmt.Errorf("read ADRs for lint: %w", err)
		}
		c2, err := adr.NewCorpus(repo)
		if err != nil {
			return fmt.Errorf("reload ADRs for lint: %w", err)
		}
		inventory, err := adrstore.NewAttachmentStore(repo.Dir(), 0).Inventory()
		if err != nil {
			return fmt.Errorf("read attachment inventory: %w", err)
		}
		adrFindings := lintWithFS(repo, entries, c2, adrObj.Frontmatter.ID, inventory, proj.EffectiveLabels())
		if len(adrFindings) == 0 {
			filename, err := repo.Filename(adrObj.Frontmatter.ID)
			if err != nil {
				return fmt.Errorf("resolve edited filename: %w", err)
			}
			fmt.Fprintf(env.Stdout, "%s: OK\n", filename)
		} else {
			printLintTable(env.Stderr, adrFindings, entries, false)
		}
	}

	if opts.SuggestLabels {
		maybeSuggestLabels(env, proj, adrObj.Frontmatter.ID)
	}
	return nil
}
