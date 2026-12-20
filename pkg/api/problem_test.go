package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

func TestWriteProblemUsesRFC9457(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteProblem(rec, http.StatusConflict, "run_active", "a chat run is already active")
	if got := rec.Header().Get("Content-Type"); got != ProblemMediaType {
		t.Fatalf("Content-Type = %q, want %q", got, ProblemMediaType)
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	var body ProblemBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if body.Status != http.StatusConflict || body.Title != "Conflict" || body.Detail != "a chat run is already active" ||
		body.Code != "run_active" || body.Type != ProblemTypePrefix+"run_active" {
		t.Fatalf("problem = %+v", body)
	}
}

func TestProblemErrorCarriesTypeAndStatus(t *testing.T) {
	err := ProblemError(http.StatusNotFound, "attachment/not_found", "missing")
	model, ok := err.(*huma.ErrorModel)
	if !ok {
		t.Fatalf("error type = %T, want *huma.ErrorModel", err)
	}
	if model.Status != http.StatusNotFound || model.Type != ProblemTypePrefix+"attachment/not_found" || model.Detail != "missing" {
		t.Fatalf("problem model = %+v", model)
	}
}

func TestOriginCheckRejectionsAreProblemJSON(t *testing.T) {
	h := OriginCheck([]string{"http://127.0.0.1:80"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/ai/search", nil)
	req.Header.Set("Sec-Fetch-Site", "same-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || rec.Header().Get("Content-Type") != ProblemMediaType {
		t.Fatalf("status/content-type = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
