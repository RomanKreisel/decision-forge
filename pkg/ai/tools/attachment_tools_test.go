package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"uuid"
)

const toolTestPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func newAttachmentRegistry(t *testing.T, repo *adrstore.FSAdrRepository, mode string) (*Registry, *changes.Store, *adrstore.AttachmentStore) {
	t.Helper()
	root := filepath.Dir(repo.Dir())
	store := changes.NewStore(root)
	attachmentStore := adrstore.NewAttachmentStore(repo.Dir(), 10<<20)
	registry := NewRegistry(Deps{
		Repo:        func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Attachments: func() (*adrstore.AttachmentStore, error) { return attachmentStore, nil },
		Changes:     store,
		Targets:     changes.NewRepositoryTargets(repo, nil),
		Run:         RunInfo{Mode: mode},
		NewUUID:     func() string { return uuid.New().String() },
	})
	return registry, store, attachmentStore
}

func TestAttachmentToolsRegistration(t *testing.T) {
	repo, _ := toolRepo(t)
	edit, _, _ := newAttachmentRegistry(t, repo, "edit")
	for _, name := range []string{
		"list_adr_attachments", "read_adr_attachment",
		"upload_adr_attachment", "replace_adr_attachment", "delete_adr_attachment",
	} {
		if !edit.Has(Namespace + name) {
			t.Errorf("%s missing in edit mode", name)
		}
	}
	read, _, _ := newAttachmentRegistry(t, repo, "read")
	for _, name := range []string{"list_adr_attachments", "read_adr_attachment"} {
		if !read.Has(Namespace + name) {
			t.Errorf("%s missing in read mode", name)
		}
	}
	for _, name := range []string{"upload_adr_attachment", "replace_adr_attachment", "delete_adr_attachment"} {
		if read.Has(Namespace + name) {
			t.Errorf("%s must be omitted in read mode", name)
		}
	}
}

func TestAttachmentToolsUploadListReadReplaceDelete(t *testing.T) {
	repo, _ := toolRepo(t)
	registry, changeStore, attachmentStore := newAttachmentRegistry(t, repo, "edit")
	owner := "11111111-1111-4111-8111-111111111111"

	upload, ok := registry.Get(Namespace + "upload_adr_attachment")
	if !ok {
		t.Fatal("upload tool missing")
	}
	runToolJSON(t, upload, map[string]any{
		"reference":     owner,
		"filename":      "diagram.png",
		"contentBase64": toolTestPNG,
	})
	items, err := attachmentStore.List(owner)
	if err != nil || len(items) != 1 {
		t.Fatalf("list = %v, %v", items, err)
	}
	if items[0].Filename != "diagram.png" || !items[0].Inline {
		t.Fatalf("stored = %+v", items[0])
	}

	list, _ := registry.Get(Namespace + "list_adr_attachments")
	listed := runToolJSON(t, list, map[string]any{"reference": owner})
	if !containsAll(listed.Content, "diagram.png", "inline=true") {
		t.Fatalf("list content = %q", listed.Content)
	}

	read, _ := registry.Get(Namespace + "read_adr_attachment")
	readResult := runToolJSON(t, read, map[string]any{"reference": owner, "filename": "diagram.png"})
	if !containsAll(readResult.Content, "diagram.png", "image/png") {
		t.Fatalf("read content = %q", readResult.Content)
	}

	replace, _ := registry.Get(Namespace + "replace_adr_attachment")
	replacement := base64.StdEncoding.EncodeToString(append(mustDecode(t, toolTestPNG), 0x00))
	runToolJSON(t, replace, map[string]any{"reference": owner, "filename": "diagram.png", "contentBase64": replacement})
	updated, _, err := attachmentStore.Get(owner, "diagram.png")
	if err != nil || updated.Size == items[0].Size {
		t.Fatalf("replace did not change the file: %+v, %v", updated, err)
	}

	chains, err := changeStore.ListChains()
	if err != nil || len(chains) == 0 {
		t.Fatalf("change chains = %v, %v", chains, err)
	}
	foundAttachment := false
	for _, chain := range chains {
		if chain.Target == changes.TargetAttachment {
			foundAttachment = true
		}
	}
	if !foundAttachment {
		t.Fatal("no attachment chain recorded")
	}

	deleteTool, _ := registry.Get(Namespace + "delete_adr_attachment")
	runToolJSON(t, deleteTool, map[string]any{"reference": owner, "filename": "diagram.png"})
	after, err := attachmentStore.List(owner)
	if err != nil || len(after) != 0 {
		t.Fatalf("after delete = %v, %v", after, err)
	}
}

func TestAttachmentToolsRejectOversizeAndInvalidBase64(t *testing.T) {
	repo, _ := toolRepo(t)
	registry, _, _ := newAttachmentRegistry(t, repo, "edit")
	upload, _ := registry.Get(Namespace + "upload_adr_attachment")
	if _, err := runToolError(upload, map[string]any{
		"reference":     "11111111-1111-4111-8111-111111111111",
		"filename":      "large.bin",
		"contentBase64": base64.StdEncoding.EncodeToString(make([]byte, aiAttachmentMaxBytes+1)),
	}); err == nil {
		t.Fatal("expected the oversize upload to fail")
	}
	if _, err := runToolError(upload, map[string]any{
		"reference":     "11111111-1111-4111-8111-111111111111",
		"filename":      "bad.bin",
		"contentBase64": "not base64!",
	}); err == nil {
		t.Fatal("expected invalid base64 to fail")
	}
}

func runToolError(tool agent.Tool, args map[string]any) (agent.ToolResult, error) {
	encoded, err := json.Marshal(args)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return tool.Run(context.Background(), string(encoded))
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(value, part) {
			return false
		}
	}
	return true
}

func mustDecode(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
