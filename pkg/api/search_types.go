package api

// SearchADRsInput is the request of GET /api/ai/search. Status may be repeated
// (?status=accepted&status=proposed) or comma-separated.
type SearchADRsInput struct {
	Query  string   `query:"q" required:"true" doc:"Natural-language search query"`
	Status []string `query:"status,explode" required:"false" doc:"Optional ADR status filter; repeat status or comma-separate values"`
}

// SearchHitBody is one semantic-search result.
type SearchHitBody struct {
	ID        string   `json:"id" doc:"ADR UUID"`
	Reference string   `json:"reference" doc:"Canonical adr:// reference"`
	Title     string   `json:"title" doc:"ADR title"`
	Status    string   `json:"status" doc:"ADR status"`
	Date      string   `json:"date" doc:"ADR date"`
	Labels    []string `json:"labels" required:"false" doc:"Project-defined labels attached to this ADR"`
	Rating    string   `json:"rating,omitempty" required:"false" enum:"high,medium,low" doc:"Qualitative match rating; omitted when the model output was unusable"`
}

// SearchADRsBody is the semantic-search response.
type SearchADRsBody struct {
	Answer         string          `json:"answer,omitempty" required:"false" doc:"Grounded short answer for a question-shaped query"`
	Hits           []SearchHitBody `json:"hits" doc:"Ranked hits"`
	EligibleCount  int             `json:"eligibleCount" doc:"Number of ADRs eligible under the status filter"`
	StatusCounts   map[string]int  `json:"statusCounts" doc:"Corpus counts per status"`
	Fallback       bool            `json:"fallback,omitempty" doc:"True when the model stage failed and the hits are cosine order without ratings"`
	FallbackKind   string          `json:"fallbackKind,omitempty" required:"false" enum:"embeddings,ordering" doc:"Fallback that produced this response: embeddings when ranked from AI summaries, ordering when the model rerank failed"`
	FallbackReason string          `json:"fallbackReason,omitempty" required:"false" doc:"Sanitized reason for the fallback, when one occurred"`
}

// SearchADRsOutput is the response of GET /api/ai/search.
type SearchADRsOutput struct {
	Body SearchADRsBody
}
