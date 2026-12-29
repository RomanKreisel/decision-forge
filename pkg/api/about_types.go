package api

import "context"

// AboutHandler serves product and license information.
type AboutHandler interface {
	GetAbout(ctx context.Context, input *GetAboutInput) (*GetAboutOutput, error)
}

// AboutBody is the response body of the about endpoint.
type AboutBody struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	License string `json:"license"`
	Source  string `json:"source"`
	Notices string `json:"notices" doc:"Generated license and third-party notices text"`
}

// GetAboutInput is the request for reading about information.
type GetAboutInput struct{}

// GetAboutOutput is the response for reading about information.
type GetAboutOutput struct {
	Body AboutBody
}
