package api

// MaintenanceScopeStatus is the inventory of one cleanup scope.
type MaintenanceScopeStatus struct {
	Scope string `json:"scope" enum:"cache,orphans,chat-state" doc:"Stable scope name shared by CLI and settings"`
	Count int    `json:"count" doc:"Number of removable files"`
	Bytes int64  `json:"bytes" doc:"Total size in bytes"`
}

// MaintenanceStatusBody is the shared inventory for the CLI and the settings
// dialog. It never changes anything.
type MaintenanceStatusBody struct {
	ADRDir      string                   `json:"adrDir" doc:"ADR directory the inventory refers to"`
	Scopes      []MaintenanceScopeStatus `json:"scopes"`
	Diagnostics []DiagnosticBody         `json:"diagnostics" doc:"Corpus entries that could not be listed"`
}

// MaintenanceStatusInput is the request for the maintenance inventory.
type MaintenanceStatusInput struct{}

// MaintenanceStatusOutput is the response for the maintenance inventory.
type MaintenanceStatusOutput struct {
	Body MaintenanceStatusBody
}

// CleanupInput selects maintenance scopes. An empty scope list is an
// inventory-only no-op.
type CleanupInput struct {
	Body CleanupRequestBody
}

// CleanupRequestBody is the cleanup request payload.
type CleanupRequestBody struct {
	Scopes  []string `json:"scopes" enum:"cache,orphans,chat-state" doc:"Scopes to clean; empty means inventory only"`
	DryRun  bool     `json:"dryRun" doc:"Report what would be deleted without deleting"`
	Confirm bool     `json:"confirm" doc:"Required for a destructive run"`
	Force   bool     `json:"force" required:"false" doc:"Settle pending changes as kept before removing chat state"`
}

// CleanupScopeResult is the outcome for one scope.
type CleanupScopeResult struct {
	Scope   string `json:"scope"`
	Deleted int    `json:"deleted"`
	Bytes   int64  `json:"bytes"`
	Settled int    `json:"settled" required:"false" doc:"Pending changes settled as kept before deletion"`
}

// CleanupResultBody is the cleanup outcome.
type CleanupResultBody struct {
	DryRun  bool                 `json:"dryRun"`
	Results []CleanupScopeResult `json:"results"`
}

// CleanupOutput is the response for the cleanup endpoint.
type CleanupOutput struct {
	Body CleanupResultBody
}

// RecalculateSidecarsInput is the request to start a sidecar update job.
type RecalculateSidecarsInput struct {
	Mode string `query:"mode" required:"false" doc:"Sidecar update mode: all (default) rebuilds every sidecar; missing creates only missing or outdated sidecars"`
}

// RecalculateSidecarsBody is the accepted-job response of a sidecar rebuild.
type RecalculateSidecarsBody struct {
	JobID     string `json:"jobId" doc:"Opaque job identifier owned by the authenticated session"`
	StatusURL string `json:"statusUrl" doc:"Absolute path of the job status endpoint"`
}

// RecalculateSidecarsOutput is the response for the sidecar rebuild start
// endpoint.
type RecalculateSidecarsOutput struct {
	Body RecalculateSidecarsBody
}

// RecalculateSidecarsJobInput is the request for a sidecar rebuild job status.
type RecalculateSidecarsJobInput struct {
	JobID string `path:"jobId" doc:"Sidecar recalculation job identifier"`
}

// SidecarRecalculationProgressBody is the per-ADR progress of a rebuild.
type SidecarRecalculationProgressBody struct {
	Percent   float64 `json:"percent" doc:"Completion percentage from 0 to 100; each ADR contributes an equal share"`
	Completed int     `json:"completed" doc:"ADRs whose embedding and summary sidecars are done"`
	Total     int     `json:"total" doc:"ADRs in the rebuild"`
	Message   string  `json:"message,omitempty" required:"false" doc:"Human-readable progress detail"`
}

// SidecarRecalculationResultBody reports how many sidecars a rebuild wrote.
type SidecarRecalculationResultBody struct {
	Embeddings int `json:"embeddings" doc:"Embedding sidecars written"`
	Summaries  int `json:"summaries" doc:"Summary sidecars written"`
}

// SidecarRecalculationErrorBody is the stable failure of a rebuild job.
type SidecarRecalculationErrorBody struct {
	Code    string `json:"code" doc:"Stable machine-readable error code"`
	Message string `json:"message" doc:"Human-readable failure detail"`
}

// SidecarRecalculationJobBody is the polled state of a rebuild job. Status is
// refreshed after every progress step so the Local data table can show the
// growing cache size while the job runs.
type SidecarRecalculationJobBody struct {
	JobID     string                           `json:"jobId" doc:"Sidecar recalculation job identifier"`
	State     string                           `json:"state" enum:"queued,running,succeeded,failed" doc:"Job lifecycle state"`
	Progress  SidecarRecalculationProgressBody `json:"progress" doc:"Current progress"`
	Status    MaintenanceStatusBody            `json:"status" doc:"Latest local-data inventory"`
	Result    *SidecarRecalculationResultBody  `json:"result,omitempty" required:"false" doc:"Generated sidecar counts when the job succeeded"`
	Error     *SidecarRecalculationErrorBody   `json:"error,omitempty" required:"false" doc:"Stable failure, present when state is failed"`
	CreatedAt string                           `json:"createdAt" doc:"RFC 3339 creation timestamp"`
	UpdatedAt string                           `json:"updatedAt" doc:"RFC 3339 last-change timestamp"`
	ExpiresAt string                           `json:"expiresAt" doc:"RFC 3339 expiry timestamp"`
}

// GetRecalculateSidecarsJobOutput is the response for the job status endpoint.
type GetRecalculateSidecarsJobOutput struct {
	Body SidecarRecalculationJobBody
}
