package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// openAPISpec returns the generated document from the actual router
// definition, independent of whether `dist/openapi.json` was generated on disk.
// Contract tests therefore run in every `go test` invocation instead of
// silently skipping on a fresh checkout.
func openAPISpec(t *testing.T) []byte {
	t.Helper()
	_, spec, err := NewRouterWithLifecycle(stubHandler{}, NewSessionManager(), false)
	if err != nil {
		t.Fatalf("build OpenAPI spec: %v", err)
	}
	return spec
}

func TestOpenAPIContractIncludesLifecycleEndpoints(t *testing.T) {
	var doc struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(openAPISpec(t), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Paths == nil {
		t.Fatal("generated spec has no paths")
	}
	for _, p := range []string{
		"/api/auth/bootstrap", "/api/auth/session", "/api/events",
		"/api/ai/chat", "/api/adrs", "/api/config", "/api/export/site",
	} {
		if _, ok := doc.Paths[p]; !ok {
			t.Fatalf("missing path in openapi.json: %s", p)
		}
	}
	if !strings.Contains(string(openAPISpec(t)), "cookieAuth") {
		t.Fatal("missing cookieAuth security scheme")
	}
}

// openAPIDoc is the subset of the generated spec the contract tests read.
type openAPIDoc struct {
	Paths map[string]map[string]openAPIOperation `json:"paths"`
}

type openAPIOperation struct {
	Parameters []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
	Responses map[string]any `json:"responses"`
}

func loadOpenAPISpec(t *testing.T) openAPIDoc {
	t.Helper()
	var doc openAPIDoc
	if err := json.Unmarshal(openAPISpec(t), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func operationAt(t *testing.T, doc openAPIDoc, method, path string) openAPIOperation {
	t.Helper()
	operations, ok := doc.Paths[path]
	if !ok {
		t.Fatalf("missing path in openapi.json: %s", path)
	}
	op, ok := operations[strings.ToLower(method)]
	if !ok {
		t.Fatalf("missing operation %s %s", method, path)
	}
	return op
}

func hasIfMatchHeader(op openAPIOperation) bool {
	for _, parameter := range op.Parameters {
		if strings.EqualFold(parameter.Name, "If-Match") && parameter.In == "header" {
			return true
		}
	}
	return false
}

// TestOpenAPIContractIncludesPrintExport asserts the print format and endpoint
// are published contract, not only handler behavior.
func TestOpenAPIContractIncludesPrintExport(t *testing.T) {
	doc := loadOpenAPISpec(t)
	op := operationAt(t, doc, http.MethodGet, "/api/export/jobs/{jobId}/print")
	for _, code := range []string{"404", "409", "410"} {
		if _, ok := op.Responses[code]; !ok {
			t.Errorf("GET print export does not document status %s", code)
		}
	}
	raw := string(openAPISpec(t))
	if !strings.Contains(raw, "print-export-job") {
		t.Error("missing print-export-job operation id")
	}
	if !strings.Contains(raw, "one merged print-ready HTML document") {
		t.Error("ExportRequest.format is not documented")
	}
}

// TestOpenAPIContractDocumentsChatStreamingSurface pins the raw SSE route in
// the published contract, including its JSON fallback and event schema.
func TestOpenAPIContractDocumentsChatStreamingSurface(t *testing.T) {
	doc := loadOpenAPISpec(t)
	op := operationAt(t, doc, http.MethodPost, "/api/ai/chat")
	for _, code := range []string{"200", "400", "409", "503"} {
		if _, ok := op.Responses[code]; !ok {
			t.Errorf("POST /api/ai/chat does not document status %s", code)
		}
	}
	raw := string(openAPISpec(t))
	for _, needle := range []string{"chat", "ChatBody", "ChatEventBody", "text/event-stream"} {
		if !strings.Contains(raw, needle) {
			t.Errorf("POST /api/ai/chat spec missing %q", needle)
		}
	}
}

// TestOpenAPIContractDocumentsWriteTaxonomy asserts the single error taxonomy
// (412, 428, 409, 503, 400) and the If-Match header are part of the published
// contract, not only of the handler code.
func TestOpenAPIContractDocumentsWriteTaxonomy(t *testing.T) {
	doc := loadOpenAPISpec(t)

	cases := []struct {
		method  string
		path    string
		codes   []string
		ifMatch bool
	}{
		{"PUT", "/api/adrs/{adrUuid}", []string{"400", "409", "412", "428", "503"}, true},
		{"DELETE", "/api/adrs/{adrUuid}", []string{"409", "412", "428", "503"}, true},
		{"POST", "/api/adrs", []string{"400", "409", "503"}, false},
		{"PUT", "/api/config", []string{"400", "409", "412", "428", "503"}, true},
		{"PUT", "/api/adr-template", []string{"400", "412", "428", "503"}, true},
		{"POST", "/api/maintenance/cleanup", []string{"400", "409", "503"}, false},
	}

	for _, tc := range cases {
		op := operationAt(t, doc, tc.method, tc.path)
		for _, code := range tc.codes {
			if _, ok := op.Responses[code]; !ok {
				t.Errorf("%s %s does not document status %s", tc.method, tc.path, code)
			}
		}
		if tc.ifMatch && !hasIfMatchHeader(op) {
			t.Errorf("%s %s does not document the If-Match header", tc.method, tc.path)
		}
	}
}
