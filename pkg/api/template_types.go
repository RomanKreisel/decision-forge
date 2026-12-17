package api

// ADRTemplateBody is the raw Markdown of the editable ADR template together
// with its configured identity.
type ADRTemplateBody struct {
	Name    string `json:"name" doc:"Configured template name"`
	Path    string `json:"path" doc:"Template path relative to the ADR directory"`
	Content string `json:"content" doc:"Raw template Markdown, including frontmatter"`
}

// GetAdrTemplateInput is the request for reading the ADR template.
type GetAdrTemplateInput struct {
	Name string `query:"name" doc:"Configured template name; defaults to the first template"`
}

// GetAdrTemplateOutput is the response for reading the ADR template.
type GetAdrTemplateOutput struct {
	Body ADRTemplateBody
	ETag string `header:"ETag"`
}

// UpdateAdrTemplateBody is the request body for writing the ADR template.
type UpdateAdrTemplateBody struct {
	Content string `json:"content" doc:"Raw template Markdown, including frontmatter"`
}

// UpdateAdrTemplateInput is the request for writing the ADR template.
type UpdateAdrTemplateInput struct {
	Name    string `query:"name" doc:"Configured template name; defaults to the first template"`
	IfMatch string `header:"If-Match" doc:"Strong quoted ETag for optimistic locking"`
	Body    UpdateAdrTemplateBody
}

// UpdateAdrTemplateOutput is the response for writing the ADR template.
type UpdateAdrTemplateOutput struct {
	Body ADRTemplateBody
	ETag string `header:"ETag"`
}

// ValidateAdrTemplateInput is the request for linting a template draft.
type ValidateAdrTemplateInput struct {
	Body UpdateAdrTemplateBody
}

// ValidateAdrTemplateOutput is the response for linting a template draft.
type ValidateAdrTemplateOutput struct {
	Body []FindingBody
}

// ResetAdrTemplateInput is the request for resetting the ADR template.
type ResetAdrTemplateInput struct {
	Name          string `query:"name" doc:"Configured template name; defaults to the first template"`
	RequestedWith string `header:"X-Requested-With" required:"true" doc:"Custom header required to prevent cross-site request forgery"`
}

// ResetAdrTemplateOutput is the response for resetting the ADR template.
type ResetAdrTemplateOutput struct {
	Body ADRTemplateBody
	ETag string `header:"ETag"`
}
