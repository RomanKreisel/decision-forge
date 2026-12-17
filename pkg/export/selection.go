package export

import (
	"fmt"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// Selection is the resolved export selection.
type Selection struct {
	Included map[string]bool
	Locked   map[string][]string
	Reasons  map[string]string
	Warnings []Warning
}

// ResolveSelection expands the seed set through the reference graph and
// reports locks. Include/exclude values are ADR UUIDs.
func ResolveSelection(adrs []*adr.ADR, graph *adr.ReferenceGraph, opts Options) (*Selection, error) {
	if graph == nil {
		graph = &adr.ReferenceGraph{Out: map[string][]adr.RefEdge{}, In: map[string][]adr.RefEdge{}}
	}
	byID := make(map[string]*adr.ADR, len(adrs))
	for _, a := range adrs {
		if a != nil && a.Frontmatter.ID != "" {
			byID[a.Frontmatter.ID] = a
		}
	}
	statuses := opts.Statuses
	if statuses == nil {
		statuses = DefaultStatuses()
	}
	allStatuses := false
	statusSet := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		status = strings.TrimSpace(status)
		if status == "all" {
			allStatuses = true
			continue
		}
		if status == "" || status == "none" {
			continue
		}
		statusSet[status] = true
	}
	seeds := make(map[string]string)
	for _, a := range adrs {
		if a == nil {
			continue
		}
		if allStatuses || statusSet[a.Frontmatter.Status] {
			seeds[a.Frontmatter.ID] = "status"
		}
	}
	for _, id := range opts.Include {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("%w: unknown ADR %q", ErrInvalidOption, id)
		}
		seeds[id] = "include"
	}
	excluded := make(map[string]bool, len(opts.Exclude))
	for _, id := range opts.Exclude {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("%w: unknown ADR %q", ErrInvalidOption, id)
		}
		excluded[id] = true
		delete(seeds, id)
	}
	if len(seeds) == 0 {
		return nil, ErrNoADRs
	}

	included := make(map[string]bool, len(seeds))
	reasons := make(map[string]string, len(seeds))
	queue := make([]string, 0, len(seeds))
	for id, reason := range seeds {
		included[id] = true
		reasons[id] = reason
		queue = append(queue, id)
	}
	sort.Strings(queue)
	referrers := make(map[string][]string)
	if !opts.Exact {
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, edge := range graph.Outgoing(id) {
				if excluded[edge.To] {
					referrers[edge.To] = append(referrers[edge.To], id)
					continue
				}
				if included[edge.To] {
					continue
				}
				included[edge.To] = true
				reasons[edge.To] = "reference"
				queue = append(queue, edge.To)
			}
		}
	}
	if len(referrers) > 0 {
		ids := make([]string, 0, len(referrers))
		for id := range referrers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		id := ids[0]
		names := make([]string, 0, len(referrers[id]))
		for _, from := range referrers[id] {
			title := from
			if a := byID[from]; a != nil {
				title = a.Title
			}
			names = append(names, fmt.Sprintf("%q (%s)", title, from))
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%w: cannot exclude %q because it is referenced by %s", ErrSelectionLocked, byID[id].Title, strings.Join(names, ", "))
	}
	if len(included) == 0 {
		return nil, ErrNoADRs
	}

	locked := make(map[string][]string)
	for id := range included {
		for _, edge := range graph.Incoming(id) {
			if edge.From == id || !included[edge.From] {
				continue
			}
			locked[id] = append(locked[id], edge.From)
		}
		sort.Strings(locked[id])
	}
	warnings := make([]Warning, 0)
	for _, unresolved := range graph.Unresolved {
		if !included[unresolved.From] {
			continue
		}
		warnings = append(warnings, Warning{
			Code:    "unresolvedReference",
			ADRID:   unresolved.From,
			Message: fmt.Sprintf("unresolved %s reference %q", unresolved.Kind, unresolved.Destination),
		})
	}
	return &Selection{Included: included, Locked: locked, Reasons: reasons, Warnings: warnings}, nil
}
