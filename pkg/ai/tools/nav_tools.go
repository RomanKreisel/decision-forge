package tools

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
)

// openPageTool navigates the SPA to one of the fixed surfaces.
func openPageTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "open_page",
		description: "Ask the app to open a page for the user: adr-list, adr, changes, search, settings, or new-adr. This is a navigation request, not a write; the app decides whether the current route can be left safely.",
		parameters: schema(map[string]param{
			"target": {Type: "string", Description: "adr-list, adr, changes, search, settings, or new-adr", Enum: []string{"adr-list", "adr", "changes", "search", "settings", "new-adr"}},
			"adrId":  {Type: "string", Description: "ADR UUID for target=adr"},
			"query":  {Type: "string", Description: "Search query for target=search"},
			"status": {Type: "string", Description: "Optional status filter for target=search"},
			"change": {Type: "string", Description: "Optional change ID for target=changes"},
		}, []string{"target"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Target string `json:"target"`
				AdrID  string `json:"adrId"`
				Query  string `json:"query"`
				Status string `json:"status"`
				Change string `json:"change"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			route, label, err := pageRoute(deps, args.Target, args.AdrID, args.Query, args.Status, args.Change)
			if err != nil {
				return agent.ToolResult{}, err
			}
			return requestOpen(deps, args.Target, label, route), nil
		},
	}
}

func pageRoute(deps Deps, target, adrID, query, status, change string) (string, string, error) {
	switch target {
	case "adr-list":
		return "/adrs", "ADR list", nil
	case "settings":
		return "/settings", "Settings", nil
	case "new-adr":
		return "/adrs/new", "New ADR", nil
	case "adr":
		if strings.TrimSpace(adrID) == "" {
			return "", "", fmt.Errorf("adrId is required for target=adr")
		}
		return "/adrs/" + url.PathEscape(adrID), "ADR", nil
	case "changes":
		route := "/changes"
		if change != "" {
			route += "?change=" + url.QueryEscape(change)
		}
		return route, "Changes", nil
	case "search":
		values := url.Values{}
		if query != "" {
			values.Set("q", query)
			values.Set("mode", "semantic")
		}
		if status != "" {
			values.Set("status", status)
		}
		route := "/"
		if encoded := values.Encode(); encoded != "" {
			route += "?" + encoded
		}
		return route, "Search results", nil
	default:
		return "", "", fmt.Errorf("unknown page target %q", target)
	}
}

// openAdrTool opens one ADR by reference.
func openAdrTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "open_adr",
		description: "Ask the app to open one ADR by adr:// reference, filename, or UUID.",
		parameters: schema(map[string]param{
			"reference": {Type: "string", Description: "adr:// reference, filename, or UUID"},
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
			resolved, err := resolveRef(repo, args.Reference)
			if err != nil {
				return agent.ToolResult{}, err
			}
			label := resolved.Title
			if label == "" {
				label = "ADR"
			}
			return requestOpen(deps, "adr", label, "/adrs/"+url.PathEscape(resolved.Frontmatter.ID)), nil
		},
	}
}

// openChangesTool opens the changes page, optionally on one change.
func openChangesTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "open_changes",
		description: "Ask the app to open the applied-changes page, optionally focused on one change record.",
		parameters: schema(map[string]param{
			"changeId": {Type: "string", Description: "Optional change record ID"},
		}, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				ChangeID string `json:"changeId"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			route := "/changes"
			if args.ChangeID != "" {
				route += "?change=" + url.QueryEscape(args.ChangeID)
			}
			return requestOpen(deps, "changes", "Changes", route), nil
		},
	}
}

// openSearchResultsTool opens the search page with a query.
func openSearchResultsTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "open_search_results",
		description: "Ask the app to open the search page for a query. Use after a search so the user can inspect the results.",
		parameters: schema(map[string]param{
			"query":  {Type: "string", Description: "Search query"},
			"status": {Type: "string", Description: "Optional ADR status filter"},
		}, []string{"query"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Query  string `json:"query"`
				Status string `json:"status"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			if strings.TrimSpace(args.Query) == "" {
				return agent.ToolResult{}, fmt.Errorf("query is required")
			}
			values := url.Values{}
			values.Set("q", args.Query)
			values.Set("mode", "semantic")
			if args.Status != "" {
				values.Set("status", args.Status)
			}
			return requestOpen(deps, "search", "Search results", "/?"+values.Encode()), nil
		},
	}
}

func requestOpen(deps Deps, target, label, route string) agent.ToolResult {
	if deps.Run.Notifier != nil {
		deps.Run.Notifier.UIOpen(UIOpenEvent{Target: target, Label: label, URL: route})
	}
	return agent.ToolResult{
		Content: fmt.Sprintf("Navigation requested: %s (%s). The app will open it unless the current editor has unsaved changes.", label, route),
		Summary: fmt.Sprintf("open=%s", target),
	}
}
