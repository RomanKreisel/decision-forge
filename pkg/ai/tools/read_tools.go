package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/websearch"
)

// Deps holds the injected dependencies of the tool registry. Every dependency
// is a function or interface so the ops wiring layer decides how they resolve
// per request (project config, keychain, provider). No tool imports another
// tool and none touch HTTP or SSE.
type Deps struct {
	// Repo resolves the ADR repository of the current project.
	Repo func() (*adr.FSAdrRepository, error)
	// Attachments resolves the current project's attachment store; nil omits
	// the attachment tools.
	Attachments func() (*adr.AttachmentStore, error)
	// Templates resolves the configured template store.
	Templates func() (*adrtemplate.Store, error)
	// Config resolves the current project configuration (values only; the
	// keychain key is never part of it).
	Config func() (*config.Config, error)
	// ProjectRoot resolves the project root directory for file access.
	ProjectRoot func() (string, error)
	// CLIHelp renders the same text as `dfcli ... --help`; nil omits the tool.
	CLIHelp func(...string) (string, error)
	// Changes is the app-owned undo store; nil disables write tools.
	Changes *changes.Store
	// Targets reads and writes the files a change undo acts on.
	Targets changes.TargetStore
	// Run carries the run ID, mode, dirty target, and stream notifier.
	Run RunInfo
	// RagSearch performs semantic retrieval over the corpus.
	RagSearch RagSearcher
	// Summarizer resolves cached LLM summaries and labels for ADR listings.
	// Nil leaves listings unenriched.
	Summarizer AdrSummarizer
	// Web performs web research; nil disables the web tools.
	Web *websearch.Service
	// Now returns the current time; nil falls back to time.Now.
	Now func() time.Time
	// NewUUID generates UUID v4 strings; nil falls back to uuid generation.
	NewUUID func() string
}

// RagHit is one retrieval hit as seen by the tools.
type RagHit struct {
	ID     string
	Title  string
	Status string
	Date   string
	Score  string
}

// RagSearcher is the retrieval seam the search_adrs tool consumes.
type RagSearcher interface {
	Search(ctx context.Context, query string, statuses []string) ([]RagHit, error)
}

// AdrSummary is one cached LLM enrichment of an ADR.
type AdrSummary struct {
	Summary string
}

// AdrSummarizer is the enrichment seam the list_adrs tool consumes. Implementations
// may generate missing sidecars; callers treat failures as non-fatal.
type AdrSummarizer interface {
	Summarize(ctx context.Context) (map[string]AdrSummary, error)
}

// NewRegistry builds the full registry for the given dependencies. Tools
// whose backing dependency is nil are omitted so the model's tool list always
// reflects what can actually run.
func NewRegistry(deps Deps) *Registry {
	var list []*Tool
	appendIf := func(tool *Tool, ok bool) {
		if ok {
			list = append(list, tool)
		}
	}
	list = append(list,
		listAdrsTool(deps),
		searchAdrsKeywordTool(deps),
		readAdrTool(deps),
		readTemplateTool(deps),
		readConfigTool(deps),
		currentDatetimeTool(deps),
		generateUUIDTool(deps),
		calculateTool(),
	)
	appendIf(readAdrSamplesTool(deps), deps.Repo != nil)
	appendIf(askUserTool(deps), deps.Run.Notifier != nil)
	appendIf(searchAdrsTool(deps), deps.RagSearch != nil)
	appendIf(readProjectFileTool(deps), deps.ProjectRoot != nil)
	appendIf(listAdrAttachmentsTool(deps), deps.Attachments != nil)
	appendIf(readAdrAttachmentTool(deps), deps.Attachments != nil)
	appendIf(cliHelpTool(deps), deps.CLIHelp != nil)
	appendIf(lintAdrTool(deps), deps.Repo != nil)
	appendIf(lintAllAdrsTool(deps), deps.Repo != nil)
	appendIf(webSearchTool(deps), deps.Web != nil && deps.Web.SearchAvailable())
	appendIf(webFetchTool(deps), deps.Web != nil && deps.Web.FetchAvailable())
	if deps.Changes != nil && deps.Targets != nil && deps.Run.EditMode() {
		list = append(list,
			createAdrTool(deps),
			updateAdrTool(deps),
			supersedeAdrTool(deps),
			deleteAdrTool(deps),
			changeTemplateTool(deps),
		)
		if deps.Attachments != nil {
			list = append(list,
				uploadAdrAttachmentTool(deps),
				replaceAdrAttachmentTool(deps),
				deleteAdrAttachmentTool(deps),
			)
		}
	}
	if deps.Run.Notifier != nil {
		list = append(list,
			openPageTool(deps),
			openAdrTool(deps),
			openChangesTool(deps),
			openSearchResultsTool(deps),
		)
	}
	return NewRegistryNamed(list)
}

// NewRegistryNamed indexes tools by name (exposed for tests that build
// partial registries).
func NewRegistryNamed(list []*Tool) *Registry {
	registry := NewRegistryBase()
	for _, tool := range list {
		registry.tools[tool.name] = tool
		registry.order = append(registry.order, tool.name)
	}
	sort.Strings(registry.order)
	return registry
}

// NewRegistryBase returns an empty registry.
func NewRegistryBase() *Registry {
	return &Registry{tools: map[string]*Tool{}}
}

// ---------- helpers ----------

// requireRepo resolves the repository or fails the tool call.
func requireRepo(deps Deps) (*adr.FSAdrRepository, error) {
	if deps.Repo == nil {
		return nil, fmt.Errorf("no project is open")
	}
	repo, err := deps.Repo()
	if err != nil {
		return nil, err
	}
	return repo, nil
}

// resolveRef resolves an adr:// reference, a filename, or a UUID/prefix.
func resolveRef(repo *adr.FSAdrRepository, reference string) (*adr.ADR, error) {
	reference = strings.TrimSpace(reference)
	if parsed, ok := adr.ParseAdrRefValue(reference); ok {
		a, _, err := repo.GetByUUID(parsed.UUID)
		return a, err
	}
	return repo.ResolveByUUIDPrefix(reference)
}

// refFor returns the canonical adr:// reference of an ADR based on its actual
// on-disk filename when available.
func refFor(repo *adr.FSAdrRepository, a *adr.ADR) string {
	filename := adr.CanonicalFilename(a)
	if actual, err := repo.Filename(a.Frontmatter.ID); err == nil {
		filename = actual
	}
	if parsed, ok := adr.ParseAdrFilename(filename); ok {
		return parsed.String()
	}
	// The UUID is a valid slug shape and is only a hint; reference
	// resolution always uses the UUID.
	return adr.AdrRef{UUID: a.Frontmatter.ID, Slug: a.Frontmatter.ID}.String()
}

func nowFn(deps Deps) time.Time {
	if deps.Now != nil {
		return deps.Now()
	}
	return time.Now()
}

// ---------- read-only tools ----------

func listAdrsTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "list_adrs",
		description: "List all ADRs with reference, title, status, and date. Two opt-in flags add expensive output: aiEnrich adds AI labels/summaries (may generate missing summaries), and includeReferences adds compact outgoing links, supersededBy, and backlinks as shortest unique UUID prefixes. Leave both false unless that data is needed.",
		parameters: schema(map[string]param{
			"aiEnrich": {
				Type:        "boolean",
				Description: "Include AI-generated labels and summaries. Can be slow when summaries are missing and makes the response larger.",
			},
			"includeReferences": {
				Type:        "boolean",
				Description: "Include compact links, supersededBy, and backlinks as shortest unique UUID prefixes. Larger output; use only for reference analysis.",
			},
		}, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				AIEnrich          bool `json:"aiEnrich"`
				IncludeReferences bool `json:"includeReferences"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, err := requireRepo(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			entries, err := repo.AllWithPaths()
			if err != nil {
				return agent.ToolResult{}, err
			}
			adrs := make([]*adr.ADR, len(entries))
			filenames := make(map[string]string, len(entries))
			ids := make([]string, 0, len(entries))
			for i := range entries {
				adrs[i] = &entries[i].ADR
				filenames[strings.ToLower(filepath.Base(entries[i].Path))] = entries[i].Frontmatter.ID
				if entries[i].Frontmatter.ID != "" {
					ids = append(ids, entries[i].Frontmatter.ID)
				}
			}
			sort.Slice(adrs, func(i, j int) bool {
				if adrs[i].Frontmatter.Date != adrs[j].Frontmatter.Date {
					return adrs[i].Frontmatter.Date > adrs[j].Frontmatter.Date
				}
				return adrs[i].Title < adrs[j].Title
			})

			var summaries map[string]AdrSummary
			if args.AIEnrich {
				// Enrichment is best effort: a provider failure or disabled AI
				// must never prevent the plain listing.
				summaries = resolveAdrSummaries(ctx, deps)
			}
			var graph *adr.ReferenceGraph
			if args.IncludeReferences {
				graph = adr.BuildReferenceGraph(adrs, filenames)
			}
			short := func(uuid string) string { return adr.ShortestUniquePrefix(uuid, ids) }

			lines := make([]string, 0, len(adrs))
			enriched := 0
			for _, a := range adrs {
				line := fmt.Sprintf("%s | %s | %s | %s",
					refFor(repo, a), a.Title, a.Frontmatter.Status, a.Frontmatter.Date)
				labels := "-"
				if len(a.Frontmatter.Labels) > 0 {
					labels = strings.Join(a.Frontmatter.Labels, ", ")
				}
				if args.AIEnrich {
					summary := "-"
					if summaryValue, ok := summaries[a.Frontmatter.ID]; ok && strings.TrimSpace(summaryValue.Summary) != "" {
						summary = summaryValue.Summary
						enriched++
					}
					line += " | labels: " + labels + " | " + summary
				} else {
					line += " | labels: " + labels
				}
				if graph != nil {
					var links, superseded, backlinks []string
					for _, edge := range graph.Outgoing(a.Frontmatter.ID) {
						if edge.Kind == adr.RefSupersededBy {
							superseded = appendUnique(superseded, short(edge.To))
						} else {
							links = appendUnique(links, short(edge.To))
						}
					}
					for _, edge := range graph.Incoming(a.Frontmatter.ID) {
						backlinks = appendUnique(backlinks, short(edge.From))
					}
					var parts []string
					if len(links) > 0 {
						parts = append(parts, "links="+strings.Join(links, ","))
					}
					if len(superseded) > 0 {
						parts = append(parts, "supersededBy="+strings.Join(superseded, ","))
					}
					if len(backlinks) > 0 {
						parts = append(parts, "backlinks="+strings.Join(backlinks, ","))
					}
					if len(parts) > 0 {
						line += " | " + strings.Join(parts, "; ")
					}
				}
				lines = append(lines, line)
			}
			if len(lines) == 0 {
				return agent.ToolResult{Content: "The project has no ADRs yet.", Summary: "no ADRs"}, nil
			}
			format := "reference | title | status | date | labels"
			if args.AIEnrich {
				format += " | summary"
			}
			if graph != nil {
				format += " | references"
			}
			content := "ADR listing (" + format + "):\n" + strings.Join(lines, "\n")
			summary := fmt.Sprintf("listed %d ADRs", len(lines))
			if enriched > 0 {
				summary = fmt.Sprintf("listed %d ADRs (%d with AI summaries)", len(lines), enriched)
			}
			if graph != nil {
				summary += "; references included"
			}
			return agent.ToolResult{Content: content, Summary: summary}, nil
		},
	}
}

func appendUnique(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

// resolveAdrSummaries returns whatever enrichment the summarizer can provide.
// Partial results are used even when generation also reports an error.
func resolveAdrSummaries(ctx context.Context, deps Deps) map[string]AdrSummary {
	if deps.Summarizer == nil {
		return nil
	}
	summaries, _ := deps.Summarizer.Summarize(ctx)
	return summaries
}

func readAdrTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "read_adr",
		description: "Read one ADR by adr:// reference, filename, or UUID (or prefix): metadata plus Markdown body.",
		parameters:  schema(map[string]param{"reference": {Type: "string", Description: "adr:// reference, filename, or UUID (prefix allowed)"}}, []string{"reference"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, err := requireRepo(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			a, err := resolveRef(repo, args.Reference)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("resolve ADR %q: %w", args.Reference, err)
			}
			var lines []string
			lines = append(lines,
				fmt.Sprintf("Reference: %s", refFor(repo, a)),
				fmt.Sprintf("Title: %s", a.Title),
				fmt.Sprintf("Status: %s", a.Frontmatter.Status),
				fmt.Sprintf("Date: %s", a.Frontmatter.Date),
			)
			if a.Frontmatter.SupersededBy != "" {
				lines = append(lines, "SupersededBy: "+a.Frontmatter.SupersededBy)
			}
			if a.Frontmatter.Notes != "" {
				lines = append(lines, "Notes: "+a.Frontmatter.Notes)
			}
			for _, role := range []struct {
				label   string
				members []adr.RoleMember
			}{
				{label: "Decision maker", members: a.Frontmatter.DecisionMakers},
				{label: "Consulted", members: a.Frontmatter.Consulted},
				{label: "Informed", members: a.Frontmatter.Informed},
			} {
				for _, p := range role.members {
					line := fmt.Sprintf("%s: %s <%s>", role.label, p.Name, p.Email)
					if p.Stance != "" {
						line += " (" + p.Stance + ")"
					}
					lines = append(lines, line)
				}
			}
			lines = append(lines, "", a.Body)
			return agent.ToolResult{
				Content: truncate(strings.Join(lines, "\n"), ContentCap),
				Summary: fmt.Sprintf("read %q", a.Title),
				Target:  &agent.ToolTarget{Reference: refFor(repo, a), Title: a.Title, Kind: "read"},
			}, nil
		},
	}
}

func searchAdrsTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "search_adrs",
		description: "Semantic search over the ADR corpus; returns the most relevant ADRs ranked by embedding similarity. Prefer search_adrs_keyword for exact text, titles, or reference lookup; this tool is slower because it embeds and reranks. statuses is required: pass every status involved in the request (proposed, accepted, deprecated, superseded, rejected); never assume accepted-only. Treat the order as the ranking (rank 1 is the best match); the absolute score is not a probability, and a modest score can still be the right hit.",
		parameters: schema(map[string]param{
			"query":    {Type: "string", Description: "Natural-language search query"},
			"statuses": {Type: "array", Items: &param{Type: "string"}, Description: "Required statuses involved in the request; allowed values: proposed, accepted, deprecated, superseded, rejected"},
		}, []string{"query", "statuses"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Query    string   `json:"query"`
				Statuses []string `json:"statuses"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			if len(args.Statuses) == 0 {
				return agent.ToolResult{}, fmt.Errorf("statuses is required; include every status the request involves (%s)", strings.Join(statusesEnum, ", "))
			}
			statuses := make([]string, 0, len(args.Statuses))
			seen := map[string]bool{}
			for _, value := range args.Statuses {
				status := strings.ToLower(strings.TrimSpace(value))
				if status == "" {
					continue
				}
				if !slices.Contains(statusesEnum, status) {
					return agent.ToolResult{}, fmt.Errorf("unknown status %q; allowed values: %s", value, strings.Join(statusesEnum, ", "))
				}
				if !seen[status] {
					seen[status] = true
					statuses = append(statuses, status)
				}
			}
			if len(statuses) == 0 {
				return agent.ToolResult{}, fmt.Errorf("statuses is required; include every status the request involves (%s)", strings.Join(statusesEnum, ", "))
			}
			hits, err := deps.RagSearch.Search(ctx, args.Query, statuses)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("search failed: %w", err)
			}
			scope := fmt.Sprintf("Scope: explicit status filter %s.", strings.Join(statuses, ", "))
			if len(hits) == 0 {
				return agent.ToolResult{
					Content: "No ADRs matched the query. " + scope,
					Summary: "search: no matches",
				}, nil
			}
			repo, repoErr := requireRepo(deps)
			results := make([]agent.ResultItem, 0, len(hits))
			lines := make([]string, 0, len(hits))
			for _, hit := range hits {
				reference := "adr://" + hit.ID
				if repo != nil && repoErr == nil {
					if a, _, getErr := repo.GetByUUID(hit.ID); getErr == nil {
						reference = refFor(repo, a)
					}
				}
				lines = append(lines, fmt.Sprintf("%s | %s | %s | %s", reference, hit.Title, hit.Status, hit.Score))
				results = append(results, agent.ResultItem{
					Reference: reference,
					Title:     hit.Title,
					Snippet:   "",
					Score:     hit.Score,
				})
			}
			return agent.ToolResult{
				Content: "Search results (reference | title | status | score):\n" + strings.Join(lines, "\n") + "\n\n" + scope,
				Summary: fmt.Sprintf("search: %d results", len(lines)),
				Results: results,
			}, nil
		},
	}
}

func searchAdrsKeywordTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "search_adrs_keyword",
		description: "Fast literal search over ADR titles, status, notes, roles, and bodies. Returns short snippets with locations; no embeddings or AI reranking. Use this for exact text or reference lookup.",
		parameters: schema(map[string]param{
			"query": {Type: "string", Description: "Literal text to find, case-insensitive"},
		}, []string{"query"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Query string `json:"query"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			query := strings.TrimSpace(args.Query)
			if query == "" {
				return agent.ToolResult{}, fmt.Errorf("query is required")
			}
			repo, err := requireRepo(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			adrs, err := repo.All()
			if err != nil {
				return agent.ToolResult{}, err
			}
			sort.Slice(adrs, func(i, j int) bool {
				if adrs[i].Frontmatter.Date != adrs[j].Frontmatter.Date {
					return adrs[i].Frontmatter.Date > adrs[j].Frontmatter.Date
				}
				return adrs[i].Title < adrs[j].Title
			})
			needle := strings.ToLower(query)
			lines := make([]string, 0, 20)
			results := make([]agent.ResultItem, 0, 20)
			total := 0
			for _, a := range adrs {
				location, snippet, ok := keywordMatch(a, needle)
				if !ok {
					continue
				}
				total++
				if len(lines) >= 20 {
					continue
				}
				reference := refFor(repo, a)
				lines = append(lines, fmt.Sprintf("%s | %s | %s | %s | %s", reference, a.Title, a.Frontmatter.Status, location, snippet))
				results = append(results, agent.ResultItem{Reference: reference, Title: a.Title, Snippet: snippet})
			}
			if total == 0 {
				return agent.ToolResult{Content: fmt.Sprintf("No literal matches for %q.", query), Summary: "keyword: no matches"}, nil
			}
			header := "Keyword matches (reference | title | status | location | snippet):\n"
			content := header + strings.Join(lines, "\n")
			if total > len(lines) {
				content += fmt.Sprintf("\n\n[showing first %d of %d matches]", len(lines), total)
			}
			return agent.ToolResult{
				Content: content,
				Summary: fmt.Sprintf("keyword: %d matches", total),
				Results: results,
			}, nil
		},
	}
}

// keywordMatch returns the first matching location and a short snippet.
func keywordMatch(a *adr.ADR, needle string) (string, string, bool) {
	candidates := []struct {
		location string
		text     string
	}{
		{"title", a.Title},
		{"status", a.Frontmatter.Status},
		{"notes", a.Frontmatter.Notes},
	}
	for _, candidate := range candidates {
		if location, snippet, ok := matchLine(candidate.location, candidate.text, needle); ok {
			return location, snippet, true
		}
	}
	for _, role := range []struct {
		label   string
		members []adr.RoleMember
	}{
		{label: "decision-maker", members: a.Frontmatter.DecisionMakers},
		{label: "consulted", members: a.Frontmatter.Consulted},
		{label: "informed", members: a.Frontmatter.Informed},
	} {
		for i, p := range role.members {
			if location, snippet, ok := matchLine(fmt.Sprintf("%s %d", role.label, i+1), p.Name+" <"+p.Email+"> "+p.Stance, needle); ok {
				return location, snippet, true
			}
		}
	}
	for i, line := range strings.Split(a.Body, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			return fmt.Sprintf("body:%d", i+1), keywordSnippet(line), true
		}
	}
	return "", "", false
}

func matchLine(location, text, needle string) (string, string, bool) {
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			if i > 0 {
				location = fmt.Sprintf("%s:%d", location, i+1)
			}
			return location, keywordSnippet(line), true
		}
	}
	return "", "", false
}

func keywordSnippet(line string) string {
	line = strings.TrimSpace(line)
	if len(line) > 200 {
		return line[:200] + "…"
	}
	return line
}

func readTemplateTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "read_template",
		description: "Read a configured ADR template by name (empty name selects the primary template). Use this instead of read_project_file for configured templates: the configured path is relative to the ADR directory, not the project root.",
		parameters: schema(map[string]param{
			"name": {Type: "string", Description: "Configured template name; omit for the primary template"},
		}, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Name string `json:"name"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			if deps.Templates == nil {
				return agent.ToolResult{}, fmt.Errorf("templates are not available")
			}
			store, err := deps.Templates()
			if err != nil {
				return agent.ToolResult{}, err
			}
			template, err := store.ReadByName(args.Name)
			if err != nil {
				return agent.ToolResult{}, err
			}
			return agent.ToolResult{
				Content: fmt.Sprintf("Template %q (%s):\n\n%s", template.Name, template.Path, truncate(string(template.Content), ContentCap)),
				Summary: fmt.Sprintf("read template %q", template.Name),
			}, nil
		},
	}
}

func readConfigTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "read_config",
		description: "Read the project configuration values (ADR directory, templates, AI settings). Secrets are never included.",
		parameters:  schema(nil, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			if err := noArgs(arguments); err != nil {
				return agent.ToolResult{}, err
			}
			if deps.Config == nil {
				return agent.ToolResult{}, fmt.Errorf("configuration is not available")
			}
			cfg, err := deps.Config()
			if err != nil {
				return agent.ToolResult{}, err
			}
			templates := make([]map[string]string, 0, len(cfg.Templates))
			for _, t := range cfg.Templates {
				templates = append(templates, map[string]string{
					"name":        t.Name,
					"path":        t.Path,
					"pathBase":    "adrDir",
					"projectPath": filepath.ToSlash(filepath.Join(cfg.AdrDir, filepath.FromSlash(t.Path))),
				})
			}
			body := map[string]any{
				"adrDir":              cfg.AdrDir,
				"templateCount":       len(cfg.Templates),
				"templates":           templates,
				"aiProvider":          cfg.AIProvider,
				"aiOpencodePlan":      cfg.AIOpenCodePlan,
				"aiEnabled":           cfg.AIEnabled,
				"aiEmbeddingModel":    cfg.EffectiveAIEmbeddingModel(),
				"aiChatModel":         cfg.EffectiveAIChatModel(),
				"aiSummaryModel":      cfg.EffectiveAISummaryModel(),
				"aiSearchModel":       cfg.EffectiveAISearchModel(),
				"aiCostCapUSD":        cfg.AICostCapUSD,
				"aiRunTimeoutSeconds": cfg.AIRunTimeoutSeconds,
				"aiWebSearchProvider": cfg.AIWebSearchProvider,
			}
			encoded, err := json.MarshalIndent(body, "", "  ")
			if err != nil {
				return agent.ToolResult{}, err
			}
			return agent.ToolResult{Content: string(encoded), Summary: "read config"}, nil
		},
	}
}

// secretDenyList is the file-pattern deny-list for read_project_file. Dot
// directories are already excluded by the traversal rule; these patterns
// catch secret-looking dot files and key material.
var secretDenyList = []string{".env*", "*.key", "*.pem", "*.p12", "*.pfx", "*credentials*", "*secret*"}

// maxPathDepth is not needed; depth is bounded by the walk itself.

func readProjectFileTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "read_project_file",
		description: "Read a text file from the project (read-only). Dot-directories, secret files (.env, keys, certificates), and binary-looking files are refused.",
		parameters: schema(map[string]param{
			"path": {Type: "string", Description: "Project-root-relative file path, e.g. docs/architecture.md. Configured template paths are relative to the ADR directory; use read_template for templates."},
		}, []string{"path"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Path string `json:"path"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			root, err := deps.ProjectRoot()
			if err != nil {
				return agent.ToolResult{}, err
			}
			clean, err := safeProjectPath(root, args.Path)
			if err != nil {
				return agent.ToolResult{}, err
			}
			if deniedSecretFile(clean) {
				return agent.ToolResult{}, fmt.Errorf("refusing to read %q: secret-like file", clean)
			}
			data, err := os.ReadFile(clean)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("read file: %w", err)
			}
			if looksBinary(data) {
				return agent.ToolResult{}, fmt.Errorf("refusing to read %q: binary content", args.Path)
			}
			rel, relErr := filepath.Rel(root, clean)
			if relErr != nil {
				rel = args.Path
			}
			return agent.ToolResult{
				Content: truncate(string(data), FileCap),
				Summary: fmt.Sprintf("read %s", filepath.ToSlash(rel)),
			}, nil
		},
	}
}

// safeProjectPath confines a project-relative path to the project root,
// refusing dot-directories and traversal.
func safeProjectPath(root, requested string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		return "", fmt.Errorf("path is empty")
	}
	joined := filepath.Clean(filepath.Join(root, requested))
	if joined != root && !strings.HasPrefix(joined, root+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the project root", requested)
	}
	rel, err := filepath.Rel(root, joined)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	for _, segment := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("refusing to read %q: dot-directory components are not readable", requested)
		}
	}
	// The lexical checks above do not stop a symlink or Windows junction inside
	// the project from pointing outside it. Resolve both roots and the target,
	// then verify the real target is still inside the real project root.
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve project root: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", requested, err)
	}
	resolvedRel, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || resolvedRel == ".." || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) || filepath.IsAbs(resolvedRel) {
		return "", fmt.Errorf("path %q escapes the project root", requested)
	}
	for _, segment := range strings.Split(filepath.ToSlash(resolvedRel), "/") {
		if segment != "." && strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("refusing to read %q: dot-directory components are not readable", requested)
		}
	}
	return resolved, nil
}

// deniedSecretFile reports whether the path matches the secret deny-list.
func deniedSecretFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	for _, pattern := range secretDenyList {
		if matched, _ := filepath.Match(pattern, base); matched {
			return true
		}
	}
	return false
}

// looksBinary reports whether data looks non-textual.
func looksBinary(data []byte) bool {
	limit := min(len(data), 8000)
	return slices.Contains(data[:limit], 0)
}

func lintAdrTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "lint_adr",
		description: "Run the lint catalog against one stored ADR by adr:// reference, filename, or UUID (or prefix).",
		parameters: schema(map[string]param{
			"reference": {Type: "string", Description: "adr:// reference, filename, or UUID (prefix allowed)"},
		}, []string{"reference"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, err := requireRepo(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			a, err := resolveRef(repo, args.Reference)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("resolve ADR %q: %w", args.Reference, err)
			}
			return lintResult(deps, repo, a)
		},
	}
}

func lintAllAdrsTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "lint_all_adrs",
		description: "Run the lint catalog against every ADR in the project and report all findings.",
		parameters:  schema(nil, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			if err := noArgs(arguments); err != nil {
				return agent.ToolResult{}, err
			}
			repo, err := requireRepo(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			corpus, err := adr.NewCorpus(repo)
			if err != nil {
				return agent.ToolResult{}, err
			}
			all := lintCorpus(deps, corpus, "")
			if len(all) == 0 {
				return agent.ToolResult{Content: "No lint findings. The corpus is clean.", Summary: "lint: clean"}, nil
			}
			var lines []string
			total := 0
			for _, entry := range all {
				for _, f := range entry.Findings {
					total++
					lines = append(lines, fmt.Sprintf("%s [%s] %s (%s)", refFor(repo, entry.ADR), f.Severity, f.Message, f.Code))
				}
			}
			return agent.ToolResult{
				Content: strings.Join(lines, "\n"),
				Summary: fmt.Sprintf("lint: %d findings", total),
			}, nil
		},
	}
}

// lintCorpus runs the corpus lint with the project taxonomy when config is
// available, and falls back to the unconfigured rule set otherwise.
func lintCorpus(deps Deps, corpus *adr.Corpus, uuid string) []adr.ADRFindings {
	if deps.Config != nil {
		if cfg, err := deps.Config(); err == nil && cfg != nil {
			if uuid == "" {
				return corpus.LintAllConfigured(cfg.EffectiveLabels())
			}
			return corpus.LintOneConfigured(uuid, cfg.EffectiveLabels())
		}
	}
	if uuid == "" {
		return corpus.LintAll()
	}
	return corpus.LintOne(uuid)
}

// lintResult renders lint findings for one ADR.
func lintResult(deps Deps, repo *adr.FSAdrRepository, a *adr.ADR) (agent.ToolResult, error) {
	corpus, err := adr.NewCorpus(repo)
	if err != nil {
		return agent.ToolResult{}, err
	}
	findings := lintCorpus(deps, corpus, a.Frontmatter.ID)
	var merged []adr.Finding
	for _, entry := range findings {
		merged = append(merged, entry.Findings...)
	}
	if len(merged) == 0 {
		return agent.ToolResult{
			Content: fmt.Sprintf("%s is valid: no lint findings.", refFor(repo, a)),
			Summary: "lint: clean",
		}, nil
	}
	lines := make([]string, 0, len(merged))
	for _, f := range merged {
		lines = append(lines, fmt.Sprintf("[%s] %s (%s)", f.Severity, f.Message, f.Code))
	}
	return agent.ToolResult{
		Content: strings.Join(lines, "\n"),
		Summary: fmt.Sprintf("lint: %d findings", len(merged)),
	}, nil
}

func webSearchTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "web_search",
		description: "Search the web for background information. Returns titles, URLs, and snippets.",
		parameters: schema(map[string]param{
			"query": {Type: "string", Description: "Search query"},
		}, []string{"query"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Query string `json:"query"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			results, err := deps.Web.Search(ctx, args.Query)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("web search failed: %w", err)
			}
			if len(results) == 0 {
				return agent.ToolResult{Content: "No web results for the query.", Summary: "web search: no results"}, nil
			}
			items := make([]agent.ResultItem, 0, len(results))
			lines := make([]string, 0, len(results))
			for _, result := range results {
				items = append(items, agent.ResultItem{
					Reference: result.URL,
					Title:     result.Title,
					Snippet:   result.Snippet,
				})
				lines = append(lines, fmt.Sprintf("%s | %s | %s", result.Title, result.URL, result.Snippet))
			}
			return agent.ToolResult{
				Content: "Web results (title | url | snippet):\n" + strings.Join(lines, "\n"),
				Summary: fmt.Sprintf("web search: %d results", len(items)),
				Results: items,
			}, nil
		},
	}
}

func webFetchTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "web_fetch",
		description: "Fetch a public web page (http/https) and return its extracted plain text. Private addresses are blocked.",
		parameters: schema(map[string]param{
			"url": {Type: "string", Description: "Absolute http(s) URL of the page"},
		}, []string{"url"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				URL string `json:"url"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			page, err := deps.Web.Fetch(ctx, args.URL)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("web fetch failed: %w", err)
			}
			attribution := fmt.Sprintf("from page %s", page.URL)
			title := ""
			if page.Title != "" {
				title = "Title: " + page.Title + "\n"
			}
			return agent.ToolResult{
				Content: fmt.Sprintf("%s%s\n%s", title, attribution, truncate(page.Text, ContentCap)),
				Summary: fmt.Sprintf("fetched %q", page.URL),
			}, nil
		},
	}
}

func currentDatetimeTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "current_datetime",
		description: "Return the current local date and time (ISO 8601) — use it for ADR dates.",
		parameters:  schema(nil, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			if err := noArgs(arguments); err != nil {
				return agent.ToolResult{}, err
			}
			now := nowFn(deps)
			zone, offset := now.Zone()
			return agent.ToolResult{
				Content: fmt.Sprintf("%s (UTC offset %s, zone %s)", now.Format(time.RFC3339), offsetString(offset), zone),
				Summary: "current datetime: " + now.Format("2006-01-02"),
			}, nil
		},
	}
}

func offsetString(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	return fmt.Sprintf("%s%02d:%02d", sign, seconds/3600, (seconds%3600)/60)
}

func generateUUIDTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "generate_uuid",
		description: "Generate a fresh UUID v4 string for content that needs one. New ADRs get their id from the server.",
		parameters:  schema(nil, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			if err := noArgs(arguments); err != nil {
				return agent.ToolResult{}, err
			}
			id := ""
			if deps.NewUUID != nil {
				id = deps.NewUUID()
			} else {
				return agent.ToolResult{}, fmt.Errorf("UUID generation is not available")
			}
			return agent.ToolResult{Content: id, Summary: "generated UUID"}, nil
		},
	}
}

// ---------- schema helpers ----------

// param is one JSON-schema property.
type param struct {
	Type        string
	Description string
	Items       *param
	Enum        []string
}

// schema builds a JSON-schema object with the given properties and required
// list, marshaled once at registration time.
func schema(properties map[string]param, required []string) json.RawMessage {
	body := map[string]any{
		"type":                 "object",
		"properties":           map[string]any{},
		"additionalProperties": false,
	}
	props := map[string]any{}
	for name, p := range properties {
		def := map[string]any{"type": p.Type}
		if p.Description != "" {
			def["description"] = p.Description
		}
		if p.Items != nil {
			def["items"] = map[string]any{"type": p.Items.Type}
		}
		if len(p.Enum) > 0 {
			def["enum"] = p.Enum
		}
		props[name] = def
	}
	body["properties"] = props
	if len(required) > 0 {
		body["required"] = required
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return json.RawMessage(`{"type":"object"}`)
	}
	return encoded
}

// decodeArgs unmarshals tool arguments into the target struct, tolerating an
// absent body for argument-less calls.
func decodeArgs(arguments string, target any) error {
	if strings.TrimSpace(arguments) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(arguments), target); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}
