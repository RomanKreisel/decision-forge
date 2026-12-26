package api

// ADRBody is the JSON body for a full ADR (Get response, Create/Update request).
type ADRBody struct {
	ID             string           `json:"id" doc:"UUID v4 of the ADR"`
	Title          string           `json:"title" doc:"Concise title of the decision"`
	Status         string           `json:"status" enum:"proposed,accepted,deprecated,superseded,rejected" doc:"ADR lifecycle status"`
	SupersededBy   string           `json:"supersededBy" required:"false" doc:"adr:// reference of the ADR that superseded this one"`
	Date           string           `json:"date" doc:"Date in YYYY-MM-DD format"`
	DecisionMakers []RoleMemberBody `json:"decision-makers" doc:"People who made the decision (MADR role)"`
	Consulted      []RoleMemberBody `json:"consulted" required:"false" doc:"People consulted before the decision (MADR role)"`
	Informed       []RoleMemberBody `json:"informed" required:"false" doc:"People kept informed about the decision (MADR role)"`
	Notes          string           `json:"notes" required:"false" doc:"Additional notes or context"`
	Labels         []string         `json:"labels" required:"false" doc:"Project-defined labels attached to this ADR"`
	Body           string           `json:"body" doc:"Markdown body (without frontmatter)"`
}

// RoleMemberBody is a person in one MADR role. Stance is optional and only
// meaningful for decision-makers.
type RoleMemberBody struct {
	Name   string `json:"name" doc:"Full name"`
	Email  string `json:"email" doc:"Email address"`
	Stance string `json:"stance,omitempty" required:"false" enum:"agree,disagree,neutral" doc:"Optional stance; only decision-makers may set it"`
}

// ADRListItem is a compact ADR representation for list responses.
type ADRListItem struct {
	ID        string   `json:"id" doc:"UUID v4 of the ADR"`
	Title     string   `json:"title" doc:"Concise title"`
	Status    string   `json:"status" enum:"proposed,accepted,deprecated,superseded,rejected" doc:"ADR lifecycle status"`
	Date      string   `json:"date" doc:"Date in YYYY-MM-DD format"`
	Labels    []string `json:"labels" required:"false" doc:"Project-defined labels attached to this ADR"`
	Ambiguous bool     `json:"ambiguous" required:"false" doc:"True when more than one file claims this UUID"`
}

// DiagnosticBody is one corpus entry the app saw but could not use.
type DiagnosticBody struct {
	Path    string `json:"path" doc:"Absolute path of the file or directory"`
	Kind    string `json:"kind" enum:"unparseable,subdirectory,non-adr-file,unstable-read" doc:"Why the entry is not part of the list"`
	Message string `json:"message" doc:"Human-readable explanation"`
}

// ListAdrsBody is the list response: usable items plus the diagnostics of the
// scan and a generation marker that changes on every reload.
type ListAdrsBody struct {
	Items       []ADRListItem    `json:"items"`
	Diagnostics []DiagnosticBody `json:"diagnostics"`
	Generation  int64            `json:"generation"`
}

// ListAdrsInput is the request for listing ADRs.
type ListAdrsInput struct{}

// ListAdrsOutput is the response for the List ADRs endpoint.
type ListAdrsOutput struct {
	Body ListAdrsBody
}

// GetAdrInput is the request for getting a single ADR.
type GetAdrInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
}

// GetAdrOutput is the response for the Get ADR endpoint.
type GetAdrOutput struct {
	Body ADRBody
	ETag string `header:"ETag"`
}

// AdrPreviewBody is the short AI-generated preview of one ADR.
type AdrPreviewBody struct {
	Preview string `json:"preview" doc:"Two- or three-sentence AI preview of the ADR"`
}

// GetAdrPreviewInput is the request for an ADR preview.
type GetAdrPreviewInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
}

// GetAdrPreviewOutput is the response for the ADR preview endpoint.
type GetAdrPreviewOutput struct {
	Body AdrPreviewBody
}

// CreateAdrInput is the request body for creating an ADR.
type CreateAdrInput struct {
	Body ADRBody
}

// CreateAdrOutput is the response for creating an ADR.
type CreateAdrOutput struct {
	Body ADRBody
	ETag string `header:"ETag"`
}

// UpdateAdrInput is the request for updating an ADR.
type UpdateAdrInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
	IfMatch string `header:"If-Match" doc:"Strong quoted ETag for optimistic locking"`
	Body    ADRBody
}

// UpdateAdrOutput is the response for updating an ADR.
type UpdateAdrOutput struct {
	Body ADRBody
	ETag string `header:"ETag"`
}

// DeleteAdrInput is the request for deleting an ADR.
type DeleteAdrInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
	IfMatch string `header:"If-Match" doc:"Strong quoted ETag for optimistic locking"`
}

// DeleteBody is the response body for the delete endpoint.
type DeleteBody struct {
	Deleted bool `json:"deleted"`
}

// DeleteAdrOutput is the response for deleting an ADR.
type DeleteAdrOutput struct {
	Body DeleteBody
}

// FindingBody is a single lint finding returned by the validate endpoint.
type FindingBody struct {
	Line     int    `json:"line" doc:"Line number in the ADR (0 when unknown)"`
	Severity string `json:"severity" enum:"error,warning" doc:"Severity of the finding"`
	Code     string `json:"code" doc:"Stable machine-readable rule code"`
	Field    string `json:"field" doc:"Frontmatter field or body the finding relates to"`
	Target   string `json:"target" doc:"Rule-specific locator (e.g. broken-link target filename); empty when not applicable"`
	Message  string `json:"message" doc:"Human-readable description"`
}

// ValidateAdrInput is the request for validating an ADR draft in create mode.
type ValidateAdrInput struct {
	Body ADRBody
}

// ValidateAdrEditInput is the request for validating an existing ADR draft in
// edit mode.
type ValidateAdrEditInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
	Body    ADRBody
}

// ValidateAdrOutput is the response for the validate endpoint.
type ValidateAdrOutput struct {
	Body []FindingBody
}

// LabelSuggestionBody is the draft used to propose project labels.
type LabelSuggestionBody struct {
	Title         string   `json:"title" required:"false" doc:"Draft ADR title"`
	Body          string   `json:"body" required:"false" doc:"Draft ADR Markdown body"`
	Status        string   `json:"status" required:"false" doc:"Draft ADR status"`
	CurrentLabels []string `json:"currentLabels" required:"false" doc:"Labels already selected"`
}

// LabelSuggestionResultBody is the AI proposal relative to currentLabels.
type LabelSuggestionResultBody struct {
	Available bool     `json:"available" doc:"True when AI is enabled and a provider key is configured"`
	Suggested []string `json:"suggested" required:"false" doc:"Labels from the project taxonomy that match the draft"`
	Added     []string `json:"added" required:"false" doc:"Suggested labels not in currentLabels"`
	Removed   []string `json:"removed" required:"false" doc:"Current labels that are not suggested"`
	Model     string   `json:"model" required:"false" doc:"Model used for the suggestion"`
}

// LabelSuggestionInput is the request for label suggestions.
type LabelSuggestionInput struct {
	Body LabelSuggestionBody
}

// LabelSuggestionOutput is the response for label suggestions.
type LabelSuggestionOutput struct {
	Body LabelSuggestionResultBody
}
