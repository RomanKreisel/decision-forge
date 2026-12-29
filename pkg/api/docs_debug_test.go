//go:build dfdebug

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDebugDocsServesSwaggerUI(t *testing.T) {
	rr := httptest.NewRecorder()
	DocsHandler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if body := rr.Body.String(); !strings.Contains(body, "swagger-ui") {
		t.Errorf("debug docs page does not load Swagger UI: %q", body)
	}

	assets := map[string]struct {
		handler http.Handler
		want    string
	}{
		"/swagger-ui-bundle.js": {SwaggerBundleHandler(), "SwaggerUIBundle"},
		"/swagger-ui.css":       {SwaggerCSSHandler(), "swagger-ui"},
		"/swagger-init.js":      {SwaggerInitHandler(), "SwaggerUIBundle"},
	}
	for name, asset := range assets {
		rec := httptest.NewRecorder()
		asset.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, name, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200", name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), asset.want) {
			t.Errorf("%s body does not contain %q", name, asset.want)
		}
	}
}
