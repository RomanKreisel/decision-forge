package api

// ExportRequest is the shared selection and option payload of the plan and
// export-job endpoints. Statuses is a pointer so an omitted field (default
// accepted seeds) is distinguishable from an explicit empty list (no status
// seeds; only valid together with include).
type ExportRequest struct {
	Statuses       *[]string `json:"statuses,omitempty" required:"false" doc:"Status seed set; omit for [accepted], or send [] for no status seeds (requires include)"`
	Include        []string  `json:"include,omitempty" required:"false" doc:"ADR UUIDs to add to the seed set regardless of status"`
	Exclude        []string  `json:"exclude,omitempty" required:"false" doc:"ADR UUIDs to remove from the seed set; a referenced target cannot be excluded"`
	Exact          bool      `json:"exact,omitempty" required:"false" doc:"Use exactly the include set and skip reference closure (for the single-ADR print action)"`
	Summaries      string    `json:"summaries,omitempty" required:"false" doc:"AI summary mode: off, auto, or require; defaults to auto"`
	NoSummaryCache bool      `json:"noSummaryCache,omitempty" required:"false" doc:"Generate summaries without writing sidecars (current adrsummary generation may still cache)"`
	Title          string    `json:"title,omitempty" required:"false" doc:"Site title; defaults to Architecture Decisions"`
	Language       string    `json:"language,omitempty" required:"false" enum:"en,de" doc:"Site chrome language; defaults to en"`
	Search         *bool     `json:"search,omitempty" required:"false" doc:"Include JavaScript assets (search and permalink copy); defaults to true"`
	Format         string    `json:"format,omitempty" required:"false" doc:"Output format: zip (default) or print (one merged print-ready HTML document)"`
}

// ExportCatalogInput is the request for GET /api/export/catalog.
type ExportCatalogInput struct{}

// ExportCatalogRoleMember is one person in a MADR role of a catalog ADR.
type ExportCatalogRoleMember struct {
	Name   string `json:"name" doc:"Full name"`
	Email  string `json:"email" doc:"Email address"`
	Stance string `json:"stance,omitempty" required:"false" doc:"Optional stance; only decision-makers set it"`
}

// ExportCatalogItem is one ADR in the catalog.
type ExportCatalogItem struct {
	ID             string                    `json:"id" doc:"ADR UUID"`
	Title          string                    `json:"title" doc:"ADR title"`
	Status         string                    `json:"status" doc:"ADR lifecycle status"`
	Date           string                    `json:"date" doc:"ADR date in YYYY-MM-DD format"`
	Labels         []string                  `json:"labels,omitempty" required:"false" doc:"Project-defined labels attached to this ADR"`
	SupersededBy   string                    `json:"supersededBy,omitempty" required:"false" doc:"Raw supersededBy value when present"`
	Notes          string                    `json:"notes,omitempty" required:"false" doc:"Published notes metadata"`
	DecisionMakers []ExportCatalogRoleMember `json:"decision-makers,omitempty" required:"false" doc:"Published decision-maker metadata"`
	Consulted      []ExportCatalogRoleMember `json:"consulted,omitempty" required:"false" doc:"Published consulted metadata"`
	Informed       []ExportCatalogRoleMember `json:"informed,omitempty" required:"false" doc:"Published informed metadata"`
	HasSummary     bool                      `json:"hasSummary" doc:"True when a current cached summary exists for the configured model"`
	SummaryState   string                    `json:"summaryState" enum:"cached,missing" doc:"Cached summary availability"`
}

// ExportCatalogEdge is one resolved directed reference between two ADRs.
type ExportCatalogEdge struct {
	From   string `json:"from" doc:"Referring ADR UUID"`
	To     string `json:"to" doc:"Referenced ADR UUID"`
	Kind   string `json:"kind" enum:"body,supersededBy" doc:"Reference kind"`
	Anchor string `json:"anchor,omitempty" required:"false" doc:"Fragment without the leading #"`
}

// ExportUnresolvedReference is a reference whose target is not in the corpus.
type ExportUnresolvedReference struct {
	From        string `json:"from" doc:"Referring ADR UUID"`
	Kind        string `json:"kind" enum:"body,supersededBy" doc:"Reference kind"`
	Destination string `json:"destination" doc:"Unresolved link destination"`
}

// ExportCatalogSummaryBody is the corpus-wide cached summary availability.
type ExportCatalogSummaryBody struct {
	Model       string `json:"model" doc:"Summary model the availability was computed for"`
	AIAvailable bool   `json:"aiAvailable" doc:"True when AI summaries could be generated for this project"`
	Cached      int    `json:"cached" doc:"ADRs with a current cached summary"`
	Missing     int    `json:"missing" doc:"ADRs without a current cached summary"`
}

// ExportCatalogBody is the response of GET /api/export/catalog.
type ExportCatalogBody struct {
	Items      []ExportCatalogItem         `json:"items" doc:"Every parsed ADR"`
	Edges      []ExportCatalogEdge         `json:"edges" doc:"Every resolved directed reference"`
	Unresolved []ExportUnresolvedReference `json:"unresolved" required:"false" doc:"References whose targets are not in the corpus"`
	Summaries  ExportCatalogSummaryBody    `json:"summaries" doc:"Cached summary availability; never triggers a model call"`
}

// ExportCatalogOutput is the response output for the catalog endpoint.
type ExportCatalogOutput struct {
	Body ExportCatalogBody
}

// ExportPlanItem is one ADR in a synchronous plan response.
type ExportPlanItem struct {
	ID            string   `json:"id" doc:"ADR UUID"`
	Title         string   `json:"title" doc:"ADR title"`
	Status        string   `json:"status" doc:"ADR lifecycle status"`
	Date          string   `json:"date" doc:"ADR date in YYYY-MM-DD format"`
	Selected      bool     `json:"selected" doc:"True when the ADR is part of the effective selection"`
	Locked        bool     `json:"locked" doc:"True when an included ADR references this one"`
	LockReferrers []string `json:"lockReferrers" required:"false" doc:"Included ADRs that reference this ADR"`
	Reason        string   `json:"reason,omitempty" required:"false" enum:"status,include,reference" doc:"Why the ADR is selected"`
	SummaryState  string   `json:"summaryState" enum:"off,cached,missing" doc:"Summary state under the requested mode"`
}

// ExportSummaryPlanBody is the summary preflight of a plan.
type ExportSummaryPlanBody struct {
	Mode         string `json:"mode" enum:"off,auto,require" doc:"Requested summary mode"`
	Model        string `json:"model" doc:"Configured summary model"`
	Cached       int    `json:"cached" doc:"Selected ADRs with a current cached summary"`
	Missing      int    `json:"missing" doc:"Selected ADRs without a current cached summary"`
	AIAvailable  bool   `json:"aiAvailable" doc:"True when AI generation is available"`
	WillGenerate bool   `json:"willGenerate" doc:"True when the job would generate missing summaries"`
	Used         bool   `json:"used" doc:"True when summaries are available without generation"`
	Reason       string `json:"reason" doc:"Human-readable summary state"`
}

// ExportWarningBody is one non-fatal export warning.
type ExportWarningBody struct {
	Code    string `json:"code" doc:"Stable machine-readable warning code"`
	Message string `json:"message" doc:"Human-readable warning"`
	ADRID   string `json:"adrId,omitempty" required:"false" doc:"ADR the warning relates to, when known"`
}

// ExportPlanCountsBody is the selection summary of a plan.
type ExportPlanCountsBody struct {
	Total    int `json:"total" doc:"Parsed ADRs in the corpus"`
	Selected int `json:"selected" doc:"ADRs in the effective selection"`
	Locked   int `json:"locked" doc:"Selected ADRs referenced by another selected ADR"`
}

// ExportPlanBody is the response of POST /api/export/plan. It may describe an
// empty selection with HTTP 200; starting an export job still rejects it.
type ExportPlanBody struct {
	Items     []ExportPlanItem      `json:"items" doc:"Every parsed ADR with its selection state"`
	Summaries ExportSummaryPlanBody `json:"summaries" doc:"Summary preflight"`
	Warnings  []ExportWarningBody   `json:"warnings" required:"false" doc:"Non-fatal selection and summary warnings"`
	Counts    ExportPlanCountsBody  `json:"counts" doc:"Selection counts"`
}

// PlanExportInput is the request for POST /api/export/plan.
type PlanExportInput struct {
	Body ExportRequest
}

// PlanExportOutput is the response for POST /api/export/plan.
type PlanExportOutput struct {
	Body ExportPlanBody
}

// ExportSiteInput is the request for POST /api/export/site.
type ExportSiteInput struct {
	Body ExportRequest
}

// ExportSiteBody is the accepted-job response of POST /api/export/site.
type ExportSiteBody struct {
	JobID     string `json:"jobId" doc:"Opaque job identifier owned by the authenticated session"`
	StatusURL string `json:"statusUrl" doc:"Absolute path of the job status endpoint"`
}

// ExportSiteOutput is the response for POST /api/export/site.
type ExportSiteOutput struct {
	Body ExportSiteBody
}

// ExportJobInput is the request for the job status, download, print, and
// cancel endpoints.
type ExportJobInput struct {
	JobID string `path:"jobId" doc:"Export job identifier"`
}

// ExportJobProgressBody is the coarse progress of an export job.
type ExportJobProgressBody struct {
	Stage     string `json:"stage" doc:"queued, selection, summaries, rendering, packaging, or complete"`
	Completed int    `json:"completed" doc:"Completed units of the current stage"`
	Total     int    `json:"total" doc:"Total units of the current stage; 0 when unknown"`
	Message   string `json:"message,omitempty" required:"false" doc:"Human-readable progress detail"`
}

// ExportJobErrorBody is the stable failure of an export job.
type ExportJobErrorBody struct {
	Code    string `json:"code" doc:"Stable machine-readable error code"`
	Message string `json:"message" doc:"Human-readable failure detail"`
}

// ExportJobResultBody summarizes a succeeded job.
type ExportJobResultBody struct {
	Format      string `json:"format,omitempty" required:"false" enum:"zip,print" doc:"Artifact format; omitted means zip"`
	Included    int    `json:"included" doc:"ADRs rendered into the site"`
	Files       int    `json:"files" doc:"Generated files"`
	Attachments int    `json:"attachments" doc:"Copied attachments or inlined images"`
	OutputBytes int64  `json:"outputBytes" doc:"Artifact size in bytes"`
	SummaryUsed bool   `json:"summaryUsed" doc:"True when AI summaries were included"`
}

// ExportJobBody is the job status response.
type ExportJobBody struct {
	JobID       string                `json:"jobId" doc:"Export job identifier"`
	State       string                `json:"state" enum:"queued,running,succeeded,failed,canceled" doc:"Job lifecycle state"`
	Progress    ExportJobProgressBody `json:"progress" doc:"Current progress"`
	Warnings    []ExportWarningBody   `json:"warnings" required:"false" doc:"Warnings from selection, summaries, or rendering"`
	Error       *ExportJobErrorBody   `json:"error,omitempty" required:"false" doc:"Stable failure, present when state is failed"`
	CreatedAt   string                `json:"createdAt" doc:"RFC 3339 creation timestamp"`
	UpdatedAt   string                `json:"updatedAt" doc:"RFC 3339 last-change timestamp"`
	ExpiresAt   string                `json:"expiresAt" doc:"RFC 3339 expiry timestamp"`
	DownloadURL string                `json:"downloadUrl,omitempty" required:"false" doc:"Download path when a ZIP job succeeded"`
	PrintURL    string                `json:"printUrl,omitempty" required:"false" doc:"Print view path when a print job succeeded"`
	Result      *ExportJobResultBody  `json:"result,omitempty" required:"false" doc:"Generated artifact summary when the job succeeded"`
}

// GetExportJobOutput is the response for GET /api/export/jobs/{jobId}.
type GetExportJobOutput struct {
	Body ExportJobBody
}

// CancelExportJobBody reports whether an active job was canceled.
type CancelExportJobBody struct {
	Canceled bool `json:"canceled" doc:"True when a queued or running job was canceled"`
}

// CancelExportJobOutput is the response for DELETE /api/export/jobs/{jobId}.
type CancelExportJobOutput struct {
	Body CancelExportJobBody
}
