package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/romankreisel/decision-forge/apps/cli/internal/terminalmd"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// AIAskOptions configures `dfcli ai ask`.
type AIAskOptions struct {
	Query          string
	Statuses       []string
	Limit          int
	Format         string
	NoColor        bool
	Store          secrets.Store
	runtimeFactory aiRuntimeFactory
}

// RunAIAsk is the CLI face of the SPA's semantic-search answer card. It treats
// every input as a question, always runs the answer stage, and lists the
// ranked source ADRs so the answer can be audited.
func RunAIAsk(env Env, opts AIAskOptions) error {
	if strings.TrimSpace(opts.Query) == "" {
		return errors.New("question is required")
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
		return fmt.Errorf("AI is unavailable: %w", err)
	}
	result, err := runSemanticSearch(context.Background(), proj.Root, rt.Config, rt, opts.Query, opts.Statuses, semanticSearchOptions{ForceAnswer: true})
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
			Fallback: result.Fallback, FallbackReason: result.FallbackReason, Answer: result.Answer,
			Hits: make([]searchHitJSON, 0, len(hits)),
		}
		for _, hit := range hits {
			body.Hits = append(body.Hits, semanticHitJSON(proj.Repo, hit))
		}
		return printSearchJSON(env, body)
	}
	if result.Fallback {
		fmt.Fprintf(env.Stderr, "semantic rerank unavailable: %s\n", result.FallbackReason)
	}
	if strings.TrimSpace(result.Answer) != "" {
		fmt.Fprint(env.Stdout, terminalmd.Render(result.Answer, terminalmd.Options{Color: useColor}))
		fmt.Fprintln(env.Stdout)
	} else {
		fmt.Fprintln(env.Stderr, "the search model returned no answer; showing ranked ADRs")
	}
	fmt.Fprintln(env.Stdout, "Ranked sources:")
	printSearchTable(env, hits, useColor, true)
	return nil
}
