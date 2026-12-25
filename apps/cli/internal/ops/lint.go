package ops

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
)

// LintOptions configures RunLint.
type LintOptions struct {
	Prefix  string
	Verbose bool
	Strict  bool
	JSON    bool
	// Fix reconciles filenames and references before linting.
	Fix bool
}

// lintReport is the --json document.
type lintReport struct {
	Files        []lintFile       `json:"files"`
	Diagnostics  []adr.Diagnostic `json:"diagnostics"`
	ErrorCount   int              `json:"errorCount"`
	WarningCount int              `json:"warningCount"`
}

type lintFile struct {
	Path     string        `json:"path"`
	Findings []adr.Finding `json:"findings"`
}

// RunLint validates the ADRs in the project, optionally limited to a UUID
// prefix, and prints findings. Errors and diagnostics fail the command;
// warnings fail it only with --strict. Files the corpus could not read or parse
// are reported as errors instead of being skipped.
func RunLint(env Env, opts LintOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	repo := proj.Repo

	if opts.Fix {
		report, err := repo.FixCorpus(adr.FixOptions{})
		if err != nil {
			return fmt.Errorf("fix corpus: %w", err)
		}
		printFixReport(env, report)
	}

	entries, diagnostics, err := repo.LoadFullWithDiagnostics()
	if err != nil {
		return err
	}
	c, err := adr.NewCorpus(repo)
	if err != nil {
		return err
	}
	inventory, err := adrstore.NewAttachmentStore(proj.AdrDir, 0).Inventory()
	if err != nil {
		return fmt.Errorf("read attachment inventory: %w", err)
	}

	var targetUUID string
	if opts.Prefix != "" {
		adrObj, err := c.ResolveByUUIDPrefix(opts.Prefix)
		if err != nil {
			return err
		}
		targetUUID = adrObj.Frontmatter.ID
	}

	adrFindings := lintWithFS(repo, entries, c, targetUUID, inventory, proj.EffectiveLabels())
	errorCount, warningCount := countSeverities(adrFindings)

	if opts.JSON {
		return printLintJSON(env, entries, adrFindings, diagnostics, opts.Strict, errorCount, warningCount)
	}

	if len(diagnostics) > 0 {
		for _, diagnostic := range diagnostics {
			fmt.Fprintf(env.Stderr, "%s: %s: %s\n", filepath.Base(diagnostic.Path), diagnostic.Kind, diagnostic.Message)
		}
	}

	total := len(entries)
	failed := len(adrFindings)
	pass := total - failed

	if len(adrFindings) > 0 {
		if opts.Verbose {
			printLintVerbose(env.Stderr, adrFindings, entries, env.StderrIsTTY())
		} else {
			printLintTable(env.Stderr, adrFindings, entries, env.StderrIsTTY())
		}
	}

	blocking := errorCount > 0 || len(diagnostics) > 0 || (opts.Strict && warningCount > 0)
	if !blocking {
		if targetUUID != "" {
			filename, err := repo.Filename(targetUUID)
			if err != nil {
				return fmt.Errorf("resolve linted filename: %w", err)
			}
			if len(adrFindings) == 0 {
				fmt.Fprintf(env.Stdout, "%s: OK\n", filename)
			} else {
				fmt.Fprintf(env.Stdout, "%s: %s\n", filename, severitySummary(errorCount, warningCount))
			}
			return nil
		}
		if len(adrFindings) == 0 {
			fmt.Fprintf(env.Stdout, "%d %s checked: %d OK, %d Failed\n", total, pluralize(total, "file"), pass, failed)
		} else {
			fmt.Fprintf(env.Stdout, "%d %s checked: %d OK, %d Failed (%s)\n",
				total, pluralize(total, "file"), pass, failed, severitySummary(errorCount, warningCount))
		}
		return nil
	}

	if targetUUID == "" {
		fmt.Fprintf(env.Stdout, "%d %s checked: %d OK, %d Failed (%s)\n",
			total, pluralize(total, "file"), pass, failed, severitySummary(errorCount, warningCount))
	}

	issues := errorCount + len(diagnostics)
	if opts.Strict {
		issues += warningCount
	}
	return fmt.Errorf("lint found %d %s", issues, pluralize(issues, "issue"))
}

// severitySummary renders the error/warning split for the table summary.
func severitySummary(errors, warnings int) string {
	return fmt.Sprintf("%d %s, %d %s",
		errors, pluralize(errors, "error"),
		warnings, pluralize(warnings, "warning"))
}

func printLintJSON(env Env, entries []*adrstore.FSAdr, adrFindings []adr.ADRFindings, diagnostics []adr.Diagnostic, strict bool, errorCount, warningCount int) error {
	report := lintReport{
		Files:        make([]lintFile, 0, len(adrFindings)),
		Diagnostics:  diagnostics,
		ErrorCount:   errorCount,
		WarningCount: warningCount,
	}
	for _, af := range adrFindings {
		report.Files = append(report.Files, lintFile{Path: lintFindingFile(af, entries), Findings: af.Findings})
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, string(data))
	issues := errorCount + len(diagnostics)
	if strict {
		issues += warningCount
	}
	if issues > 0 {
		return fmt.Errorf("lint found %d %s", issues, pluralize(issues, "issue"))
	}
	return nil
}

// printFixReport prints what the corpus fixer changed.
func printFixReport(env Env, report *adr.FixReport) {
	if report == nil {
		return
	}
	for _, r := range report.Renamed {
		fmt.Fprintf(env.Stdout, "renamed %s -> %s\n", r.From, r.To)
	}
	for _, path := range report.ReferencesRewritten {
		fmt.Fprintf(env.Stdout, "rewrote references in %s\n", path)
	}
	if report.Empty() {
		fmt.Fprintln(env.Stdout, "nothing to fix")
	}
}

// countSeverities counts every finding once.
func countSeverities(adrFindings []adr.ADRFindings) (errors, warnings int) {
	for _, af := range adrFindings {
		for _, finding := range af.Findings {
			switch finding.Severity {
			case adr.SeverityError:
				errors++
			case adr.SeverityWarning:
				warnings++
			}
		}
	}
	return errors, warnings
}

func pluralize(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// lintWithFS merges the in-memory corpus findings with the per-file filename
// checks. Filename findings are file-level and are not part of LintAll, so they
// must be collected for every entry: a clean document with a stale slug would
// otherwise pass unmentioned.
func lintWithFS(repo adrstore.FSAdrOps, entries []*adrstore.FSAdr, c *adr.Corpus, uuid string, inventory adr.AttachmentInventory, allowed []string) []adr.ADRFindings {
	byIndex := map[int][]adr.Finding{}
	var synthetic []adr.ADRFindings
	var findings []adr.ADRFindings
	if uuid != "" {
		findings = c.LintOneWithAttachmentsConfigured(uuid, inventory, allowed)
	} else {
		findings = c.LintAllWithAttachmentsConfigured(inventory, allowed)
	}
	for _, af := range findings {
		if af.Index < 0 {
			synthetic = append(synthetic, af)
			continue
		}
		byIndex[af.Index] = append(byIndex[af.Index], af.Findings...)
	}

	targetIndex := -1
	if uuid != "" {
		for i, entry := range entries {
			if entry.Frontmatter.ID == uuid {
				targetIndex = i
				break
			}
		}
	}
	for i, entry := range entries {
		if targetIndex >= 0 && i != targetIndex {
			continue
		}
		fsFindings := repo.ValidateFilenameConsistency(entry)
		if len(fsFindings) == 0 {
			continue
		}
		byIndex[i] = append(byIndex[i], fsFindings...)
	}

	indices := make([]int, 0, len(byIndex))
	for i := range byIndex {
		indices = append(indices, i)
	}
	sort.Ints(indices)

	out := make([]adr.ADRFindings, 0, len(indices)+len(synthetic))
	for _, i := range indices {
		if i < 0 || i >= len(entries) {
			continue
		}
		out = append(out, adr.ADRFindings{ADR: &entries[i].ADR, Index: i, Findings: byIndex[i]})
	}
	return append(out, synthetic...)
}

// lintFindingFile names the file a finding belongs to, including synthetic
// attachment entries that have no ADR.
func lintFindingFile(af adr.ADRFindings, entries []*adrstore.FSAdr) string {
	if af.Path != "" {
		return af.Path
	}
	if af.Index >= 0 && af.Index < len(entries) {
		return filepath.Base(entries[af.Index].Path)
	}
	return "attachments"
}

func printLintTable(w io.Writer, adrFindings []adr.ADRFindings, entries []*adrstore.FSAdr, useColor bool) {
	headers := []string{"FILE", "LINE", "SEVERITY", "MESSAGE"}
	var rows [][]string
	for _, af := range adrFindings {
		file := lintFindingFile(af, entries)
		for _, f := range af.Findings {
			line := "-"
			if f.Line > 0 {
				line = fmt.Sprintf("%d", f.Line)
			}
			rows = append(rows, []string{file, line, f.Severity, f.Message})
		}
	}

	colorizers := map[int]func(string) string{
		2: colorizeSeverity,
	}
	printTable(w, headers, rows, colorizers, colorizeHeader, useColor)
}

func printLintVerbose(w io.Writer, adrFindings []adr.ADRFindings, entries []*adrstore.FSAdr, useColor bool) {
	sort.Slice(adrFindings, func(i, j int) bool {
		return lintFindingFile(adrFindings[i], entries) < lintFindingFile(adrFindings[j], entries)
	})

	for _, af := range adrFindings {
		file := lintFindingFile(af, entries)
		count := len(af.Findings)
		status := fmt.Sprintf("%d issue(s)", count)
		if useColor {
			status = colorizeSeverity("error") + ": " + status + "\033[0m"
		}
		fmt.Fprintf(w, "%s: %s\n", file, status)
		for _, f := range af.Findings {
			line := "-"
			if f.Line > 0 {
				line = fmt.Sprintf("%d", f.Line)
			}
			severity := f.Severity
			if useColor {
				severity = colorizeSeverity(f.Severity)
			}
			fmt.Fprintf(w, "  %s  %s  %s\n", line, severity, f.Message)
		}
	}
}

func colorizeSeverity(severity string) string {
	switch severity {
	case "error":
		return "\033[31m" + severity + "\033[0m"
	case "warning":
		return "\033[33m" + severity + "\033[0m"
	default:
		return severity
	}
}
