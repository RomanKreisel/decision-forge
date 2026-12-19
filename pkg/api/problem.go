package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// ProblemMediaType is the RFC 9457 media type used by every API error response.
const ProblemMediaType = "application/problem+json"

// ProblemTypePrefix namespaces stable decision-forge problem type URIs.
const ProblemTypePrefix = "urn:decision-forge:problem:"

// ProblemBody is the RFC 9457 problem document returned by raw handlers and
// middleware (Huma handlers return the same standard fields through ErrorModel).
// Code is a small extension for clients that switch on a stable machine code.
type ProblemBody struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	Code   string `json:"code,omitempty"`
}

// ProblemTypeURI maps a stable code to its problem type URI. Absolute URIs are
// already valid problem types and are returned unchanged.
func ProblemTypeURI(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "about:blank"
	}
	if strings.Contains(code, ":") {
		return code
	}
	return ProblemTypePrefix + code
}

// ProblemError builds a Huma error with the RFC 9457 standard fields and a
// stable type URI. It is the single constructor used by API error mappers.
func ProblemError(status int, code, detail string) error {
	base := huma.NewError(status, detail)
	model, ok := base.(*huma.ErrorModel)
	if !ok {
		return base
	}
	model.Status = status
	model.Title = http.StatusText(status)
	model.Detail = detail
	model.Type = ProblemTypeURI(code)
	return model
}

// ErrorWithProblemType attaches a problem type URI to an existing Huma error
// while preserving its status, detail and validation entries.
func ErrorWithProblemType(err error, code string) error {
	if err == nil {
		return nil
	}
	if model, ok := err.(*huma.ErrorModel); ok {
		model.Type = ProblemTypeURI(code)
	}
	return err
}

// WriteProblem writes one RFC 9457 problem document for raw/middleware
// responses that bypass Huma routing.
func WriteProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", ProblemMediaType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ProblemBody{
		Type:   ProblemTypeURI(code),
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   strings.TrimSpace(code),
	})
}
