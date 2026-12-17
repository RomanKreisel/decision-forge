package api

// UIStateBody is the complete persisted UI preference set.
type UIStateBody struct {
	Theme                 string `json:"theme" doc:"Theme preference: system, light, or dark"`
	Language              string `json:"language" doc:"Language preference: auto, en, or de"`
	EditorMode            string `json:"editorMode" doc:"Editor surface: markdown or wysiwyg"`
	EditorTab             string `json:"editorTab" doc:"Editor tab: write or preview"`
	ChatMode              string `json:"chatMode" doc:"Agent mode: read or edit"`
	ReviewMode            string `json:"reviewMode" doc:"Change review surface: blocks or file"`
	AdrPreviewCollapsed   bool   `json:"adrPreviewCollapsed" doc:"Whether the single-ADR AI preview is collapsed"`
	SearchAnswerCollapsed bool   `json:"searchAnswerCollapsed" doc:"Whether the semantic-search answer is collapsed"`
	AdrTocCollapsed       bool   `json:"adrTocCollapsed" doc:"Whether the single-ADR table of contents is collapsed"`
}

// GetUIStateInput is the request for reading UI preferences.
type GetUIStateInput struct{}

// GetUIStateOutput is the response for reading UI preferences.
type GetUIStateOutput struct {
	Body UIStateBody
}

// PatchUIStateBody carries only the preferences to change. Omitted keys keep
// their persisted value; unknown keys in the file are preserved.
type PatchUIStateBody struct {
	Theme                 *string `json:"theme" required:"false" doc:"Theme preference: system, light, or dark"`
	Language              *string `json:"language" required:"false" doc:"Language preference: auto, en, or de"`
	EditorMode            *string `json:"editorMode" required:"false" doc:"Editor surface: markdown or wysiwyg"`
	EditorTab             *string `json:"editorTab" required:"false" doc:"Editor tab: write or preview"`
	ChatMode              *string `json:"chatMode" required:"false" doc:"Agent mode: read or edit"`
	ReviewMode            *string `json:"reviewMode" required:"false" doc:"Change review surface: blocks or file"`
	AdrPreviewCollapsed   *bool   `json:"adrPreviewCollapsed" required:"false" doc:"Whether the single-ADR AI preview is collapsed"`
	SearchAnswerCollapsed *bool   `json:"searchAnswerCollapsed" required:"false" doc:"Whether the semantic-search answer is collapsed"`
	AdrTocCollapsed       *bool   `json:"adrTocCollapsed" required:"false" doc:"Whether the single-ADR table of contents is collapsed"`
}

// PatchUIStateInput is the request for writing UI preferences.
type PatchUIStateInput struct {
	Body PatchUIStateBody
}

// PatchUIStateOutput is the response for writing UI preferences.
type PatchUIStateOutput struct {
	Body UIStateBody
}
