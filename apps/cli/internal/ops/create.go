package ops

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
)

// CreateOptions configures RunCreate.
type CreateOptions struct {
	Title         string
	Template      string
	NoEdit        bool
	NoLint        bool
	SuggestLabels bool
}

// RunCreate creates a new ADR from a template, optionally opening it in an
// editor and linting it before saving.
func RunCreate(env Env, opts CreateOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	title := opts.Title
	templateName := opts.Template

	if title == "" || templateName == "" {
		if !env.IsTTY() {
			return fmt.Errorf("interactive mode requires a TTY; provide --title and --template flags instead")
		}
		reader := bufio.NewReader(env.Stdin)

		if title == "" {
			fmt.Fprint(env.Stdout, "Title: ")
			line, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("read title: %w", err)
			}
			title = strings.TrimSpace(line)
			if title == "" {
				return fmt.Errorf("title cannot be empty")
			}
		}

		if templateName == "" {
			if len(proj.Config.Templates) == 0 {
				return fmt.Errorf("no templates configured")
			}
			if len(proj.Config.Templates) == 1 {
				templateName = proj.Config.Templates[0].Name
			} else {
				fmt.Fprintln(env.Stdout, "Available templates:")
				for i, t := range proj.Config.Templates {
					fmt.Fprintf(env.Stdout, "  %d. %s\n", i+1, t.Name)
				}
				fmt.Fprint(env.Stdout, "Select template [1-N]: ")
				line, err := reader.ReadString('\n')
				if err != nil {
					return fmt.Errorf("read template selection: %w", err)
				}
				line = strings.TrimSpace(line)
				n, err := strconv.Atoi(line)
				if err != nil || n < 1 || n > len(proj.Config.Templates) {
					return fmt.Errorf("invalid template selection: %s", line)
				}
				templateName = proj.Config.Templates[n-1].Name
			}
		}
	}

	_, templateBytes, err := adrtemplate.ResolveTemplate(proj.AdrDir, proj.Config.Templates, templateName)
	if err != nil {
		return err
	}

	id := uuid.New().String()
	date := time.Now().UTC().Format("2006-01-02")
	rendered := adrtemplate.Render(templateBytes, []adrtemplate.Replacement{
		{Token: adr.TemplateIDPlaceholder, Value: id},
		{Token: adr.TemplateTitlePlaceholder, Value: title},
		{Token: adr.TemplateStatusPlaceholder, Value: "proposed"},
		{Token: adr.TemplateDatePlaceholder, Value: date},
	})

	repo := proj.Repo
	parsed, err := adr.ParseBytes(rendered)
	if err != nil {
		return fmt.Errorf("parse rendered template: %w", err)
	}

	created, err := repo.Create(parsed)
	if err != nil {
		return err
	}

	createdPath, err := repo.FilePath(created.Frontmatter.ID)
	if err != nil {
		return fmt.Errorf("resolve created path: %w", err)
	}

	fmt.Fprintf(env.Stdout, "Created ADR: %s\n", createdPath)

	if opts.NoEdit {
		return nil
	}

	if err := env.openEditor(createdPath); err != nil {
		return err
	}

	if !opts.NoLint {
		entries, _, err := repo.LoadFullWithDiagnostics()
		if err != nil {
			return fmt.Errorf("read ADRs for lint: %w", err)
		}
		c, err := adr.NewCorpus(repo)
		if err != nil {
			return fmt.Errorf("reload ADRs for lint: %w", err)
		}
		inventory, err := adrstore.NewAttachmentStore(repo.Dir(), 0).Inventory()
		if err != nil {
			return fmt.Errorf("read attachment inventory: %w", err)
		}
		adrFindings := lintWithFS(repo, entries, c, created.Frontmatter.ID, inventory, proj.EffectiveLabels())
		if len(adrFindings) == 0 {
			filename, err := repo.Filename(created.Frontmatter.ID)
			if err != nil {
				return fmt.Errorf("resolve created filename: %w", err)
			}
			fmt.Fprintf(env.Stdout, "%s: OK\n", filename)
		} else {
			printLintTable(env.Stderr, adrFindings, entries, false)
		}
	}

	if opts.SuggestLabels {
		maybeSuggestLabels(env, proj, created.Frontmatter.ID)
	}
	return nil
}
