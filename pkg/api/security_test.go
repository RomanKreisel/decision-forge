package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/health", nil)
	h.ServeHTTP(rr, req)
	for _, hdr := range []string{"X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options", "Content-Security-Policy", "Cache-Control"} {
		if rr.Header().Get(hdr) == "" {
			t.Fatalf("missing header %s", hdr)
		}
	}
}

func TestSecurityHeaders_ScriptPolicyHasNoUnsafeSources(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	csp := rr.Header().Get("Content-Security-Policy")
	for _, directive := range strings.Split(csp, ";") {
		directive = strings.TrimSpace(directive)
		if !strings.HasPrefix(directive, "script-src") {
			continue
		}
		if strings.Contains(directive, "unsafe-eval") {
			t.Errorf("script-src must not allow unsafe-eval: %q", directive)
		}
		if strings.Contains(directive, "unsafe-inline") {
			t.Errorf("script-src must not allow unsafe-inline: %q", directive)
		}
		if !strings.Contains(directive, "'self'") {
			t.Errorf("script-src must allow same-origin scripts: %q", directive)
		}
		return
	}
	t.Fatalf("CSP has no script-src directive: %q", csp)
}

func TestHostAllowlist(t *testing.T) {
	h := HostAllowlist([]string{"127.0.0.1:80"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "evil.example"
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusMisdirectedRequest {
		t.Fatalf("expected 421, got %d", rr.Code)
	}
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.Host = "127.0.0.1:80"
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr2.Code)
	}
}

func TestOriginCheck(t *testing.T) {
	h := OriginCheck([]string{"http://127.0.0.1:80"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	// cross-origin POST rejected
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set("Origin", "http://evil.example")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
	// same-origin POST allowed
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/", nil)
	req2.Header.Set("Origin", "http://127.0.0.1:80")
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr2.Code)
	}
	// cross-site fetch-site rejected
	rr3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("POST", "/", nil)
	req3.Header.Set("Sec-Fetch-Site", "cross-site")
	h.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr3.Code)
	}
	// GET endpoints with paid/write side effects are protected too: a
	// same-site page on another localhost port must not send an authenticated
	// no-cors GET.
	rr4 := httptest.NewRecorder()
	req4 := httptest.NewRequest("GET", "/api/ai/search", nil)
	req4.Header.Set("Sec-Fetch-Site", "same-site")
	h.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for same-site GET, got %d", rr4.Code)
	}
	// Same-origin GET and non-browser requests without fetch metadata are allowed.
	rr5 := httptest.NewRecorder()
	req5 := httptest.NewRequest("GET", "/api/ai/search", nil)
	req5.Header.Set("Sec-Fetch-Site", "same-origin")
	h.ServeHTTP(rr5, req5)
	if rr5.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin GET, got %d", rr5.Code)
	}
	rr6 := httptest.NewRecorder()
	h.ServeHTTP(rr6, httptest.NewRequest("GET", "/api/ai/search", nil))
	if rr6.Code != http.StatusOK {
		t.Fatalf("expected 200 for CLI GET without fetch metadata, got %d", rr6.Code)
	}
}

func TestBootstrapRateLimit(t *testing.T) {
	h := BootstrapRateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	// exhaust burst
	for i := 0; i < 10; i++ {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/auth/bootstrap", nil)
		req.RemoteAddr = "1.2.3.4:1234"
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/auth/bootstrap", nil)
	req.RemoteAddr = "1.2.3.4:9999"
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rr.Code)
	}
}

func TestDocsPageHasNoInlineScript(t *testing.T) {
	rr := httptest.NewRecorder()
	DocsHandler().ServeHTTP(rr, httptest.NewRequest("GET", "/docs", nil))
	body := rr.Body.String()
	for _, chunk := range strings.Split(body, "<script") {
		if !strings.Contains(chunk, "src=") && strings.Contains(chunk, "</script>") {
			t.Fatalf("docs page contains an inline script that script-src 'self' blocks: %q", body)
		}
	}
}
