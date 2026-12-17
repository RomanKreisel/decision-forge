package ops

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/uistate"
)

// GetUIState returns the complete persisted preference set.
func (h *APIHandler) GetUIState(ctx context.Context, input *api.GetUIStateInput) (*api.GetUIStateOutput, error) {
	if h.projectRoot == "" {
		return nil, huma.Error500InternalServerError("project config not wired")
	}
	state, err := uistate.NewStore(h.projectRoot).Load()
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.GetUIStateOutput{Body: uiStateToBody(state)}, nil
}

// PatchUIState merges only the provided preferences. Unknown keys already in
// the file are preserved, and an invalid value is refused with 400 before any
// write.
func (h *APIHandler) PatchUIState(ctx context.Context, input *api.PatchUIStateInput) (*api.PatchUIStateOutput, error) {
	if h.projectRoot == "" {
		return nil, huma.Error500InternalServerError("project config not wired")
	}
	state, err := uistate.NewStore(h.projectRoot).Patch(uistate.Patch{
		Theme: input.Body.Theme, Language: input.Body.Language,
		EditorMode: input.Body.EditorMode, EditorTab: input.Body.EditorTab,
		ChatMode: input.Body.ChatMode, ReviewMode: input.Body.ReviewMode,
		AdrPreviewCollapsed: input.Body.AdrPreviewCollapsed, SearchAnswerCollapsed: input.Body.SearchAnswerCollapsed,
		AdrTocCollapsed: input.Body.AdrTocCollapsed,
	})
	if err != nil {
		if errors.Is(err, uistate.ErrInvalidValue) {
			return nil, huma.Error400BadRequest(err.Error())
		}
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.PatchUIStateOutput{Body: uiStateToBody(state)}, nil
}

func uiStateToBody(state uistate.State) api.UIStateBody {
	return api.UIStateBody{
		Theme: state.Theme, Language: state.Language,
		EditorMode: state.EditorMode, EditorTab: state.EditorTab, ChatMode: state.ChatMode,
		ReviewMode:          state.ReviewMode,
		AdrPreviewCollapsed: state.AdrPreviewCollapsed, SearchAnswerCollapsed: state.SearchAnswerCollapsed,
		AdrTocCollapsed: state.AdrTocCollapsed,
	}
}
