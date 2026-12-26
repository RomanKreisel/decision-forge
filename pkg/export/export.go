// Package export renders a self-contained static site from an ADR corpus.
// It is shared by the CLI and the local API; it never writes ADR source files.
package export

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// SummaryMode controls whether AI summaries are included.
type SummaryMode string

const (
	// SummaryOff excludes summaries.
	SummaryOff SummaryMode = "off"
	// SummaryAuto uses current cached summaries, generates missing ones when
	// possible, and otherwise omits summaries with a warning.
	SummaryAuto SummaryMode = "auto"
	// SummaryRequire fails when any selected ADR lacks a current summary.
	SummaryRequire SummaryMode = "require"
)

// ParseSummaryMode validates a summary mode string.
func ParseSummaryMode(value string) (SummaryMode, error) {
	switch SummaryMode(value) {
	case SummaryOff, SummaryAuto, SummaryRequire:
		return SummaryMode(value), nil
	case "":
		return SummaryAuto, nil
	default:
		return "", fmt.Errorf("%w: invalid summaries mode %q (valid: off, auto, require)", ErrInvalidOption, value)
	}
}

// DefaultStatuses is the default seed selection.
func DefaultStatuses() []string { return []string{"accepted"} }

// StatusOrder is the fixed display order.
var StatusOrder = []string{"accepted", "proposed", "superseded", "deprecated", "rejected"}

// Summary is the rendered AI enrichment for one ADR.
type Summary struct {
	Text string
}

// Options controls one export.
type Options struct {
	Title          string
	Language       string
	BaseURL        string
	Search         bool
	Summaries      SummaryMode
	NoSummaryCache bool
	Statuses       []string
	Include        []string
	Exclude        []string
	// Exact uses only the explicit seed set and skips reference closure. It is
	// used by the single-ADR print action, which must not pull in linked ADRs.
	Exact bool
	Now   time.Time
}

// Input is the resolved corpus data for one export.
type Input struct {
	AdrDir       string
	ADRs         []*adr.ADR
	Paths        map[string]string // UUID -> on-disk Markdown path
	Graph        *adr.ReferenceGraph
	Summaries    map[string]Summary
	SummaryModel string
	SummaryNote  string
	LabelOrder   []string
}

// Warning is a non-fatal export problem.
type Warning struct {
	Code    string
	Message string
	ADRID   string
}

// IncludedADR describes one selected ADR and why it is selected.
type IncludedADR struct {
	ID       string
	Title    string
	Status   string
	Date     string
	Reason   string
	LockedBy []string
}

// SummaryPlan describes summary availability for a selection.
type SummaryPlan struct {
	Mode         SummaryMode
	Model        string
	Cached       int
	Missing      int
	AIAvailable  bool
	WillGenerate bool
	Used         bool
	Reason       string
}

// Plan is the selection and preflight information for an export.
type Plan struct {
	Included  []IncludedADR
	Warnings  []Warning
	Summaries SummaryPlan
}

// Result describes a completed export.
type Result struct {
	Included     []IncludedADR
	Warnings     []Warning
	Files        []string
	Attachments  int
	Summaries    SummaryPlan
	OutputBytes  int64
	ManifestPath string
}

// Errors returned by the package.
var (
	ErrInvalidOption   = errors.New("invalid export option")
	ErrNoADRs          = errors.New("no ADRs selected for export")
	ErrSelectionLocked = errors.New("selection is locked by a reference")
	ErrOutputTooLarge  = errors.New("export is too large")
)

// PlanSelection resolves the selection and summary preflight without rendering.
func PlanSelection(input Input, opts Options) (*Plan, error) {
	if err := validateOptions(&opts); err != nil {
		return nil, err
	}
	selection, err := ResolveSelection(input.ADRs, input.Graph, opts)
	if err != nil {
		return nil, err
	}
	included := make([]IncludedADR, 0, len(selection.Included))
	for _, a := range input.ADRs {
		if a == nil || !selection.Included[a.Frontmatter.ID] {
			continue
		}
		included = append(included, IncludedADR{
			ID:       a.Frontmatter.ID,
			Title:    a.Title,
			Status:   a.Frontmatter.Status,
			Date:     a.Frontmatter.Date,
			Reason:   selection.Reasons[a.Frontmatter.ID],
			LockedBy: selection.Locked[a.Frontmatter.ID],
		})
	}
	sortIncluded(included)
	plan := &Plan{Included: included, Warnings: append([]Warning(nil), selection.Warnings...)}
	plan.Summaries = SummaryPlan{Mode: opts.Summaries, Model: input.SummaryModel}
	for _, item := range included {
		if _, ok := input.Summaries[item.ID]; ok {
			plan.Summaries.Cached++
		} else {
			plan.Summaries.Missing++
		}
	}
	plan.Summaries.Reason = summaryReason(opts.Summaries, plan.Summaries.Cached, plan.Summaries.Missing, false)
	return plan, nil
}

// Generate renders the site into sink.
func Generate(ctx context.Context, input Input, opts Options, sink Sink) (*Result, error) {
	if err := validateOptions(&opts); err != nil {
		return nil, err
	}
	plan, err := PlanSelection(input, opts)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g := &generator{input: input, opts: opts, sink: sink, plan: plan}
	return g.run(ctx)
}

func validateOptions(opts *Options) error {
	if opts.Language == "" {
		opts.Language = "en"
	}
	switch opts.Language {
	case "en", "de":
	default:
		return fmt.Errorf("%w: language must be en or de", ErrInvalidOption)
	}
	if opts.Title == "" {
		opts.Title = "Architecture Decisions"
	}
	if opts.BaseURL != "" {
		u, err := url.Parse(opts.BaseURL)
		if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%w: base URL must be an absolute http(s) URL", ErrInvalidOption)
		}
	}
	if opts.Summaries == "" {
		opts.Summaries = SummaryAuto
	}
	if _, err := ParseSummaryMode(string(opts.Summaries)); err != nil {
		return err
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	for _, status := range opts.Statuses {
		if status == "all" || status == "" {
			continue
		}
		if !slices.Contains(StatusOrder, status) {
			return fmt.Errorf("%w: invalid status %q", ErrInvalidOption, status)
		}
	}
	return nil
}

func sortIncluded(items []IncludedADR) {
	order := map[string]int{}
	for i, status := range StatusOrder {
		order[status] = i
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if order[a.Status] != order[b.Status] {
			return order[a.Status] < order[b.Status]
		}
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if strings.ToLower(a.Title) != strings.ToLower(b.Title) {
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}
		return a.ID < b.ID
	})
}

func summaryReason(mode SummaryMode, cached, missing int, aiAvailable bool) string {
	switch mode {
	case SummaryOff:
		return "summaries are disabled"
	case SummaryRequire:
		if missing == 0 {
			return "all selected ADRs have current summaries"
		}
		if aiAvailable {
			return fmt.Sprintf("%d selected ADR(s) need generation", missing)
		}
		return "summaries are required but unavailable"
	default:
		if missing == 0 {
			return "using cached summaries"
		}
		if aiAvailable {
			return fmt.Sprintf("%d selected ADR(s) need generation", missing)
		}
		return "cached summaries are incomplete and AI is unavailable; summaries will be omitted"
	}
}
