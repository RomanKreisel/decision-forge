package ops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/licenses"
	"github.com/romankreisel/decision-forge/pkg/version"
)

func TestGetAbout_ReturnsVersionLicenseAndNotices(t *testing.T) {
	repo := adrstore.NewFSAdrRepository(t.TempDir())
	router, _, err := api.NewRouter(NewAPIHandler(repo))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/about", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/about status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var body api.AboutBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Name != "DecisionForge" {
		t.Errorf("Name = %q, want DecisionForge", body.Name)
	}
	if body.Version != version.Version() {
		t.Errorf("Version = %q, want %q", body.Version, version.Version())
	}
	if body.License != "MIT" {
		t.Errorf("License = %q, want MIT", body.License)
	}
	if body.Source != "https://github.com/romankreisel/decision-forge" {
		t.Errorf("Source = %q, want repository URL", body.Source)
	}
	if body.Notices != licenses.Notices() {
		t.Error("Notices differs from the embedded license notices")
	}
}
