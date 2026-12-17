package api

// LintFindingBody is one corpus finding with its fix classification.
type LintFindingBody struct {
	Line               int    `json:"line" doc:"Line number in the ADR (0 when unknown)"`
	Severity           string `json:"severity" enum:"error,warning" doc:"Severity of the finding"`
	Code               string `json:"code" doc:"Stable machine-readable rule code"`
	Field              string `json:"field" doc:"Frontmatter field or body the finding relates to"`
	Target             string `json:"target" doc:"Rule-specific locator"`
	Message            string `json:"message" doc:"Human-readable description"`
	AutoFixable        bool   `json:"autoFixable" doc:"Whether the corpus fixer repairs this finding"`
	FixKind            string `json:"fixKind" required:"false" doc:"Fixer action: rename-title, reference, superseded-by, body-link"`
	Action             string `json:"action,omitempty" doc:"Optional UI action; currently delete-attachment"`
	AttachmentOwner    string `json:"attachmentOwner,omitempty" doc:"Owning ADR UUID for an attachment finding"`
	AttachmentFilename string `json:"attachmentFilename,omitempty" doc:"Stored filename for an attachment finding"`
}

// LintFileBody groups the findings for one ADR file.
type LintFileBody struct {
	Path     string            `json:"path" doc:"Filename relative to the ADR directory"`
	AdrUUID  string            `json:"adrUuid" required:"false" doc:"ADR UUID"`
	Findings []LintFindingBody `json:"findings" doc:"Findings for this file"`
}

// LintReportBody is the corpus lint report.
type LintReportBody struct {
	Files          []LintFileBody   `json:"files" doc:"Files with at least one finding"`
	Diagnostics    []DiagnosticBody `json:"diagnostics" doc:"Unreadable corpus entries"`
	ErrorCount     int              `json:"errorCount" doc:"Number of error findings"`
	WarningCount   int              `json:"warningCount" doc:"Number of warning findings"`
	FixableCount   int              `json:"fixableCount" doc:"Number of findings the fixer can repair"`
	CorpusRevision int64            `json:"corpusRevision" doc:"Corpus generation this report describes"`
}

// LintAdrsInput requests the corpus lint report (no parameters).
type LintAdrsInput struct{}

// LintAdrsOutput is the response of GET /api/adr/lint.
type LintAdrsOutput struct {
	Body LintReportBody
}

// RenamedFileBody is one fixer rename.
type RenamedFileBody struct {
	UUID string `json:"uuid" doc:"ADR UUID"`
	From string `json:"from" doc:"Old filename"`
	To   string `json:"to" doc:"New filename"`
}

// FixLintInput requests a corpus fix (no parameters).
type FixLintInput struct{}

// FixLintBody is the post-fix report.
type FixLintBody struct {
	Renamed             []RenamedFileBody `json:"renamed" doc:"Files the fixer renamed"`
	ReferencesRewritten []string          `json:"referencesRewritten" doc:"Files whose references were rewritten"`
	Remaining           []LintFileBody    `json:"remaining" doc:"Findings that remain"`
	ErrorCount          int               `json:"errorCount" doc:"Remaining error findings"`
	WarningCount        int               `json:"warningCount" doc:"Remaining warning findings"`
	CorpusRevision      int64             `json:"corpusRevision" doc:"Corpus generation after the fix"`
}

// FixLintOutput is the response of POST /api/adr/lint/fix.
type FixLintOutput struct {
	Body FixLintBody
}
