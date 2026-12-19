package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/apps/cli/internal/terminalmd"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/aisearch"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// SearchOptions configures `dfcli adr search`.
type SearchOptions struct {
	Query          string
	Semantic       bool
	Keyword        bool
	Statuses       []string
	Limit          int
	Format         string
	NoColor        bool
	Store          secrets.Store
	runtimeFactory aiRuntimeFactory
}

type searchHitJSON struct {
	ID        string  `json:"id"`
	ShortID   string  `json:"shortId"`
	Reference string  `json:"reference,omitempty"`
	Title     string  `json:"title"`
	Status    string  `json:"status"`
	Date      string  `json:"date"`
	Score     float64 `json:"score,omitempty"`
	Rating    string  `json:"rating,omitempty"`
	Path      string  `json:"path,omitempty"`
}

type searchJSON struct {
	Mode           string          `json:"mode"`
	Query          string          `json:"query"`
	Statuses       []string        `json:"statuses,omitempty"`
	Limit          int             `json:"limit"`
	EligibleCount  int             `json:"eligibleCount"`
	StatusCounts   map[string]int  `json:"statusCounts"`
	Fallback       bool            `json:"fallback,omitempty"`
	FallbackKind   string          `json:"fallbackKind,omitempty"`
	FallbackReason string          `json:"fallbackReason,omitempty"`
	Answer         string          `json:"answer,omitempty"`
	Hits           []searchHitJSON `json:"hits"`
}

// RunSearch runs keyword or semantic search over the corpus.
func RunSearch(env Env, opts SearchOptions) error {
	if strings.TrimSpace(opts.Query) == "" {
		return errors.New("query is required")
	}
	if opts.Semantic && opts.Keyword {
		return errors.New("--semantic and --keyword are mutually exclusive")
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "json" {
		return fmt.Errorf("unsupported format %q (valid: text, json)", opts.Format)
	}
	if opts.Limit <= 0 {
		return errors.New("--limit must be greater than zero")
	}
	proj, err := env.Project()
	if err != nil {
		return err
	}
	if opts.Semantic {
		return runSemanticSearchCommand(env, proj, opts, format)
	}
	return runKeywordSearch(env, proj, opts, format)
}

func runSemanticSearchCommand(env Env, proj *Project, opts SearchOptions, format string) error {
	store := opts.Store
	if store == nil {
		resolved, err := storeFromEnv()
		if err != nil {
			return err
		}
		store = resolved
	}
	rt, err := resolveAIForProject(context.Background(), proj.Root, store, opts.runtimeFactory, nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return fmt.Errorf("semantic search is unavailable: %w", err)
	}
	result, err := runSemanticSearch(context.Background(), proj.Root, rt.Config, rt, opts.Query, opts.Statuses, semanticSearchOptions{})
	if err != nil {
		return err
	}
	hits := result.Hits
	if len(hits) > opts.Limit {
		hits = hits[:opts.Limit]
	}
	useColor := !opts.NoColor && env.StdoutIsTTY() && os.Getenv("NO_COLOR") == ""
	if format == "json" {
		body := searchJSON{
			Mode: "semantic", Query: opts.Query, Statuses: normalizeSearchStatuses(opts.Statuses), Limit: opts.Limit,
			EligibleCount: result.EligibleCount, StatusCounts: result.StatusCounts,
			Fallback: result.Fallback, FallbackKind: result.FallbackKind, FallbackReason: result.FallbackReason, Answer: result.Answer,
			Hits: make([]searchHitJSON, 0, len(hits)),
		}
		for _, hit := range hits {
			body.Hits = append(body.Hits, semanticHitJSON(proj.Repo, hit))
		}
		return printSearchJSON(env, body)
	}
	printSemanticFallbackNotice(env, result)
	if strings.TrimSpace(result.Answer) != "" {
		fmt.Fprint(env.Stdout, terminalmd.Render(result.Answer, terminalmd.Options{Color: useColor}))
		fmt.Fprintln(env.Stdout)
	}
	if len(hits) == 0 {
		fmt.Fprintln(env.Stdout, "No ADRs found")
		return nil
	}
	fmt.Fprintf(env.Stdout, "Found %d matches (semantic, %d eligible)\n", len(hits), result.EligibleCount)
	printSearchTable(env, hits, useColor, true)
	return nil
}

func runKeywordSearch(env Env, proj *Project, opts SearchOptions, format string) error {
	c, err := adr.NewCorpus(proj.Repo)
	if err != nil {
		return err
	}
	statuses := normalizeSearchStatuses(opts.Statuses)
	filter := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		filter[status] = true
	}
	allStatuses := len(filter) == 0
	statusCounts := map[string]int{}
	eligible := 0
	needle := strings.ToLower(strings.TrimSpace(opts.Query))
	type match struct {
		adr   *adr.ADR
		title bool
		path  string
	}
	matches := make([]match, 0)
	for _, a := range c.ADRs() {
		statusCounts[a.Frontmatter.Status]++
		if !allStatuses && !filter[a.Frontmatter.Status] {
			continue
		}
		eligible++
		titleMatch := strings.Contains(strings.ToLower(a.Title), needle)
		bodyMatch := strings.Contains(strings.ToLower(a.Body), needle)
		if !titleMatch && !bodyMatch {
			continue
		}
		path, pathErr := proj.Repo.FilePath(a.Frontmatter.ID)
		if pathErr != nil {
			path = ""
		}
		matches = append(matches, match{adr: a, title: titleMatch, path: path})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].title != matches[j].title {
			return matches[i].title
		}
		if matches[i].adr.Frontmatter.Date != matches[j].adr.Frontmatter.Date {
			return matches[i].adr.Frontmatter.Date > matches[j].adr.Frontmatter.Date
		}
		return matches[i].adr.Title < matches[j].adr.Title
	})
	if len(matches) > opts.Limit {
		matches = matches[:opts.Limit]
	}
	if format == "json" {
		body := searchJSON{
			Mode: "keyword", Query: opts.Query, Statuses: statuses, Limit: opts.Limit,
			EligibleCount: eligible, StatusCounts: statusCounts,
			Hits: make([]searchHitJSON, 0, len(matches)),
		}
		for _, m := range matches {
			body.Hits = append(body.Hits, searchHitJSON{
				ID: m.adr.Frontmatter.ID, ShortID: c.ShortID(m.adr.Frontmatter.ID),
				Reference: adrReferenceFor(proj.Repo, m.adr.Frontmatter.ID),
				Title:     m.adr.Title, Status: m.adr.Frontmatter.Status,
				Date: m.adr.Frontmatter.Date, Path: m.path,
			})
		}
		return printSearchJSON(env, body)
	}
	if len(matches) == 0 {
		fmt.Fprintln(env.Stdout, "No ADRs found")
		return nil
	}
	fmt.Fprintf(env.Stdout, "Found %d matches (keyword, %d eligible)\n", len(matches), eligible)
	hits := make([]aisearch.Hit, 0, len(matches))
	for _, m := range matches {
		hits = append(hits, aisearch.Hit{
			ID: m.adr.Frontmatter.ID, Reference: adrReferenceFor(proj.Repo, m.adr.Frontmatter.ID),
			Title: m.adr.Title, Status: m.adr.Frontmatter.Status, Date: m.adr.Frontmatter.Date,
		})
	}
	useColor := !opts.NoColor && env.StdoutIsTTY() && os.Getenv("NO_COLOR") == ""
	printSearchTable(env, hits, useColor, false)
	return nil
}

func semanticHitJSON(repo *adr.FSAdrRepository, hit aisearch.Hit) searchHitJSON {
	path, _ := repo.FilePath(hit.ID)
	return searchHitJSON{
		ID: hit.ID, ShortID: shortID(hit.ID), Reference: hit.Reference, Title: hit.Title,
		Status: hit.Status, Date: hit.Date, Score: hit.Score, Rating: hit.Rating, Path: path,
	}
}

func printSearchJSON(env Env, value searchJSON) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(env.Stdout, string(data))
	return err
}

func printSearchTable(env Env, hits []aisearch.Hit, color, semantic bool) {
	if len(hits) == 0 {
		fmt.Fprintln(env.Stdout, "No ADRs found")
		return
	}
	headers := []string{"#", "ID", "TITLE", "STATUS", "DATE"}
	if semantic {
		headers = []string{"#", "ID", "TITLE", "STATUS", "FIT"}
	}
	rows := make([][]string, 0, len(hits))
	for i, hit := range hits {
		title := hit.Title
		if semantic {
			rows = append(rows, []string{fmt.Sprintf("%d", i+1), shortID(hit.ID), title, hit.Status, hit.Rating})
		} else {
			rows = append(rows, []string{fmt.Sprintf("%d", i+1), shortID(hit.ID), title, hit.Status, hit.Date})
		}
	}
	printTable(env.Stdout, headers, rows, map[int]func(string) string{3: colorizeStatus}, colorizeHeader, color)
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
