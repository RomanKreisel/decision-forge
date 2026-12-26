package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/changes"
)

// aiAttachmentMaxBytes bounds one model-supplied attachment. Base64 in a tool
// call is expensive; larger files belong to the UI upload.
const aiAttachmentMaxBytes = 2 << 20

func attachmentStore(deps Deps) (*adrstore.AttachmentStore, error) {
	if deps.Attachments == nil {
		return nil, fmt.Errorf("attachments are not available")
	}
	return deps.Attachments()
}

func attachmentReferenceParam() param {
	return param{Type: "string", Description: "ADR reference: adr:// UUID, filename, or UUID prefix"}
}

func attachmentFilenameParam() param {
	return param{Type: "string", Description: "Stored attachment filename, e.g. diagram.png"}
}

func listAdrAttachmentsTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "list_adr_attachments",
		description: "List one ADR's attachments with filename, relative path, canonical ref, size, content type, and inline flag.",
		parameters: schema(map[string]param{
			"reference": attachmentReferenceParam(),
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
				return agent.ToolResult{}, err
			}
			store, err := attachmentStore(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			items, err := store.List(a.Frontmatter.ID)
			if err != nil {
				return agent.ToolResult{}, err
			}
			if len(items) == 0 {
				return agent.ToolResult{Content: "No attachments.", Summary: `summary="0 attachments"`}, nil
			}
			lines := make([]string, 0, len(items))
			for _, item := range items {
				lines = append(lines, fmt.Sprintf("%s | %s | %d B | %s | inline=%t | %s",
					item.Filename, item.Path(), item.Size, item.ContentType, item.Inline, item.Ref()))
			}
			return agent.ToolResult{
				Content: strings.Join(lines, "\n"),
				Summary: fmt.Sprintf("summary=\"%d attachment(s)\"", len(items)),
			}, nil
		},
	}
}

func readAdrAttachmentTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "read_adr_attachment",
		description: "Read one attachment's metadata. Text-like content is returned up to the content cap; binary bytes are not returned.",
		parameters: schema(map[string]param{
			"reference": attachmentReferenceParam(),
			"filename":  attachmentFilenameParam(),
		}, []string{"reference", "filename"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
				Filename  string `json:"filename"`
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
				return agent.ToolResult{}, err
			}
			store, err := attachmentStore(deps)
			if err != nil {
				return agent.ToolResult{}, err
			}
			attachment, data, err := store.Get(a.Frontmatter.ID, args.Filename)
			if err != nil {
				return agent.ToolResult{}, err
			}
			var content strings.Builder
			fmt.Fprintf(&content, "%s | %s | %d B | %s | inline=%t | %s",
				attachment.Filename, attachment.Path(), attachment.Size, attachment.ContentType, attachment.Inline, attachment.Ref())
			if isTextAttachment(attachment.ContentType) {
				content.WriteString("\n\n")
				content.WriteString(truncate(string(data), ContentCap))
			} else {
				content.WriteString("\n\n[binary attachment; bytes are available through the attachment API]")
			}
			return agent.ToolResult{Content: content.String(), Summary: `summary="attachment read"`}, nil
		},
	}
}

func uploadAdrAttachmentTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "upload_adr_attachment",
		description: "Upload a new attachment owned by an existing ADR and return its relative path. The ADR must already exist; create it first when needed. Insert the returned path into the ADR body with update_adr. contentBase64 is the raw file base64-encoded; the app records the write for undo.",
		parameters: schema(map[string]param{
			"reference":     attachmentReferenceParam(),
			"filename":      attachmentFilenameParam(),
			"contentBase64": {Type: "string", Description: "Raw file bytes, base64-encoded (at most 2 MiB decoded)"},
			"summary":       {Type: "string", Description: "Short human summary for the change card"},
		}, []string{"reference", "filename", "contentBase64"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference     string `json:"reference"`
				Filename      string `json:"filename"`
				ContentBase64 string `json:"contentBase64"`
				Summary       string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, a, store, err := resolveAttachmentTarget(deps, args.Reference)
			if err != nil {
				return agent.ToolResult{}, err
			}
			data, err := decodeAttachmentBytes(args.ContentBase64)
			if err != nil {
				return agent.ToolResult{}, err
			}
			attachment, err := store.Upload(a.Frontmatter.ID, args.Filename, data)
			if err != nil {
				return agent.ToolResult{}, err
			}
			summary := strings.TrimSpace(args.Summary)
			if summary == "" {
				summary = "Uploaded " + attachment.Filename
			}
			result, err := recordAttachmentChange(ctx, deps, repo, a, attachment.Path(), changes.OpCreate, "", base64.StdEncoding.EncodeToString(data), summary)
			if err != nil {
				_ = store.DeleteChecked(a.Frontmatter.ID, attachment.Filename, attachment.Hash)
				return agent.ToolResult{}, err
			}
			result.Content += fmt.Sprintf("\nInsert this relative path into the ADR body: %s", attachment.Path())
			return result, nil
		},
	}
}

func replaceAdrAttachmentTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "replace_adr_attachment",
		description: "Replace an existing attachment's bytes at the same filename. The app records the write for undo.",
		parameters: schema(map[string]param{
			"reference":     attachmentReferenceParam(),
			"filename":      attachmentFilenameParam(),
			"contentBase64": {Type: "string", Description: "Raw file bytes, base64-encoded (at most 2 MiB decoded)"},
			"summary":       {Type: "string", Description: "Short human summary for the change card"},
		}, []string{"reference", "filename", "contentBase64"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference     string `json:"reference"`
				Filename      string `json:"filename"`
				ContentBase64 string `json:"contentBase64"`
				Summary       string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, a, store, err := resolveAttachmentTarget(deps, args.Reference)
			if err != nil {
				return agent.ToolResult{}, err
			}
			previousAttachment, previous, err := store.Get(a.Frontmatter.ID, args.Filename)
			if err != nil {
				return agent.ToolResult{}, err
			}
			data, err := decodeAttachmentBytes(args.ContentBase64)
			if err != nil {
				return agent.ToolResult{}, err
			}
			attachment, err := store.ReplaceChecked(a.Frontmatter.ID, args.Filename, data, previousAttachment.Hash)
			if err != nil {
				return agent.ToolResult{}, err
			}
			summary := strings.TrimSpace(args.Summary)
			if summary == "" {
				summary = "Replaced " + attachment.Filename
			}
			result, err := recordAttachmentChange(ctx, deps, repo, a, attachment.Path(), changes.OpUpdate,
				base64.StdEncoding.EncodeToString(previous), base64.StdEncoding.EncodeToString(data), summary)
			if err != nil {
				_, _ = store.ReplaceChecked(a.Frontmatter.ID, args.Filename, previous, attachment.Hash)
				return agent.ToolResult{}, err
			}
			return result, nil
		},
	}
}

func deleteAdrAttachmentTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "delete_adr_attachment",
		description: "Delete one attachment. The app records the write for undo, which restores the bytes.",
		parameters: schema(map[string]param{
			"reference": attachmentReferenceParam(),
			"filename":  attachmentFilenameParam(),
			"summary":   {Type: "string", Description: "Short human summary for the change card"},
		}, []string{"reference", "filename"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Reference string `json:"reference"`
				Filename  string `json:"filename"`
				Summary   string `json:"summary"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			repo, a, store, err := resolveAttachmentTarget(deps, args.Reference)
			if err != nil {
				return agent.ToolResult{}, err
			}
			attachment, previous, err := store.Get(a.Frontmatter.ID, args.Filename)
			if err != nil {
				return agent.ToolResult{}, err
			}
			if err := store.DeleteChecked(a.Frontmatter.ID, args.Filename, attachment.Hash); err != nil {
				return agent.ToolResult{}, err
			}
			summary := strings.TrimSpace(args.Summary)
			if summary == "" {
				summary = "Deleted " + attachment.Filename
			}
			result, err := recordAttachmentChange(ctx, deps, repo, a, attachment.Path(), changes.OpDelete,
				base64.StdEncoding.EncodeToString(previous), "", summary)
			if err != nil {
				_, _ = store.RestoreChecked(a.Frontmatter.ID, args.Filename, previous, "", false)
				return agent.ToolResult{}, err
			}
			return result, nil
		},
	}
}

func resolveAttachmentTarget(deps Deps, reference string) (*adrstore.FSAdrRepository, *adr.ADR, *adrstore.AttachmentStore, error) {
	repo, err := requireRepo(deps)
	if err != nil {
		return nil, nil, nil, err
	}
	a, err := resolveRef(repo, reference)
	if err != nil {
		return nil, nil, nil, err
	}
	store, err := attachmentStore(deps)
	if err != nil {
		return nil, nil, nil, err
	}
	return repo, a, store, nil
}

func decodeAttachmentBytes(content string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(content))
	if err != nil {
		return nil, fmt.Errorf("contentBase64 is not valid base64: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("attachment content is empty")
	}
	if len(data) > aiAttachmentMaxBytes {
		return nil, fmt.Errorf("attachment exceeds the %d byte AI upload limit", aiAttachmentMaxBytes)
	}
	return data, nil
}

func recordAttachmentChange(
	ctx context.Context,
	deps Deps,
	repo *adrstore.FSAdrRepository,
	a *adr.ADR,
	path, operation, preContent, postContent, summary string,
) (agent.ToolResult, error) {
	if deps.Changes == nil || deps.Targets == nil {
		return agent.ToolResult{}, fmt.Errorf("the change store is not available")
	}
	now := nowFn(deps)
	group := changes.Group{
		ID:        newUUID(deps),
		Summary:   summary,
		RunID:     deps.Run.RunID,
		TurnID:    deps.Run.TurnID,
		Timestamp: now,
	}
	record := changes.Record{
		ID:          newUUID(deps),
		ChainID:     changes.ChainID(changes.TargetRef{Target: changes.TargetAttachment, Path: path}),
		GroupID:     group.ID,
		RunID:       deps.Run.RunID,
		TurnID:      deps.Run.TurnID,
		Timestamp:   now,
		Operation:   operation,
		Target:      changes.TargetAttachment,
		Path:        path,
		ADRUUID:     a.Frontmatter.ID,
		PreContent:  preContent,
		PostContent: postContent,
		Diff:        summary,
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
	if err := deps.Changes.MarkApplied(record.ID); err != nil {
		return agent.ToolResult{}, err
	}
	if stored, _, findErr := deps.Changes.FindRecord(record.ID); findErr == nil {
		record = *stored
	}
	event := buildChangeEvent(group, []changes.Record{record}, group.AutoKept, deps)
	if deps.Run.Notifier != nil {
		deps.Run.Notifier.ChangeApplied(event)
	}
	result := changeResult(event, nil, "The app recorded the attachment change; undo restores the previous bytes.")
	result.Target = &agent.ToolTarget{Reference: refFor(repo, a), Title: a.Title, Kind: "attachment"}
	return result, nil
}

func isTextAttachment(contentType string) bool {
	lower := strings.ToLower(contentType)
	return strings.HasPrefix(lower, "text/") ||
		lower == "application/json" ||
		lower == "application/xml" ||
		strings.HasSuffix(lower, "+json") ||
		strings.HasSuffix(lower, "+xml")
}
