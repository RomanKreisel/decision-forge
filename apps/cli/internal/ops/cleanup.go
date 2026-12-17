package ops

import (
	"errors"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/workspace"
)

// CleanupOptions configures RunCleanup.
type CleanupOptions struct {
	Cache     bool
	Orphans   bool
	ChatState bool
	All       bool
	DryRun    bool
	Yes       bool
	Force     bool
}

// RunCleanup is the single maintenance surface for derived local state. With
// no scope flag it prints the inventory and deletes nothing.
func RunCleanup(env Env, opts CleanupOptions) error {
	proj, err := env.Project()
	if err != nil {
		return err
	}
	svc := workspace.Open(proj.Root, proj.AdrDir)

	scopes := opts.scopes()
	if len(scopes) == 0 {
		return printMaintenanceInventory(env, svc)
	}

	if opts.DryRun {
		result, err := svc.Cleanup(workspace.CleanupRequest{Scopes: scopes, DryRun: true})
		if err != nil {
			return err
		}
		printCleanupResult(env, result, "would delete")
		return nil
	}

	if !opts.Yes {
		ok, err := confirmCleanup(env, svc, scopes)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(env.Stdout, "Aborted; nothing was deleted.")
			return nil
		}
	}

	result, err := svc.Cleanup(workspace.CleanupRequest{Scopes: scopes, Confirm: true, Force: opts.Force})
	if err != nil {
		return err
	}
	printCleanupResult(env, result, "deleted")
	return nil
}

func (o CleanupOptions) scopes() []string {
	if o.All {
		return []string{workspace.ScopeCache, workspace.ScopeOrphans, workspace.ScopeChatState}
	}
	var scopes []string
	if o.Cache {
		scopes = append(scopes, workspace.ScopeCache)
	}
	if o.Orphans {
		scopes = append(scopes, workspace.ScopeOrphans)
	}
	if o.ChatState {
		scopes = append(scopes, workspace.ScopeChatState)
	}
	return scopes
}

func printMaintenanceInventory(env Env, svc *workspace.Service) error {
	status, err := svc.Status()
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "ADR directory: %s\n\n", status.ADRDir)
	fmt.Fprintln(env.Stdout, "Scope      Files      Size")
	for _, scope := range status.Scopes {
		fmt.Fprintf(env.Stdout, "%-10s %6d %9s\n", scope.Scope, scope.Count, formatBytes(scope.Bytes))
	}
	if len(status.Diagnostics) > 0 {
		fmt.Fprintln(env.Stdout, "\nCorpus diagnostics:")
		for _, diagnostic := range status.Diagnostics {
			fmt.Fprintf(env.Stdout, "  %-14s %s: %s\n", diagnostic.Kind, diagnostic.Path, diagnostic.Message)
		}
	}
	fmt.Fprintln(env.Stdout, "\nScopes: --cache, --orphans, --chat-state (--all). Nothing was deleted.")
	return nil
}

func printCleanupResult(env Env, result workspace.CleanupResult, verb string) {
	for _, scope := range result.Results {
		fmt.Fprintf(env.Stdout, "%s %s: %d files, %s\n", verb, scope.Scope, scope.Deleted, formatBytes(scope.Bytes))
		if scope.Settled > 0 {
			fmt.Fprintf(env.Stdout, "  settled %d pending change(s) as kept before deleting the chat state\n", scope.Settled)
		}
	}
}

func confirmCleanup(env Env, svc *workspace.Service, scopes []string) (bool, error) {
	status, err := svc.Status()
	if err != nil {
		return false, err
	}
	byScope := map[string]workspace.ScopeStatus{}
	for _, scope := range status.Scopes {
		byScope[scope.Scope] = scope
	}
	fmt.Fprintln(env.Stdout, "This deletes derived local state. No ADR file and no referenced attachment is touched.")
	for _, scope := range scopes {
		entry := byScope[scope]
		fmt.Fprintf(env.Stdout, "  %-10s %6d files %9s\n", scope, entry.Count, formatBytes(entry.Bytes))
	}
	if !env.StdoutIsTTY() {
		return false, errors.New("confirmation required: rerun with --yes (no interactive terminal)")
	}
	fmt.Fprint(env.Stdout, "Type 'yes' to continue: ")
	var answer string
	if _, err := fmt.Fscanln(env.Stdin, &answer); err != nil {
		return false, nil
	}
	return strings.EqualFold(strings.TrimSpace(answer), "yes"), nil
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
