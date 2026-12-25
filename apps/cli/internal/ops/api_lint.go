package ops

import (
	"context"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
)

// LintAdrs returns the corpus lint report used by the header badge, the /lint
// page, and the editor banner.
func (h *APIHandler) LintAdrs(ctx context.Context, input *api.LintAdrsInput) (*api.LintAdrsOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	body, err := h.lintReport(repo)
	if err != nil {
		return nil, err
	}
	return &api.LintAdrsOutput{Body: body}, nil
}

// FixLint runs the corpus fixer and returns what changed plus the remaining
// findings. An identity guard failure is a 409: it needs a human decision.
func (h *APIHandler) FixLint(ctx context.Context, input *api.FixLintInput) (*api.FixLintOutput, error) {
	repo, err := h.projectRepo()
	if err != nil {
		return nil, err
	}
	report, fixErr := repo.FixCorpus(adr.FixOptions{})
	if fixErr != nil {
		return nil, api.MapRepositoryError(fixErr)
	}
	after, err := h.lintReport(repo)
	if err != nil {
		return nil, err
	}
	renamed := make([]api.RenamedFileBody, 0, len(report.Renamed))
	for _, r := range report.Renamed {
		renamed = append(renamed, api.RenamedFileBody{UUID: r.UUID, From: r.From, To: r.To})
	}
	return &api.FixLintOutput{Body: api.FixLintBody{
		Renamed:             renamed,
		ReferencesRewritten: report.ReferencesRewritten,
		Remaining:           after.Files,
		ErrorCount:          after.ErrorCount,
		WarningCount:        after.WarningCount,
		CorpusRevision:      after.CorpusRevision,
	}}, nil
}

func (h *APIHandler) lintReport(repo *adrstore.FSAdrRepository) (api.LintReportBody, error) {
	entries, diagnostics, err := repo.LoadFullWithDiagnostics()
	if err != nil {
		return api.LintReportBody{}, api.MapRepositoryError(err)
	}
	corpus, err := adr.NewCorpus(repo)
	if err != nil {
		return api.LintReportBody{}, api.MapRepositoryError(err)
	}
	store, err := h.attachmentStore()
	if err != nil {
		return api.LintReportBody{}, err
	}
	inventory, err := store.Inventory()
	if err != nil {
		return api.LintReportBody{}, fmt.Errorf("read attachment inventory: %w", err)
	}
	findings := lintWithFS(repo, entries, corpus, "", inventory, h.allowedLabels())
	uuidSet := make(map[string]bool, len(entries))
	for _, entry := range entries {
		uuidSet[strings.ToLower(entry.Frontmatter.ID)] = true
	}
	files := make([]api.LintFileBody, 0, len(findings))
	errorsCount, warnings, fixable := 0, 0, 0
	for _, af := range findings {
		path := af.Path
		if path == "" && af.Index >= 0 && af.Index < len(entries) {
			path = filepathBase(entries[af.Index].Path)
		}
		out := make([]api.LintFindingBody, 0, len(af.Findings))
		for i, f := range af.Findings {
			isFixable, kind := adr.ClassifyFix(i, f)
			// A missing target only counts as fixable when its UUID still
			// exists; otherwise the fixer has nothing to rewrite to.
			if isFixable && (f.Code == "referenceTargetNotFound" || f.Code == "bodyLinkTargetNotFound") {
				ref, ok := adr.ParseAdrRefValue(f.Target)
				if !ok || !uuidSet[strings.ToLower(ref.UUID)] {
					isFixable, kind = false, ""
				}
			}
			if f.Severity == adr.SeverityError {
				errorsCount++
			} else if f.Severity == adr.SeverityWarning {
				warnings++
			}
			if isFixable {
				fixable++
			}
			action, owner, filename := "", "", ""
			if f.Code == "attachmentUnreferenced" {
				action = "delete-attachment"
				if ref, ok := adr.ParseAttachmentRef(f.Target); ok {
					owner, filename = ref.Owner, ref.Name
				}
			}
			out = append(out, api.LintFindingBody{
				Line: f.Line, Severity: string(f.Severity), Code: f.Code, Field: f.Field,
				Target: f.Target, Message: f.Message, AutoFixable: isFixable, FixKind: kind,
				Action: action, AttachmentOwner: owner, AttachmentFilename: filename,
			})
		}
		adrUUID := ""
		if af.ADR != nil {
			adrUUID = af.ADR.Frontmatter.ID
		}
		files = append(files, api.LintFileBody{Path: path, AdrUUID: adrUUID, Findings: out})
	}
	return api.LintReportBody{
		Files:          files,
		Diagnostics:    toDiagnosticBodies(diagnostics),
		ErrorCount:     errorsCount,
		WarningCount:   warnings,
		FixableCount:   fixable,
		CorpusRevision: repo.Generation(),
	}, nil
}

func filepathBase(path string) string {
	base := path
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			base = path[i+1:]
			break
		}
	}
	return base
}
