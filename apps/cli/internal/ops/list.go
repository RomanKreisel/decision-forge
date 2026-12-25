package ops

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"gopkg.in/yaml.v3"
)

// ListOptions configures RunList.
type ListOptions struct {
	Status string
	Query  string
	Format string
}

// RunList lists ADRs in the chosen format, optionally filtering by status or
// query, and prints a table with lint status for the table format.
func RunList(env Env, opts ListOptions) error {
	switch opts.Format {
	case "table", "json", "yaml":
	default:
		return fmt.Errorf("unknown format %q (valid: table, json, yaml)", opts.Format)
	}

	proj, err := env.Project()
	if err != nil {
		return err
	}
	repo := proj.Repo

	c, err := adr.NewCorpus(repo)
	if err != nil {
		return err
	}

	adrs := c.ADRs()
	summaries := adr.Summarize(adrs)
	for i := range summaries {
		summaries[i].ShortID = c.ShortID(summaries[i].UUID)
	}

	var filtered []adr.ADRSummary
	for _, s := range summaries {
		if opts.Status != "" && s.Status != opts.Status {
			continue
		}
		if opts.Query != "" && !strings.Contains(strings.ToLower(s.Title), strings.ToLower(opts.Query)) {
			continue
		}
		filtered = append(filtered, s)
	}

	if len(filtered) == 0 {
		fmt.Fprintln(env.Stdout, "No ADRs found")
		return nil
	}

	switch opts.Format {
	case "json":
		return printListJSON(env.Stdout, filtered)
	case "yaml":
		return printListYAML(env.Stdout, filtered)
	case "table":
		entries, _, err := repo.LoadFullWithDiagnostics()
		if err != nil {
			return err
		}
		inventory, err := adrstore.NewAttachmentStore(repo.Dir(), 0).Inventory()
		if err != nil {
			return err
		}
		allFindings := lintWithFS(repo, entries, c, "", inventory, proj.EffectiveLabels())
		printListTable(env.Stdout, filtered, allFindings, env.StdoutIsTTY())
		return nil
	}
	return nil
}

func printListTable(w io.Writer, filtered []adr.ADRSummary, allFindings []adr.ADRFindings, useColor bool) {
	findingsByUUID := map[string]bool{}
	for _, af := range allFindings {
		if len(af.Findings) > 0 {
			findingsByUUID[af.ADR.Frontmatter.ID] = true
		}
	}

	headers := []string{"SHORT ID", "TITLE", "STATUS", "DATE", "LINT"}
	var rows [][]string
	for _, s := range filtered {
		lintDisplay := "valid"
		if findingsByUUID[s.UUID] {
			lintDisplay = "invalid"
		}
		rows = append(rows, []string{s.ShortID, s.Title, s.Status, s.Date, lintDisplay})
	}

	colorizers := map[int]func(string) string{
		2: colorizeStatus,
		4: colorizeLint,
	}
	printTable(w, headers, rows, colorizers, colorizeHeader, useColor)
}

func printListJSON(w io.Writer, filtered []adr.ADRSummary) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(filtered)
}

func printListYAML(w io.Writer, filtered []adr.ADRSummary) error {
	enc := yaml.NewEncoder(w)
	return enc.Encode(filtered)
}

func colorizeStatus(status string) string {
	switch status {
	case "accepted":
		return "\033[32m" + status + "\033[0m"
	case "proposed":
		return "\033[33m" + status + "\033[0m"
	case "superseded", "rejected", "deprecated":
		return "\033[31m" + status + "\033[0m"
	default:
		return "\033[31m" + status + "\033[0m"
	}
}

func colorizeLint(s string) string {
	switch s {
	case "valid":
		return "\033[32m" + s + "\033[0m"
	case "invalid":
		return "\033[31m" + s + "\033[0m"
	default:
		return s
	}
}

func colorizeHeader(s string) string {
	return "\033[1m" + s + "\033[0m"
}
