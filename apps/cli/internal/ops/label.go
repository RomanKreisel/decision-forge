package ops

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// LabelSuggestOptions configures RunLabelSuggest.
type LabelSuggestOptions struct {
	Prefix string
	JSON   bool
}

// LabelSetOptions configures RunLabelSet.
type LabelSetOptions struct {
	Prefix string
	Labels []string
	Clear  bool
}

// LabelApplyOptions configures RunLabelApply.
type LabelApplyOptions struct {
	Prefix    string
	All       bool
	Labels    []string
	Heuristic bool
	DryRun    bool
	JSON      bool
}

type labelApplyResult struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Labels  []string `json:"labels"`
	Applied bool     `json:"applied"`
	Error   string   `json:"error,omitempty"`
}

// RunLabelSuggest prints AI label suggestions for one ADR without writing it.
func RunLabelSuggest(env Env, opts LabelSuggestOptions) error {
	proj, target, err := resolveLabelTarget(env, opts.Prefix)
	if err != nil {
		return err
	}
	result, err := labelSuggestionFor(proj, target)
	if err != nil {
		return err
	}
	if opts.JSON {
		return writeJSON(env, result)
	}
	printLabelSuggestion(env.Stdout, result)
	return nil
}

// RunLabelSet writes an explicit label selection (or clears it).
func RunLabelSet(env Env, opts LabelSetOptions) error {
	proj, target, err := resolveLabelTarget(env, opts.Prefix)
	if err != nil {
		return err
	}
	if !opts.Clear && len(opts.Labels) == 0 {
		return fmt.Errorf("provide --label values or --clear")
	}
	labels := opts.Labels
	if opts.Clear {
		labels = nil
	}
	if err := writeADRabels(proj, target, labels); err != nil {
		return err
	}
	if len(labels) == 0 {
		fmt.Fprintf(env.Stdout, "%s: labels cleared\n", target.Frontmatter.ID)
	} else {
		fmt.Fprintf(env.Stdout, "%s: labels = %s\n", target.Frontmatter.ID, strings.Join(labels, ", "))
	}
	return nil
}

// RunLabelApply suggests labels (AI, heuristic, or explicit) and writes them.
func RunLabelApply(env Env, opts LabelApplyOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	targets, err := labelTargets(proj, opts.Prefix, opts.All)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return fmt.Errorf("no ADRs selected")
	}
	taxonomy := proj.EffectiveLabels()
	results := make([]labelApplyResult, 0, len(targets))
	for _, target := range targets {
		entry := labelApplyResult{ID: target.Frontmatter.ID, Title: target.Title}
		var labels []string
		switch {
		case len(opts.Labels) > 0:
			labels = opts.Labels
		case opts.Heuristic:
			labels = heuristicLabels(target, taxonomy)
		default:
			suggestion, suggestErr := labelSuggestionFor(proj, target)
			if suggestErr != nil {
				entry.Error = suggestErr.Error()
				results = append(results, entry)
				continue
			}
			labels = suggestion.Suggested
		}
		labels = trimLabelsToTaxonomy(labels, taxonomy)
		if err := config.ValidateLabels(labels); err != nil {
			entry.Error = err.Error()
			results = append(results, entry)
			continue
		}
		entry.Labels = labels
		if slices.Equal(target.Frontmatter.Labels, labels) {
			results = append(results, entry)
			continue
		}
		if !opts.DryRun {
			if err := writeADRabels(proj, target, labels); err != nil {
				entry.Error = err.Error()
				results = append(results, entry)
				continue
			}
			entry.Applied = true
		}
		results = append(results, entry)
	}
	if opts.JSON {
		return writeJSON(env, results)
	}
	for _, result := range results {
		switch {
		case result.Error != "":
			fmt.Fprintf(env.Stderr, "%s: %s\n", result.Title, result.Error)
		case opts.DryRun:
			fmt.Fprintf(env.Stdout, "%s: %s\n", result.Title, strings.Join(result.Labels, ", "))
		case result.Applied:
			fmt.Fprintf(env.Stdout, "%s: applied %s\n", result.Title, strings.Join(result.Labels, ", "))
		default:
			fmt.Fprintf(env.Stdout, "%s: unchanged\n", result.Title)
		}
	}
	return nil
}

func resolveLabelTarget(env Env, prefix string) (*Project, *adr.ADR, error) {
	proj, err := env.Project()
	if err != nil {
		return nil, nil, err
	}
	targets, err := labelTargets(proj, prefix, false)
	if err != nil {
		return nil, nil, err
	}
	return proj, targets[0], nil
}

func labelTargets(proj *Project, prefix string, all bool) ([]*adr.ADR, error) {
	corpus, err := adr.NewCorpus(proj.Repo)
	if err != nil {
		return nil, err
	}
	if all {
		return corpus.ADRs(), nil
	}
	if strings.TrimSpace(prefix) == "" {
		return nil, fmt.Errorf("provide a UUID prefix or --all")
	}
	target, err := corpus.ResolveByUUIDPrefix(prefix)
	if err != nil {
		return nil, err
	}
	return []*adr.ADR{target}, nil
}

func labelSuggestionFor(proj *Project, target *adr.ADR) (*api.LabelSuggestionResultBody, error) {
	store, err := storeFromEnv()
	if err != nil {
		return nil, err
	}
	rt, err := resolveAIForProject(context.Background(), proj.Root, store, nil, nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, fmt.Errorf("AI is unavailable for label suggestions: %w", err)
	}
	result, err := suggestAdrLabels(context.Background(), rt.Provider, rt.Config, api.LabelSuggestionBody{
		Title:         target.Title,
		Body:          target.Body,
		Status:        target.Frontmatter.Status,
		CurrentLabels: target.Frontmatter.Labels,
	})
	if err != nil {
		return nil, err
	}
	if !result.Available {
		return nil, fmt.Errorf("AI is unavailable for label suggestions")
	}
	return result, nil
}

func writeADRabels(proj *Project, target *adr.ADR, labels []string) error {
	taxonomy := proj.EffectiveLabels()
	labels = trimLabels(labels)
	if err := config.ValidateLabels(labels); err != nil {
		return err
	}
	allowed := make(map[string]bool, len(taxonomy))
	for _, label := range taxonomy {
		allowed[label] = true
	}
	for _, label := range labels {
		if !allowed[label] {
			return fmt.Errorf("label %q is not defined for this project", label)
		}
	}
	current, etag, err := proj.Repo.GetByUUID(target.Frontmatter.ID)
	if err != nil {
		return err
	}
	updated := *current
	updated.Frontmatter.Labels = labels
	if _, _, err := proj.Repo.Update(target.Frontmatter.ID, &updated, etag); err != nil {
		return err
	}
	return nil
}

func trimLabels(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = strings.TrimSpace(label)
	}
	return out
}

func trimLabelsToTaxonomy(labels, taxonomy []string) []string {
	if len(labels) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(taxonomy))
	for _, label := range taxonomy {
		allowed[label] = true
	}
	out := make([]string, 0, len(labels))
	seen := make(map[string]bool, len(labels))
	for _, raw := range labels {
		label := strings.TrimSpace(raw)
		if label == "" || !allowed[label] || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return out
}

// heuristicKeywords drives the deterministic fallback used when AI is not
// configured. Title matches weigh more than body matches; the score threshold
// keeps generic words from labelling every ADR.
var heuristicKeywords = map[string][]string{
	"AI":          {"ai", "llm", "model", "openrouter", "opencode", "agent", "prompt", "semantic", "embedding", "mcp", "interview", "question"},
	"Security":    {"security", "ssrf", "auth", "secret", "keychain", "csrf", "xss", "csp", "token", "session", "bootstrap", "oidc", "access", "permission", "isolation", "protection", "confirmation"},
	"Data":        {"data", "storage", "database", "sqlite", "bbolt", "filesystem", "file", "attachment", "export", "cache", "sidecar", "embedding", "index", "reference", "canonical", "retrieval", "state", "corpus", "store"},
	"UX":          {"ui", "web", "angular", "component", "frontend", "css", "theme", "accessib", "mermaid", "editor", "markdown", "design", "transloco", "primeng", "material", "site", "print", "browser", "preview", "question"},
	"Technology":  {"go", "cli", "command", "flag", "terminal", "package", "api", "http", "server", "service", "provider", "angular", "openapi", "codegen", "typescript", "jsonl", "sse", "protocol", "stdio", "workspace", "local-first", "signals", "module", "structure", "schema", "canonical", "static", "client"},
	"Quality":     {"test", "lint", "unit", "e2e", "playwright", "quality", "review", "validation", "validate", "fixture"},
	"Operations":  {"build", "deploy", "docker", "release", "ci", "pipeline", "watcher", "sync", "server", "backend", "hosting", "launcher", "operational", "serverless", "desktop"},
	"Reliability": {"reliability", "availability", "recovery", "resilience", "retry", "timeout", "crash", "locking", "etag", "optimistic", "conflict", "atomic", "external-writer", "undo", "journal"},
	"Performance": {"performance", "cache", "index", "latency", "embedding", "vector", "scal", "memory", "streaming"},
	"Process":     {"process", "decision", "template", "interview", "workflow", "plan", "governance", "configuration", "schema", "settings", "layout", "amend", "boundary", "ownership"},
	"Product":     {"product", "feature", "scope", "requirement", "workspace", "project", "session", "user", "organization", "domain", "modes"},
}

var shortKeywordPatterns = map[string]*regexp.Regexp{
	"ai": regexp.MustCompile(`\bai\b`),
	"go": regexp.MustCompile(`\bgo\b`),
	"ui": regexp.MustCompile(`\bui\b`),
	"ci": regexp.MustCompile(`\bci\b`),
}

// heuristicLabels is the deterministic fallback used when AI is not configured.
func heuristicLabels(target *adr.ADR, taxonomy []string) []string {
	title := strings.ToLower(target.Title)
	body := strings.ToLower(target.Body)
	type scored struct {
		label string
		score int
	}
	var candidates []scored
	for _, label := range taxonomy {
		score := 0
		for _, keyword := range heuristicKeywords[label] {
			if containsHeuristicKeyword(title, keyword) {
				score += 5
			}
			if containsHeuristicKeyword(body, keyword) {
				score++
			}
		}
		if score >= 3 {
			candidates = append(candidates, scored{label: label, score: score})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	out := make([]string, 0, min(len(candidates), 3))
	for _, candidate := range candidates {
		out = append(out, candidate.label)
		if len(out) == 3 {
			break
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, fallback := range []string{"Technology", "Process"} {
		if slices.Contains(taxonomy, fallback) {
			return []string{fallback}
		}
	}
	return nil
}

func containsHeuristicKeyword(text, keyword string) bool {
	if pattern, ok := shortKeywordPatterns[keyword]; ok {
		return pattern.MatchString(text)
	}
	return strings.Contains(text, keyword)
}

func printLabelSuggestion(w io.Writer, result *api.LabelSuggestionResultBody) {
	fmt.Fprintf(w, "Suggested: %s\n", strings.Join(result.Suggested, ", "))
	if len(result.Added) > 0 {
		fmt.Fprintf(w, "Added: %s\n", strings.Join(result.Added, ", "))
	}
	if len(result.Removed) > 0 {
		fmt.Fprintf(w, "Removed: %s\n", strings.Join(result.Removed, ", "))
	}
}

// maybeSuggestLabels is the post-editor hook. It is quiet when AI is not
// configured, the stream is not a TTY, or the model has no suggestions.
func maybeSuggestLabels(env Env, proj *Project, uuid string) {
	if env.StdoutIsTTY == nil || !env.StdoutIsTTY() {
		return
	}
	current, _, err := proj.Repo.GetByUUID(uuid)
	if err != nil {
		return
	}
	result, err := labelSuggestionFor(proj, current)
	if err != nil || len(result.Suggested) == 0 {
		return
	}
	printLabelSuggestion(env.Stdout, result)
	fmt.Fprint(env.Stdout, "Apply these labels? [y/N] ")
	line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y") {
		return
	}
	if err := writeADRabels(proj, current, result.Suggested); err != nil {
		fmt.Fprintf(env.Stderr, "apply labels: %v\n", err)
	}
}

// labelApplyJSON is a small helper for tests and callers that need the wire shape.
func labelApplyJSON(results []labelApplyResult) ([]byte, error) {
	return json.Marshal(results)
}
