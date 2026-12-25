package tools

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/app"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// Sentinel tool errors. They are returned to the model as tool failures so it
// can correct its next call instead of retrying a write that was refused.
var (
	ErrUnsavedTarget = errors.New("the open ADR has unsaved changes and the user declined to save it")
	ErrTargetSaved   = errors.New("the open ADR was saved; re-read it and retry the change")
)

// createAdrTool creates exactly one ADR.
func createAdrTool(deps Deps) *Tool {
	return &Tool{
		name: Namespace + "create_adr",
		description: "Create exactly one ADR immediately. The app records the new file and the user can undo it. " +
			"When the project defines labels, set labels to the matching values from the project taxonomy. " +
			"The write already happened when this returns; do not ask for confirmation or repeat it for the same ADR.",
		parameters: adrWriteSchema(deps, []string{"title", "status", "body", "decision-makers", "summary"}, false, false),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				adrArgs
				Summary string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			args.SupersededBy = ""
			args.supersededBySet = false
			return applyAdrChanges(ctx, deps, adrChangeSetArgs{
				Changes: []adrChangeArg{{Operation: "create", adrArgs: args.adrArgs}},
				Summary: args.Summary,
			})
		},
	}
}

// updateAdrTool updates exactly one existing ADR.
func updateAdrTool(deps Deps) *Tool {
	return &Tool{
		name: Namespace + "update_adr",
		description: "Update exactly one existing ADR immediately. Omitted fields keep their current value; send an empty value to clear an optional field. " +
			"To replace or merge the body, send the complete new Markdown body in body; the server never copies content from another ADR. " +
			"Status is editable, including superseded; supersededBy is required only for status superseded and is cleared automatically for every other status. " +
			"Labels can be changed explicitly; omit labels to keep the current selection. " +
			"Use supersede_adr when a replacement ADR must also be created. The app records the change and the user can undo it. The write already happened when this returns; do not ask for confirmation.",
		parameters: adrWriteSchema(deps, []string{"reference", "summary"}, true, true),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var patch updateAdrPatch
			if err := decodeArgs(arguments, &patch); err != nil {
				return agent.ToolResult{}, err
			}
			if !patch.hasChanges() {
				return agent.ToolResult{}, fmt.Errorf("update_adr needs at least one changed field; the call contained only the reference and summary. To replace or merge the body, send the complete Markdown body in \"body\"; omitting body keeps the current body")
			}
			if patch.Body != nil && strings.TrimSpace(*patch.Body) == "" {
				return agent.ToolResult{}, fmt.Errorf("update_adr body must not be empty or whitespace-only; omit body to keep the current body or send the complete Markdown body to replace it")
			}
			return applyAdrChanges(ctx, deps, adrChangeSetArgs{
				Changes: []adrChangeArg{{Operation: "update", Reference: patch.Reference, adrArgs: patch.toArgs()}},
				Summary: patch.Summary,
			})
		},
	}
}

// supersedeAdrTool writes the replacement ADR and marks the old one superseded
// in one recorded group. It is the only ADR write that touches two files.
func supersedeAdrTool(deps Deps) *Tool {
	return &Tool{
		name: Namespace + "supersede_adr",
		description: "Supersede exactly one ADR: create its replacement and mark the old ADR superseded in one recorded group. " +
			"Use this only when the decision itself changes; prefer update_adr when the decision stays the same. " +
			"When the project defines labels, set labels to the matching values from the project taxonomy. " +
			"The write already happened when this returns; do not ask for confirmation.",
		parameters: adrWriteSchema(deps, []string{"reference", "title", "status", "body", "decision-makers", "summary"}, true, false),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
				adrArgs
				Summary string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			args.SupersededBy = ""
			args.supersededBySet = false
			return applyAdrChanges(ctx, deps, adrChangeSetArgs{
				Changes: []adrChangeArg{{Operation: "supersede", Reference: args.Reference, adrArgs: args.adrArgs}},
				Summary: args.Summary,
			})
		},
	}
}

// deleteAdrTool is the immediate, undoable ADR deletion tool.
func deleteAdrTool(deps Deps) *Tool {
	return &Tool{
		name: Namespace + "delete_adr",
		description: "Delete one ADR immediately. Use it only when the user explicitly asks to delete an ADR; never delete to fix lint or to replace a decision (use supersede instead). " +
			"The deletion is recorded as a full-file removal and the user can undo it. Never rename an ADR and never write config.",
		parameters: schema(map[string]param{
			"reference": {Type: "string", Description: "adr:// reference, filename, UUID, or UUID prefix of the ADR to delete"},
			"summary":   {Type: "string", Description: "One-sentence summary of the deletion shown to the user"},
		}, []string{"reference", "summary"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
				Summary   string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			return applyDeleteAdr(ctx, deps, args.Reference, args.Summary)
		},
	}
}

func applyDeleteAdr(ctx context.Context, deps Deps, reference, summary string) (agent.ToolResult, error) {
	if deps.Changes == nil || deps.Targets == nil {
		return agent.ToolResult{}, fmt.Errorf("the change store is not available")
	}
	repo, err := requireRepo(deps)
	if err != nil {
		return agent.ToolResult{}, err
	}
	current, err := resolveRef(repo, reference)
	if err != nil {
		return agent.ToolResult{}, err
	}
	uuid := current.Frontmatter.ID
	referrers, err := inboundReferences(repo, uuid)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if len(referrers) > 0 {
		names := make([]string, 0, len(referrers))
		for _, referrer := range referrers {
			names = append(names, fmt.Sprintf("%s (%s)", referrer.Title, referrer.Frontmatter.Status))
		}
		return agent.ToolResult{}, fmt.Errorf(
			"cannot delete %q: %d ADR(s) still reference it: %s. Update those references first; delete_adr does not rewrite them",
			current.Title, len(referrers), strings.Join(names, ", "),
		)
	}
	if err := askDirtyTarget(ctx, deps, uuid, current.Title); err != nil {
		return agent.ToolResult{}, err
	}
	filename, err := repo.Filename(uuid)
	if err != nil {
		return agent.ToolResult{}, err
	}
	path, err := repo.FilePath(uuid)
	if err != nil {
		return agent.ToolResult{}, err
	}
	preBytes, err := fsutil.ReadFileWithinRoot(repo.Dir(), path)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("read ADR %s: %w", filename, err)
	}
	preContent := string(preBytes)
	preETag := adr.ComputeETag(preBytes)
	blocks, err := changes.ComputeBlocks(filename, preContent, "")
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("compute blocks for %s: %w", filename, err)
	}
	diff, added, removed := changes.BuildDiff(filename, filename, preContent, "")

	now := nowFn(deps)
	group := changes.Group{
		ID:        newUUID(deps),
		Summary:   summary,
		RunID:     deps.Run.RunID,
		TurnID:    deps.Run.TurnID,
		Timestamp: now,
	}
	if strings.TrimSpace(group.Summary) == "" {
		group.Summary = "Deleted " + current.Title
	}
	record := changes.Record{
		ID:          newUUID(deps),
		ChainID:     changes.ChainID(changes.TargetRef{Target: changes.TargetADR, ADRUUID: uuid, Path: filename}),
		GroupID:     group.ID,
		RunID:       deps.Run.RunID,
		TurnID:      deps.Run.TurnID,
		Timestamp:   now,
		Operation:   changes.OpDelete,
		Target:      changes.TargetADR,
		Path:        filename,
		ADRUUID:     uuid,
		PreContent:  preContent,
		PostContent: "",
		PreETag:     string(preETag),
		Blocks:      blocks,
		Diff:        diff,
		Added:       added,
		Removed:     removed,
	}
	appendResult, err := deps.Changes.AppendRecordWithPolicy(record, autoKeepOldest(deps))
	if err != nil {
		return agent.ToolResult{}, err
	}
	group.AutoKept = appendResult.AutoKept
	group.RecordIDs = []string{record.ID}
	if err := deps.Changes.SaveGroup(group); err != nil {
		_ = deps.Changes.DeleteRecord(record.ID)
		return agent.ToolResult{}, err
	}
	deleteErr := repo.WithContentWritesSuppressed(func() error {
		return repo.Delete(uuid, preETag)
	})
	if deleteErr != nil {
		_ = deps.Changes.DeleteRecord(record.ID)
		_ = deps.Changes.DeleteGroup(group.ID)
		return agent.ToolResult{}, deleteErr
	}
	if err := deps.Changes.MarkApplied(record.ID); err != nil {
		return agent.ToolResult{}, err
	}
	// The stored record is the aggregate change set for the file.
	if stored, _, findErr := deps.Changes.FindRecord(record.ID); findErr == nil {
		record = *stored
	}
	event := buildChangeEvent(group, []changes.Record{record}, group.AutoKept, deps)
	if deps.Run.Notifier != nil {
		deps.Run.Notifier.ChangeApplied(event)
	}
	result := changeResult(event, nil, "The app recorded the deletion; undo recreates the ADR.")
	result.Target = &agent.ToolTarget{Reference: refFor(repo, current), Title: current.Title, Kind: "delete"}
	return result, nil
}

// inboundReferences lists the ADRs whose body or supersededBy still points at
// uuid. Deletion is refused while any exist; the caller must repair those
// normal content edits first.
func inboundReferences(repo *adrstore.FSAdrRepository, uuid string) ([]*adr.ADR, error) {
	entries, _, err := repo.LoadFullWithDiagnostics()
	if err != nil {
		return nil, err
	}
	adrs := make([]*adr.ADR, len(entries))
	filenames := make(map[string]string, len(entries))
	byUUID := make(map[string]*adr.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
		filenames[strings.ToLower(entries[i].Path)] = entries[i].Frontmatter.ID
		filenames[strings.ToLower(filepath.Base(entries[i].Path))] = entries[i].Frontmatter.ID
		byUUID[entries[i].Frontmatter.ID] = &entries[i].ADR
	}
	graph := adr.BuildReferenceGraph(adrs, filenames)
	seen := make(map[string]bool)
	var out []*adr.ADR
	for _, edge := range graph.Incoming(uuid) {
		if edge.From == uuid || seen[edge.From] {
			continue
		}
		if source, ok := byUUID[edge.From]; ok {
			seen[edge.From] = true
			out = append(out, source)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

func applyAdrChanges(ctx context.Context, deps Deps, args adrChangeSetArgs) (agent.ToolResult, error) {
	if len(args.Changes) == 0 {
		return agent.ToolResult{}, fmt.Errorf("at least one change is required")
	}
	if deps.Changes == nil || deps.Targets == nil {
		return agent.ToolResult{}, fmt.Errorf("the change store is not available")
	}
	repo, err := requireRepo(deps)
	if err != nil {
		return agent.ToolResult{}, err
	}
	planned, err := buildPlannedChanges(deps, repo, args)
	if err != nil {
		return agent.ToolResult{}, err
	}
	plan, err := repo.PlanChangeSet(planned)
	if err != nil {
		if errors.Is(err, adr.ErrNoChanges) {
			return agent.ToolResult{}, fmt.Errorf("nothing changed: the supplied fields match the current ADR. To replace or merge the body, send the complete Markdown body in \"body\"; the server never copies content from another ADR")
		}
		return agent.ToolResult{}, err
	}
	inventory, err := attachmentInventory(deps)
	if err != nil {
		return agent.ToolResult{}, err
	}
	results, err := app.LintDrafts(repo, app.DraftsFromChangeSet(plan), inventory, allowedLabels(deps))
	if err != nil {
		return agent.ToolResult{}, err
	}
	var findings []adr.Finding
	for _, result := range results {
		findings = append(findings, result...)
	}
	if app.HasBlockingError(findings) {
		var lines []string
		for _, finding := range app.BlockingErrors(findings) {
			lines = append(lines, fmt.Sprintf("- [%s] %s (%s)", finding.Severity, finding.Message, finding.Code))
		}
		return agent.ToolResult{}, fmt.Errorf("validation refused the change:\n%s", strings.Join(lines, "\n"))
	}

	if err := checkDirtyTarget(ctx, deps, plan); err != nil {
		return agent.ToolResult{}, err
	}

	now := nowFn(deps)
	group := changes.Group{
		ID:        newUUID(deps),
		Summary:   args.Summary,
		RunID:     deps.Run.RunID,
		TurnID:    deps.Run.TurnID,
		Timestamp: now,
	}
	records := make([]changes.Record, 0, len(plan.Files))
	autoKept := 0
	for _, file := range plan.Files {
		blocks, blockErr := changes.ComputeBlocks(file.Path, file.OldContent, file.NewContent)
		if blockErr != nil {
			return agent.ToolResult{}, fmt.Errorf("compute blocks for %s: %w", file.Path, blockErr)
		}
		diff, added, removed := changes.BuildDiff(file.Path, file.Path, file.OldContent, file.NewContent)
		record := changes.Record{
			ID:          newUUID(deps),
			ChainID:     changes.ChainID(changes.TargetRef{Target: changes.TargetADR, ADRUUID: file.UUID, Path: file.Path}),
			GroupID:     group.ID,
			RunID:       deps.Run.RunID,
			TurnID:      deps.Run.TurnID,
			Timestamp:   now,
			Operation:   file.Operation,
			Target:      changes.TargetADR,
			Path:        file.Path,
			ADRUUID:     file.UUID,
			PreContent:  file.OldContent,
			PostContent: file.NewContent,
			PreETag:     file.BaselineETag,
			PostETag:    file.AppliedETag,
			Blocks:      blocks,
			Diff:        diff,
			Added:       added,
			Removed:     removed,
		}
		appendResult, appendErr := deps.Changes.AppendRecordWithPolicy(record, autoKeepOldest(deps))
		if appendErr != nil {
			removeRecords(deps, records)
			return agent.ToolResult{}, appendErr
		}
		autoKept += appendResult.AutoKept
		group.RecordIDs = append(group.RecordIDs, record.ID)
		records = append(records, record)
	}
	group.AutoKept = autoKept
	if err := deps.Changes.SaveGroup(group); err != nil {
		removeRecords(deps, records)
		return agent.ToolResult{}, err
	}

	applyErr := repo.WithContentWritesSuppressed(func() error {
		return repo.ApplyChangeSet(plan)
	})
	if applyErr != nil {
		markPartialApplied(deps, plan, records, applyErr)
		return agent.ToolResult{}, applyErr
	}
	for i := range records {
		if err := deps.Changes.MarkApplied(records[i].ID); err != nil {
			return agent.ToolResult{}, err
		}
		// The stored record is the aggregate change set for the file: a later
		// write to the same file folds into it, so the event and the changes
		// surface must show the aggregate blocks, not this write's delta.
		if stored, _, findErr := deps.Changes.FindRecord(records[i].ID); findErr == nil {
			records[i] = *stored
		}
	}

	event := buildChangeEvent(group, records, autoKept, deps)
	if deps.Run.Notifier != nil {
		deps.Run.Notifier.ChangeApplied(event)
	}
	// Blocking findings already returned above; the applied result carries the
	// remaining warnings. Non-blocking filename and attachment errors are
	// written and reported by the corpus fixer and the attachment store.
	var warnings []adr.Finding
	for _, finding := range findings {
		if finding.Severity == adr.SeverityWarning {
			warnings = append(warnings, finding)
		}
	}
	result := changeResult(event, warnings, "The app recorded this change; the user can undo it.")
	result.Target = changeTarget(repo, args, plan)
	return result, nil
}

// changeTarget names the ADR a write result applies to. For supersede the
// target is the old ADR named by the call, not the newly created replacement.
func changeTarget(repo *adrstore.FSAdrRepository, args adrChangeSetArgs, plan *adr.ChangeSetPlan) *agent.ToolTarget {
	if len(args.Changes) == 0 {
		return nil
	}
	change := args.Changes[0]
	kind := strings.ToLower(strings.TrimSpace(change.Operation))
	if kind == "create" {
		if len(plan.Files) == 0 || plan.Files[0].ADR == nil {
			return nil
		}
		created := plan.Files[0].ADR
		return &agent.ToolTarget{Reference: refFor(repo, created), Title: created.Title, Kind: "create"}
	}
	current, err := resolveRef(repo, change.Reference)
	if err != nil {
		return nil
	}
	return &agent.ToolTarget{Reference: refFor(repo, current), Title: current.Title, Kind: kind}
}

func buildPlannedChanges(deps Deps, repo *adrstore.FSAdrRepository, args adrChangeSetArgs) ([]adr.Change, error) {
	created := make(map[string]string) // lower supplied id -> UUID
	updated := make(map[string]bool)
	planned := make([]adr.Change, 0, len(args.Changes))
	for i, change := range args.Changes {
		op := strings.ToLower(strings.TrimSpace(change.Operation))
		switch op {
		case "create":
			a, err := buildADR(deps, change.adrArgs)
			if err != nil {
				return nil, fmt.Errorf("change %d: %w", i, err)
			}
			id, err := createID(repo, created, change.ID, a, deps)
			if err != nil {
				return nil, fmt.Errorf("change %d: %w", i, err)
			}
			planned = append(planned, adr.Change{Operation: adr.OpCreate, UUID: id, ADR: a})
		case "update", "supersede":
			ref := strings.TrimSpace(change.Reference)
			if ref == "" {
				return nil, fmt.Errorf("change %d: %s needs a reference", i, op)
			}
			var current *adr.ADR
			if id, ok := created[strings.ToLower(ref)]; ok {
				if op == "update" {
					return nil, fmt.Errorf("change %d: cannot update an ADR created in the same call", i)
				}
				ref = id
				current = &adr.ADR{Frontmatter: adr.Frontmatter{ID: id}}
			} else {
				resolved, err := resolveRef(repo, ref)
				if err != nil {
					return nil, fmt.Errorf("change %d: resolve ADR %q: %w", i, ref, err)
				}
				current = resolved
			}
			target := current.Frontmatter.ID
			if op == "update" {
				key := strings.ToLower(target)
				if updated[key] {
					return nil, fmt.Errorf("change %d: ADR %s is updated twice", i, target)
				}
				updated[key] = true
				mergedArgs := mergeArgs(change.adrArgs, *current)
				merged, err := buildADR(deps, mergedArgs)
				if err != nil {
					return nil, fmt.Errorf("change %d: %w", i, err)
				}
				merged.Frontmatter.ID = target
				if merged.Frontmatter.Status == "superseded" {
					pointer := strings.TrimSpace(merged.Frontmatter.SupersededBy)
					if pointer == "" {
						return nil, fmt.Errorf("change %d: a superseded ADR requires supersededBy; name the successor or use supersede_adr", i)
					}
					successor, err := resolveRef(repo, pointer)
					if err != nil {
						return nil, fmt.Errorf("change %d: resolve supersededBy %q: %w", i, pointer, err)
					}
					if strings.EqualFold(successor.Frontmatter.ID, target) {
						return nil, fmt.Errorf("change %d: supersededBy cannot point to the ADR itself", i)
					}
					if createsSupersessionCycle(repo, target, successor.Frontmatter.ID) {
						return nil, fmt.Errorf("change %d: supersededBy would create a supersession cycle", i)
					}
					merged.Frontmatter.SupersededBy = adr.CanonicalFilename(successor)
				} else {
					// A non-superseded ADR cannot carry a successor pointer. Clear
					// it silently so reverting to an active status needs no extra
					// arguments and a stale frontmatter copy cannot block the write.
					merged.Frontmatter.SupersededBy = ""
				}
				planned = append(planned, adr.Change{Operation: adr.OpUpdate, UUID: target, ADR: merged})
				continue
			}
			a, err := buildADR(deps, change.adrArgs)
			if err != nil {
				return nil, fmt.Errorf("change %d: %w", i, err)
			}
			id, err := createID(repo, created, change.ID, a, deps)
			if err != nil {
				return nil, fmt.Errorf("change %d: %w", i, err)
			}
			planned = append(planned, adr.Change{Operation: adr.OpCreate, UUID: id, ADR: a})
			old := *current
			old.Frontmatter.Status = "superseded"
			old.Frontmatter.SupersededBy = adr.CanonicalFilename(a)
			planned = append(planned, adr.Change{Operation: adr.OpUpdate, UUID: target, ADR: &old})
		default:
			return nil, fmt.Errorf("change %d: unknown operation %q", i, change.Operation)
		}
	}
	return planned, nil
}

// createsSupersessionCycle reports whether pointing target at successor would
// close a supersession loop.
func createsSupersessionCycle(repo *adrstore.FSAdrRepository, target, successor string) bool {
	seen := map[string]bool{}
	current := successor
	for current != "" && !seen[strings.ToLower(current)] {
		if strings.EqualFold(current, target) {
			return true
		}
		seen[strings.ToLower(current)] = true
		a, _, err := repo.GetByUUID(current)
		if err != nil || a.Frontmatter.Status != "superseded" || a.Frontmatter.SupersededBy == "" {
			return false
		}
		next, err := resolveRef(repo, a.Frontmatter.SupersededBy)
		if err != nil {
			return false
		}
		current = next.Frontmatter.ID
	}
	return false
}

func createID(repo *adrstore.FSAdrRepository, created map[string]string, supplied string, a *adr.ADR, deps Deps) (string, error) {
	supplied = strings.TrimSpace(supplied)
	if supplied != "" {
		parsed, parseErr := uuidParse(supplied)
		if parseErr != nil {
			return "", fmt.Errorf("id %q is not a UUID v4", supplied)
		}
		if _, _, err := repo.GetByUUID(parsed); err == nil {
			return "", fmt.Errorf("ADR %s already exists", supplied)
		}
		key := strings.ToLower(supplied)
		if _, exists := created[key]; exists {
			return "", fmt.Errorf("id %s is created twice", supplied)
		}
		created[key] = supplied
		a.Frontmatter.ID = supplied
		return supplied, nil
	}
	a.Frontmatter.ID = newUUID(deps)
	return a.Frontmatter.ID, nil
}

func uuidParse(value string) (string, error) {
	parsed, err := uuid.Parse(value)
	if err != nil || adr.UUIDVersion(parsed) != 4 {
		return "", fmt.Errorf("not a UUID v4")
	}
	return parsed.String(), nil
}

// attachmentInventory reads the project's attachment inventory for lint. A
// missing resolver or store yields an empty inventory, which skips the
// attachment-presence rule.
func attachmentInventory(deps Deps) (adr.AttachmentInventory, error) {
	if deps.Attachments == nil {
		return adr.AttachmentInventory{}, nil
	}
	store, err := deps.Attachments()
	if err != nil {
		return adr.AttachmentInventory{}, fmt.Errorf("read attachment store: %w", err)
	}
	if store == nil {
		return adr.AttachmentInventory{}, nil
	}
	inventory, err := store.Inventory()
	if err != nil {
		return adr.AttachmentInventory{}, fmt.Errorf("read attachment inventory: %w", err)
	}
	return inventory, nil
}

// allowedLabels resolves the project's label taxonomy; a missing config falls
// back to the built-in default, matching the HTTP adapter.
func allowedLabels(deps Deps) []string {
	if deps.Config != nil {
		if cfg, err := deps.Config(); err == nil && cfg != nil {
			return cfg.EffectiveLabels()
		}
	}
	return config.DefaultLabels()
}

func checkDirtyTarget(ctx context.Context, deps Deps, plan *adr.ChangeSetPlan) error {
	if deps.Run.DirtyADRID == "" || deps.Run.Notifier == nil {
		return nil
	}
	for _, file := range plan.Files {
		title := ""
		if file.ADR != nil {
			title = file.ADR.Title
		}
		if err := askDirtyTarget(ctx, deps, file.UUID, title); err != nil {
			return err
		}
	}
	return nil
}

// askDirtyTarget asks the user about unsaved changes before a write targets the
// open ADR. Save means the model must re-read and retry; decline refuses the
// write so unsaved content is never silently discarded.
func askDirtyTarget(ctx context.Context, deps Deps, uuid, title string) error {
	if deps.Run.DirtyADRID == "" || deps.Run.Notifier == nil || !strings.EqualFold(uuid, deps.Run.DirtyADRID) {
		return nil
	}
	decision, err := deps.Run.Notifier.AskDirtyTarget(ctx, uuid, title)
	if err != nil {
		return err
	}
	if decision == DirtySave {
		return fmt.Errorf("%w: %s", ErrTargetSaved, title)
	}
	return fmt.Errorf("%w: %s", ErrUnsavedTarget, title)
}

func markPartialApplied(deps Deps, plan *adr.ChangeSetPlan, records []changes.Record, applyErr error) {
	var partial *adr.PartialApplyError
	if errors.As(applyErr, &partial) {
		applied := make(map[string]bool, len(partial.Applied))
		for _, path := range partial.Applied {
			applied[path] = true
		}
		for i := range records {
			if applied[records[i].Path] {
				_ = deps.Changes.MarkApplied(records[i].ID)
			} else {
				_ = deps.Changes.DeleteRecord(records[i].ID)
			}
		}
		return
	}
	removeRecords(deps, records)
}

func removeRecords(deps Deps, records []changes.Record) {
	for i := range records {
		_ = deps.Changes.DeleteRecord(records[i].ID)
	}
}

func autoKeepOldest(deps Deps) bool {
	if deps.Config == nil {
		return true
	}
	cfg, err := deps.Config()
	if err != nil || cfg == nil {
		return true
	}
	return cfg.AutoKeepOldestChanges()
}

func buildChangeEvent(group changes.Group, records []changes.Record, autoKept int, deps Deps) ChangeEvent {
	event := ChangeEvent{GroupID: group.ID, Summary: group.Summary, AutoKept: autoKept}
	for i := range records {
		record := &records[i]
		event.Added += record.Added
		event.Removed += record.Removed
		state := record.State()
		if state == changes.StateKept {
			state = changes.StatePending
		}
		event.Files = append(event.Files, ChangeFile{
			ID: record.ID, Path: record.Path, Target: record.Target, Operation: record.Operation,
			ADRUUID: record.ADRUUID, TemplateName: record.TemplateName,
			Added: record.Added, Removed: record.Removed, State: state,
		})
		if state == changes.StatePending {
			event.RevertibleIDs = append(event.RevertibleIDs, record.ID)
		}
	}
	return event
}

func changeResult(event ChangeEvent, findings []adr.Finding, note string) agent.ToolResult {
	var lines []string
	lines = append(lines, fmt.Sprintf("Applied change group %s: %s", event.GroupID, event.Summary))
	for _, file := range event.Files {
		lines = append(lines, fmt.Sprintf("- %s: %s (+%d/-%d lines)", file.Path, file.Operation, file.Added, file.Removed))
	}
	lines = append(lines, fmt.Sprintf("Total: +%d/-%d lines", event.Added, event.Removed))
	if len(findings) > 0 {
		lines = append(lines, "Warnings:")
		for _, finding := range findings {
			lines = append(lines, fmt.Sprintf("- [%s] %s (%s)", finding.Severity, finding.Message, finding.Code))
		}
	}
	lines = append(lines, note)
	if event.AutoKept > 0 {
		lines = append(lines, fmt.Sprintf("The undo retention cap was reached, so the %d oldest pending change(s) were kept automatically.", event.AutoKept))
	}
	summary := event.Summary
	if summary == "" {
		summary = "change applied"
	}
	return agent.ToolResult{
		Content: strings.Join(lines, "\n"),
		Summary: fmt.Sprintf("summary=\"%s\"", chipText(summary)),
	}
}

// changeTemplateTool writes one configured template immediately.
func changeTemplateTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "change_template",
		description: "Write a configured ADR template immediately. It can edit an existing configured template or materialize a configured-but-missing file; adding a new templates entry is a config write and is refused. The app records the write so the user can undo it.",
		parameters:  templateSchema(),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Name    string `json:"name"`
				Content string `json:"content"`
				Summary string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			return applyTemplateChange(ctx, deps, args.Name, args.Content, args.Summary)
		},
	}
}

func applyTemplateChange(_ context.Context, deps Deps, name, content, summary string) (agent.ToolResult, error) {
	if strings.TrimSpace(content) == "" {
		return agent.ToolResult{}, fmt.Errorf("content is required")
	}
	if deps.Changes == nil || deps.Targets == nil || deps.Templates == nil {
		return agent.ToolResult{}, fmt.Errorf("the change store is not available")
	}
	store, err := deps.Templates()
	if err != nil {
		return agent.ToolResult{}, err
	}
	if _, err := store.PathByName(name); err != nil {
		return agent.ToolResult{}, fmt.Errorf("template %q is not configured; add it to config.yml first: %w", name, err)
	}
	current, readErr := store.ReadByName(name)
	exists := readErr == nil
	if readErr != nil && !errors.Is(readErr, adrtemplate.ErrTemplateNotFound) {
		return agent.ToolResult{}, readErr
	}
	preContent := ""
	operation := changes.OpCreate
	if exists {
		preContent = string(current.Content)
		operation = changes.OpUpdate
	}
	preETag := ""
	if exists {
		preETag = adrtemplate.ETag(current.Content)
	}
	postETag := adrtemplate.ETag([]byte(content))
	blocks, err := changes.ComputeBlocks(name, preContent, content)
	if err != nil {
		return agent.ToolResult{}, err
	}
	diff, added, removed := changes.BuildDiff(name, name, preContent, content)
	now := nowFn(deps)
	group := changes.Group{ID: newUUID(deps), Summary: summary, RunID: deps.Run.RunID, TurnID: deps.Run.TurnID, Timestamp: now}
	record := changes.Record{
		ID: newUUID(deps), ChainID: changes.ChainID(changes.TargetRef{Target: changes.TargetTemplate, TemplateName: name}),
		GroupID: group.ID, RunID: deps.Run.RunID, TurnID: deps.Run.TurnID, Timestamp: now,
		Operation: operation, Target: changes.TargetTemplate, Path: name, TemplateName: name,
		PreContent: preContent, PostContent: content, PreETag: preETag, PostETag: postETag,
		Blocks: blocks, Diff: diff, Added: added, Removed: removed,
	}
	autoKept := 0
	appendResult, appendErr := deps.Changes.AppendRecordWithPolicy(record, autoKeepOldest(deps))
	if appendErr != nil {
		return agent.ToolResult{}, appendErr
	}
	autoKept += appendResult.AutoKept
	group.AutoKept = autoKept
	group.RecordIDs = []string{record.ID}
	if err := deps.Changes.SaveGroup(group); err != nil {
		_ = deps.Changes.DeleteRecord(record.ID)
		return agent.ToolResult{}, err
	}
	writeErr := store.WithContentWritesSuppressed(func() error {
		if exists {
			_, _, err := store.WriteByName(name, []byte(content), preETag)
			return err
		}
		_, _, err := store.CreateByName(name, []byte(content))
		return err
	})
	if writeErr != nil {
		_ = deps.Changes.DeleteRecord(record.ID)
		return agent.ToolResult{}, writeErr
	}
	if err := deps.Changes.MarkApplied(record.ID); err != nil {
		return agent.ToolResult{}, err
	}
	event := buildChangeEvent(group, []changes.Record{record}, autoKept, deps)
	if deps.Run.Notifier != nil {
		deps.Run.Notifier.ChangeApplied(event)
	}
	return changeResult(event, nil, "The app recorded this template change; the user can undo it."), nil
}

// tiny helpers kept local so the tool file does not depend on planning types.
func chipText(value string) string {
	value = strings.ReplaceAll(value, "\"", "'")
	if len(value) > 120 {
		return value[:120] + "…"
	}
	return value
}
