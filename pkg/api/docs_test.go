//go:build !dfdebug

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleaseDocsServesMinimalOpenAPIPage(t *testing.T) {
	rr := httptest.NewRecorder()
	DocsHandler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "/api/openapi.json") {
		t.Errorf("docs page does not link the OpenAPI document: %q", body)
	}
	if strings.Contains(body, "swagger-ui") {
		t.Errorf("release docs page unexpectedly references Swagger UI: %q", body)
	}

	handlers := map[string]http.Handler{
		"/swagger-ui-bundle.js": SwaggerBundleHandler(),
		"/swagger-ui.css":       SwaggerCSSHandler(),
		"/swagger-init.js":      SwaggerInitHandler(),
	}
	for name, handler := range handlers {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, name, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404 in release builds", name, rec.Code)
		}
	}
}
