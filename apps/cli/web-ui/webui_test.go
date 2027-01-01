package webui

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func gzipContent(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(content)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func TestSettingsJSON(t *testing.T) {
	settings := Settings{APIBaseURL: "http://localhost:4300"}
	data := SettingsJSON(settings)

	var decoded Settings
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("SettingsJSON returned invalid JSON: %v", err)
	}
	if decoded.APIBaseURL != "http://localhost:4300" {
		t.Errorf("APIBaseURL = %q, want %q", decoded.APIBaseURL, "http://localhost:4300")
	}
}

func TestSettingsHandler(t *testing.T) {
	settings := Settings{APIBaseURL: "http://localhost:9999"}
	handler := SettingsHandler(settings)
	srv := httptest.NewServer(handler)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	// Browsers share one cache partition across the per-session loopback
	// origins, so a cached settings document could poison a later session.
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	var decoded Settings
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.APIBaseURL != "http://localhost:9999" {
		t.Errorf("APIBaseURL = %q, want %q", decoded.APIBaseURL, "http://localhost:9999")
	}
}

func TestCleanRequestPath(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"/", "index.html"},
		{"", "index.html"},
		{"/foo/bar", "foo/bar"},
		{"foo/bar", "foo/bar"},
		{".", "index.html"},
		{"///", "index.html"},
		{"/index.html", "index.html"},
		{"/assets/main.js", "assets/main.js"},
	}

	for _, tt := range tests {
		got := cleanRequestPath(tt.raw)
		if got != tt.want {
			t.Errorf("cleanRequestPath(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestHandler_ServesExistingFile(t *testing.T) {
	handler := Handler()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	// Ask for the uncompressed representation so the client does not hide the
	// length by transparently decompressing a precompressed embedded asset.
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/index.html", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /index.html: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if resp.ContentLength <= 0 {
		t.Errorf("ContentLength = %d, want > 0", resp.ContentLength)
	}
}

func TestHandler_FallbackToIndex(t *testing.T) {
	handler := Handler()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/some/unknown/route", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /some/unknown/route: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200 (SPA fallback)", resp.StatusCode)
	}
	if resp.ContentLength <= 0 {
		t.Errorf("ContentLength = %d, want > 0", resp.ContentLength)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html (SPA fallback must render, not download)", ct)
	}
}

func TestHandler_ServesPrecompressedAssets(t *testing.T) {
	const shell = "<html><script src=\"/main-SM6FXVN3.js\"></script></html>"
	const script = "console.log('compressed')"
	testFS := fstest.MapFS{
		"index.html.gz":       {Data: gzipContent(t, shell)},
		"main-SM6FXVN3.js.gz": {Data: gzipContent(t, script)},
	}
	restore := setEmbeddedFilesForTest(testFS)
	defer restore()
	handler := Handler()

	gzipReq := httptest.NewRequest(http.MethodGet, "/main-SM6FXVN3.js", nil)
	gzipReq.Header.Set("Accept-Encoding", "gzip, deflate, br")
	gzipResp := httptest.NewRecorder()
	handler.ServeHTTP(gzipResp, gzipReq)
	if gzipResp.Code != http.StatusOK {
		t.Fatalf("gzip status = %d, want 200", gzipResp.Code)
	}
	if got := gzipResp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("Content-Encoding = %q, want gzip", got)
	}
	if got := gzipResp.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Errorf("Vary = %q, want Accept-Encoding", got)
	}
	if got := gzipResp.Header().Get("Content-Type"); !strings.Contains(got, "javascript") {
		t.Errorf("Content-Type = %q, want javascript", got)
	}
	if got := gzipResp.Header().Get("Cache-Control"); got != hashedAssetCacheControl {
		t.Errorf("Cache-Control = %q, want %q", got, hashedAssetCacheControl)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gzipResp.Body.Bytes()))
	if err != nil {
		t.Fatalf("response body is not gzip: %v", err)
	}
	decoded, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	_ = zr.Close()
	if string(decoded) != script {
		t.Errorf("decoded body = %q, want %q", string(decoded), script)
	}

	// A client without gzip support gets the uncompressed bytes.
	identityResp := httptest.NewRecorder()
	handler.ServeHTTP(identityResp, httptest.NewRequest(http.MethodGet, "/", nil))
	if identityResp.Code != http.StatusOK {
		t.Fatalf("identity status = %d, want 200", identityResp.Code)
	}
	if got := identityResp.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("identity Content-Encoding = %q, want empty", got)
	}
	if got := identityResp.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Errorf("identity Vary = %q, want Accept-Encoding", got)
	}
	if got := identityResp.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("identity Content-Type = %q, want text/html", got)
	}
	if got := identityResp.Body.String(); got != shell {
		t.Errorf("identity body = %q, want %q", got, shell)
	}

	// q=0 explicitly refuses gzip.
	refuseReq := httptest.NewRequest(http.MethodGet, "/main-SM6FXVN3.js", nil)
	refuseReq.Header.Set("Accept-Encoding", "gzip;q=0")
	refuseResp := httptest.NewRecorder()
	handler.ServeHTTP(refuseResp, refuseReq)
	if got := refuseResp.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("q=0 Content-Encoding = %q, want empty", got)
	}
	if got := refuseResp.Body.String(); got != script {
		t.Errorf("q=0 body = %q, want %q", got, script)
	}

	// Unknown routes fall back to the compressed index.html.
	fallbackResp := httptest.NewRecorder()
	fallbackReq := httptest.NewRequest(http.MethodGet, "/some/route", nil)
	fallbackReq.Header.Set("Accept-Encoding", "gzip")
	handler.ServeHTTP(fallbackResp, fallbackReq)
	if fallbackResp.Code != http.StatusOK {
		t.Fatalf("fallback status = %d, want 200", fallbackResp.Code)
	}
	if got := fallbackResp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("fallback Content-Encoding = %q, want gzip", got)
	}
}

func TestHashedAssetName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"main-SM6FXVN3.js", true},
		{"styles-DGHDFTYP.css", true},
		{"chunk-AB12CD34EF.js", true},
		{"media/icon-16.png", false},
		{"runtime.js", false},
		{"index.html", false},
		{"main-.js", false},
		{"settings.json", false},
	}
	for _, tt := range tests {
		if got := hashedAssetName(tt.name); got != tt.want {
			t.Errorf("hashedAssetName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestHandler_CacheHeaders covers the defect where a new session could boot a
// stale SPA bundle: browsers share one cache partition across the per-session
// loopback origins, so the app shell must be no-store while content-hashed
// assets may be cached forever.
func TestHandler_CacheHeaders(t *testing.T) {
	testFS := fstest.MapFS{
		"index.html":          {Data: []byte("<html>shell</html>")},
		"main-SM6FXVN3.js":    {Data: []byte("console.log('hashed')")},
		"styles-DGHDFTYP.css": {Data: []byte("body{}")},
		"favicon.ico":         {Data: []byte("icon")},
	}
	restore := setEmbeddedFilesForTest(testFS)
	defer restore()

	handler := Handler()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	tests := []struct {
		path string
		want string
	}{
		{"/", "no-store"},
		{"/main-SM6FXVN3.js", "public, max-age=31536000, immutable"},
		{"/styles-DGHDFTYP.css", "public, max-age=31536000, immutable"},
		{"/favicon.ico", "no-store"},
		{"/some/client/route", "no-store"}, // SPA fallback serves index.html
	}
	for _, tt := range tests {
		resp, err := http.Get(srv.URL + tt.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tt.path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if got := resp.Header.Get("Cache-Control"); got != tt.want {
			t.Errorf("GET %s: Cache-Control = %q, want %q", tt.path, got, tt.want)
		}
	}
}
