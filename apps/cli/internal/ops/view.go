package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/romankreisel/decision-forge/apps/cli/internal/terminalmd"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// ViewOptions configures `dfcli adr view`.
type ViewOptions struct {
	Prefix      string
	Summary     string
	Raw         bool
	NoColor     bool
	Format      string
	NoSummary   bool
	Store       secrets.Store
	runtimeFunc aiRuntimeFactory
}

type viewRoleJSON struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Stance string `json:"stance,omitempty"`
}

type viewJSON struct {
	ID             string         `json:"id"`
	ShortID        string         `json:"shortId"`
	Title          string         `json:"title"`
	Status         string         `json:"status"`
	Date           string         `json:"date"`
	SupersededBy   string         `json:"supersededBy,omitempty"`
	DecisionMakers []viewRoleJSON `json:"decisionMakers,omitempty"`
	Consulted      []viewRoleJSON `json:"consulted,omitempty"`
	Informed       []viewRoleJSON `json:"informed,omitempty"`
	Notes          string         `json:"notes,omitempty"`
	Body           string         `json:"body"`
	Path           string         `json:"path"`
	Summary        string         `json:"summary,omitempty"`
	SummaryModel   string         `json:"summaryModel,omitempty"`
}

func rolesJSON(roles []adr.RoleMember) []viewRoleJSON {
	if len(roles) == 0 {
		return nil
	}
	out := make([]viewRoleJSON, 0, len(roles))
	for _, role := range roles {
		out = append(out, viewRoleJSON{Name: role.Name, Email: role.Email, Stance: role.Stance})
	}
	return out
}

// RunView renders one ADR and optionally its cached AI preview.
func RunView(env Env, opts ViewOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "json" {
		return fmt.Errorf("unsupported format %q (valid: text, json)", opts.Format)
	}
	if opts.Raw && format == "json" {
		return errors.New("--raw cannot be combined with --format json")
	}

	c, err := adr.NewCorpus(proj.Repo)
	if err != nil {
		return err
	}
	adrObj, err := c.ResolveByUUIDPrefix(opts.Prefix)
	if err != nil {
		return err
	}
	path, err := proj.Repo.FilePath(adrObj.Frontmatter.ID)
	if err != nil {
		return err
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Summary))
	if opts.NoSummary {
		mode = "never"
	}
	if mode == "" {
		mode = "auto"
	}
	if mode != "auto" && mode != "always" && mode != "never" {
		return fmt.Errorf("unsupported summary mode %q (valid: auto, always, never)", opts.Summary)
	}

	summary := ""
	summaryModel := ""
	if mode != "never" {
		summary, summaryModel, err = resolveViewSummary(env, proj, adrObj.Frontmatter.ID, mode, opts)
		if err != nil {
			return err
		}
	}

	shortID := c.ShortID(adrObj.Frontmatter.ID)
	if format == "json" {
		return printViewJSON(env, viewJSON{
			ID: adrObj.Frontmatter.ID, ShortID: shortID, Title: adrObj.Title,
			Status: adrObj.Frontmatter.Status, Date: adrObj.Frontmatter.Date,
			SupersededBy:   adrObj.Frontmatter.SupersededBy,
			DecisionMakers: rolesJSON(adrObj.Frontmatter.DecisionMakers),
			Consulted:      rolesJSON(adrObj.Frontmatter.Consulted),
			Informed:       rolesJSON(adrObj.Frontmatter.Informed),
			Notes:          adrObj.Frontmatter.Notes,
			Body:           adrObj.Body, Path: path,
			Summary: summary, SummaryModel: summaryModel,
		})
	}

	useColor := !opts.Raw && !opts.NoColor && env.StdoutIsTTY() && os.Getenv("NO_COLOR") == ""
	if opts.Raw {
		writeRawView(env, adrObj, summary)
		return nil
	}
	writeTextView(env, adrObj, shortID, path, summary, summaryModel, useColor)
	return nil
}

func resolveViewSummary(env Env, proj *Project, adrID, mode string, opts ViewOptions) (string, string, error) {
	if !proj.Config.AIEnabled {
		if mode == "always" {
			return "", "", errors.New("an AI summary was requested but AI is disabled")
		}
		return "", "", nil
	}
	model := proj.Config.EffectiveAISummaryModel()
	if strings.TrimSpace(model) == "" {
		if mode == "always" {
			return "", "", errors.New("an AI summary was requested but no summary model is configured")
		}
		return "", "", nil
	}
	store := opts.Store
	if store == nil {
		resolved, err := storeFromEnv()
		if err != nil {
			if mode == "always" {
				return "", "", err
			}
			return "", "", nil
		}
		store = resolved
	}
	rt, err := resolveAIForProject(context.Background(), proj.Root, store, opts.runtimeFunc, nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		if mode == "always" {
			return "", "", fmt.Errorf("AI summary unavailable: %w", err)
		}
		fmt.Fprintf(env.Stderr, "summary unavailable: %v\n", err)
		return "", "", nil
	}
	service := adrsummary.NewService(proj.AdrDir, model, rt.Provider)
	preview, err := service.Preview(context.Background(), adrID)
	if err != nil {
		if mode == "always" {
			return "", "", fmt.Errorf("generate AI summary: %w", err)
		}
		fmt.Fprintf(env.Stderr, "summary unavailable: %v\n", err)
		return "", "", nil
	}
	return preview, model, nil
}

func writeRawView(env Env, adrObj *adr.ADR, summary string) {
	if strings.TrimSpace(summary) != "" {
		for i, line := range strings.Split(strings.TrimSpace(summary), "\n") {
			if i == 0 {
				fmt.Fprintf(env.Stdout, "> **Summary:** %s\n", line)
				continue
			}
			fmt.Fprintf(env.Stdout, "> %s\n", line)
		}
		fmt.Fprintln(env.Stdout)
	}
	title := strings.TrimSpace(adrObj.Title)
	if title != "" {
		fmt.Fprintf(env.Stdout, "# %s\n\n", title)
	}
	fmt.Fprint(env.Stdout, strings.TrimRight(adrObj.Body, "\n"))
	fmt.Fprintln(env.Stdout)
}

func writeTextView(env Env, adrObj *adr.ADR, shortID, path, summary, summaryModel string, color bool) {
	bold, dim, cyan, reset := "", "", "", ""
	if color {
		bold, dim, cyan, reset = "\x1b[1m", "\x1b[2m", "\x1b[36m", "\x1b[0m"
	}
	title := strings.TrimSpace(adrObj.Title)
	if title == "" {
		title = shortID
	}
	fmt.Fprintf(env.Stdout, "%s%s%s\n", bold+cyan, title, reset)
	fmt.Fprintf(env.Stdout, "%sStatus:%s %s   %sDate:%s %s   %sID:%s %s\n",
		dim, reset, adrObj.Frontmatter.Status,
		dim, reset, adrObj.Frontmatter.Date,
		dim, reset, shortID)
	if strings.TrimSpace(adrObj.Frontmatter.SupersededBy) != "" {
		fmt.Fprintf(env.Stdout, "%sSuperseded by:%s %s\n", dim, reset, adrObj.Frontmatter.SupersededBy)
	}
	writeRoles(env.Stdout, "Decision makers", adrObj.Frontmatter.DecisionMakers)
	writeRoles(env.Stdout, "Consulted", adrObj.Frontmatter.Consulted)
	writeRoles(env.Stdout, "Informed", adrObj.Frontmatter.Informed)
	if strings.TrimSpace(adrObj.Frontmatter.Notes) != "" {
		fmt.Fprintf(env.Stdout, "%sNotes:%s %s\n", dim, reset, strings.TrimSpace(adrObj.Frontmatter.Notes))
	}
	if strings.TrimSpace(summary) != "" {
		fmt.Fprintln(env.Stdout)
		label := "Summary"
		if strings.TrimSpace(summaryModel) != "" {
			label = "Summary (" + summaryModel + ")"
		}
		fmt.Fprintf(env.Stdout, "%s%s%s\n", bold, label, reset)
		fmt.Fprintln(env.Stdout, strings.TrimSpace(summary))
	}
	fmt.Fprintln(env.Stdout)
	rendered := terminalmd.Render(adrObj.Body, terminalmd.Options{Color: color})
	fmt.Fprint(env.Stdout, rendered)
	fmt.Fprintf(env.Stdout, "\n%s%s%s\n", dim, path, reset)
}

func writeRoles(w io.Writer, label string, roles []adr.RoleMember) {
	if len(roles) == 0 {
		return
	}
	parts := make([]string, 0, len(roles))
	for _, role := range roles {
		value := strings.TrimSpace(role.Name)
		if strings.TrimSpace(role.Email) != "" {
			value += " <" + strings.TrimSpace(role.Email) + ">"
		}
		if strings.TrimSpace(role.Stance) != "" {
			value += " (" + strings.TrimSpace(role.Stance) + ")"
		}
		parts = append(parts, value)
	}
	fmt.Fprintf(w, "%s: %s\n", label, strings.Join(parts, ", "))
}

func printViewJSON(env Env, value viewJSON) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(env.Stdout, string(data))
	return err
}
