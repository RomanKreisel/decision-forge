package ops

import (
	"context"

	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/licenses"
	"github.com/romankreisel/decision-forge/pkg/version"
)

// GetAbout returns product metadata and the embedded license notices.
func (h *APIHandler) GetAbout(ctx context.Context, input *api.GetAboutInput) (*api.GetAboutOutput, error) {
	return &api.GetAboutOutput{Body: api.AboutBody{
		Name:    "DecisionForge",
		Version: version.Version(),
		License: "MIT",
		Source:  "https://github.com/romankreisel/decision-forge",
		Notices: licenses.Notices(),
	}}, nil
}
