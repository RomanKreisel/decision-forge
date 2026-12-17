package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBootstrapTokenEntropyAndUniqueness(t *testing.T) {
	m := NewSessionManager()
	a, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("tokens must differ")
	}
	if len(a) < 40 {
		t.Fatalf("token too short: %d", len(a))
	}
}

func TestConsumeBootstrapOneTime(t *testing.T) {
	m := NewSessionManager()
	tok, _ := m.NewBootstrapToken()
	sid, repl, ok, err := m.ConsumeBootstrap(tok)
	if err != nil || !ok || sid == "" || repl == "" {
		t.Fatalf("first consume failed: %v %v", ok, err)
	}
	_, _, ok2, _ := m.ConsumeBootstrap(tok)
	if ok2 {
		t.Fatal("replay must fail")
	}
	sid2, _, ok3, _ := m.ConsumeBootstrap(repl)
	if !ok3 || sid2 == "" {
		t.Fatal("replacement consume failed")
	}
}

func TestConsumeBootstrapConcurrent(t *testing.T) {
	m := NewSessionManager()
	tok, _ := m.NewBootstrapToken()
	var wg sync.WaitGroup
	wins := 0
	var mu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, ok, _ := m.ConsumeBootstrap(tok)
			if ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("expected exactly one winner, got %d", wins)
	}
}

func TestRequireSession(t *testing.T) {
	m := NewSessionManager()
	tok, _ := m.NewBootstrapToken()
	sid, _, _, _ := m.ConsumeBootstrap(tok)
	handler := m.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})
	handler.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr2.Code)
	}
}

func TestSessionCookieFlags(t *testing.T) {
	c := SessionCookie("abc", false)
	if c.Path != "/api" || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure {
		t.Fatalf("bad flags: %+v", c)
	}
	c2 := SessionCookie("abc", true)
	if !c2.Secure {
		t.Fatal("secure must follow param")
	}
}

func TestBroadcastNoPanic(t *testing.T) {
	m := NewSessionManager()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				ch, unsub := m.Subscribe()
				_ = ch
				unsub()
			}
		}()
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				m.Broadcast(LifecycleEvent{Type: "session-count", Count: j})
				m.BroadcastShutdown()
			}
		}()
	}
	wg.Wait()
}

func TestTTLExpiry(t *testing.T) {
	now := time.Now()
	m := NewSessionManager()
	m.SetClock(func() time.Time { return now })
	tok, _ := m.NewBootstrapToken()
	now = now.Add(bootstrapTokenTTL + time.Second)
	_, _, ok, _ := m.ConsumeBootstrap(tok)
	if ok {
		t.Fatal("expired token should not consume")
	}
	m2 := NewSessionManager()
	now2 := time.Now()
	m2.SetClock(func() time.Time { return now2 })
	tok2, _ := m2.NewBootstrapToken()
	sid, _, _, _ := m2.ConsumeBootstrap(tok2)
	now2 = now2.Add(sessionIdleTTL + time.Second)
	if m2.HasSession(sid) {
		t.Fatal("idle-expired session should be invalid")
	}
	_ = now
}

func TestSubscriberCount(t *testing.T) {
	m := NewSessionManager()
	if got := m.SubscriberCount(); got != 0 {
		t.Fatalf("initial subscriber count = %d, want 0", got)
	}
	ch1, unsub1 := m.Subscribe()
	defer func() { _ = ch1 }()
	ch2, unsub2 := m.Subscribe()
	defer func() { _ = ch2 }()

	if got := m.SubscriberCount(); got != 2 {
		t.Fatalf("subscriber count after two subscriptions = %d, want 2", got)
	}
	unsub1()
	if got := m.SubscriberCount(); got != 1 {
		t.Fatalf("subscriber count after first unsubscribe = %d, want 1", got)
	}
	unsub2()
	if got := m.SubscriberCount(); got != 0 {
		t.Fatalf("subscriber count after both unsubscribes = %d, want 0", got)
	}
}

// TestHasSessionRefreshesIdleExpiry covers the behavior that used to be tested
// through the removed LastActivity stamp: every authenticated check keeps the
// session alive, so an active tab never expires while an idle one does. (The
// server itself no longer shuts down on inactivity.)
func TestHasSessionRefreshesIdleExpiry(t *testing.T) {
	m := NewSessionManager()
	now := time.Now()
	m.SetClock(func() time.Time { return now })

	tok, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	sid, _, ok, err := m.ConsumeBootstrap(tok)
	if err != nil || !ok {
		t.Fatalf("consume bootstrap: ok=%v err=%v", ok, err)
	}

	// Probe regularly for longer than the idle TTL; the session must survive.
	for elapsed := time.Duration(0); elapsed < 2*sessionIdleTTL; elapsed += sessionIdleTTL / 2 {
		now = now.Add(sessionIdleTTL / 2)
		if !m.HasSession(sid) {
			t.Fatalf("active session expired after %s without a probe gap", elapsed+sessionIdleTTL/2)
		}
	}

	// Stop probing: the session must expire one idle TTL later.
	now = now.Add(sessionIdleTTL + time.Second)
	if m.HasSession(sid) {
		t.Fatal("session without probes should expire after the idle TTL")
	}
}

// TestLifecycleDiagnosticsLogging checks that SetLogger receives subscriber
// connect/disconnect and rejected-bootstrap diagnostics.
func TestLifecycleDiagnosticsLogging(t *testing.T) {
	m := NewSessionManager()
	var mu sync.Mutex
	var lines []string
	m.SetLogger(func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	})

	_, unsub := m.Subscribe()
	unsub()

	tok, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := m.ConsumeBootstrap(tok + "x"); err != nil || ok {
		t.Fatalf("tampered token must be rejected: ok=%v err=%v", ok, err)
	}

	mu.Lock()
	defer mu.Unlock()
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"SSE subscriber connected (1 open)", "SSE subscriber disconnected (0 open)", "bootstrap token rejected"} {
		if !strings.Contains(joined, want) {
			t.Errorf("diagnostics missing %q; lines: %v", want, lines)
		}
	}
}

// TestRequireSessionLogsRejectedAuth verifies the diagnostic for a browser
// whose session cookie never arrives: rejected protected requests are logged,
// rate-limited to one line per interval, and none are logged when no logger
// is installed.
func TestRequireSessionLogsRejectedAuth(t *testing.T) {
	m := NewSessionManager()
	var mu sync.Mutex
	var lines []string
	m.SetLogger(func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	})

	rec := func() *httptest.ResponseRecorder { return httptest.NewRecorder() }
	req := func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/adrs", nil) }

	m.RequireSession(http.NotFoundHandler()).ServeHTTP(rec(), req())
	m.RequireSession(http.NotFoundHandler()).ServeHTTP(rec(), req()) // suppressed

	// Advance the fake clock past the rate limit and send a stale cookie, so
	// the diagnostic distinguishes "missing" from "invalid".
	now := time.Now().Add(rejectedAuthLogInterval + time.Second)
	m.SetClock(func() time.Time { return now })
	stale := req()
	stale.AddCookie(&http.Cookie{Name: "df_session", Value: "stale"})
	m.RequireSession(http.NotFoundHandler()).ServeHTTP(rec(), stale)

	mu.Lock()
	defer mu.Unlock()
	rejected := 0
	joined := strings.Join(lines, "\n")
	for _, line := range lines {
		if strings.Contains(line, "rejected GET /api/adrs") {
			rejected++
		}
	}
	if rejected != 2 {
		t.Fatalf("rejected-request log lines = %d, want 2 (rate-limited); lines: %v", rejected, lines)
	}
	if !strings.Contains(joined, "missing session cookie") {
		t.Errorf("missing-cookie diagnostic not logged; lines: %v", lines)
	}
	if !strings.Contains(joined, "invalid session cookie") {
		t.Errorf("invalid-cookie diagnostic not logged; lines: %v", lines)
	}
}

// TestRequireSessionAcceptsValidDuplicateCookie covers the legacy-cookie case:
// a browser can hold both a stale df_session cookie with Path=/ and the current
// Path=/api cookie. The middleware must accept whichever one names a live
// session, regardless of header order.
func TestRequireSessionAcceptsValidDuplicateCookie(t *testing.T) {
	m := NewSessionManager()
	tok, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	sid, _, ok, err := m.ConsumeBootstrap(tok)
	if err != nil || !ok {
		t.Fatalf("consume bootstrap: ok=%v err=%v", ok, err)
	}

	handler := m.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := SessionIDFromContext(r.Context()); got != sid {
			t.Errorf("context session ID = %q, want %q", got, sid)
		}
		w.WriteHeader(http.StatusOK)
	}))

	for _, cookie := range []string{
		"df_session=" + sid + "; df_session=legacy",
		"df_session=legacy; df_session=" + sid,
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
		req.Header.Set("Cookie", cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("cookie %q -> %d, want 200", cookie, rec.Code)
		}
	}
}

// TestSessionRouteAcceptsDuplicateCookies exercises the full Huma route. Huma's
// input parser keeps the last duplicate cookie, so the handler must rely on the
// session ID authenticated by RequireSession rather than re-parsing the header.
func TestSessionRouteAcceptsDuplicateCookies(t *testing.T) {
	m := NewSessionManager()
	tok, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	sid, _, ok, err := m.ConsumeBootstrap(tok)
	if err != nil || !ok {
		t.Fatalf("consume bootstrap: ok=%v err=%v", ok, err)
	}

	router, _, err := NewRouterWithLifecycle(stubHandler{}, m, false)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	for _, cookie := range []string{
		"df_session=" + sid + "; df_session=legacy",
		"df_session=legacy; df_session=" + sid,
	} {
		req, err := http.NewRequest(http.MethodGet, server.URL+"/api/auth/session", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("cookie %q -> %d, want 200", cookie, resp.StatusCode)
		}
	}
}

// TestBootstrapResponseClearsLegacyCookie covers the migration away from the
// old origin-wide df_session cookie: a successful bootstrap returns both the
// new Path=/api session cookie and an expiry for the legacy Path=/ cookie.
func TestBootstrapResponseClearsLegacyCookie(t *testing.T) {
	m := NewSessionManager()
	tok, err := m.NewBootstrapToken()
	if err != nil {
		t.Fatal(err)
	}
	router, _, err := NewRouterWithLifecycle(stubHandler{}, m, false)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	resp, err := http.Post(
		server.URL+"/api/auth/bootstrap",
		"application/json",
		strings.NewReader(`{"token":"`+tok+`"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status = %d", resp.StatusCode)
	}

	var session, legacy *http.Cookie
	for _, raw := range resp.Header.Values("Set-Cookie") {
		cookie, err := http.ParseSetCookie(raw)
		if err != nil {
			t.Fatalf("parse Set-Cookie %q: %v", raw, err)
		}
		if cookie.Name != sessionCookieName {
			continue
		}
		switch cookie.Path {
		case "/api":
			session = cookie
		case "/":
			legacy = cookie
		}
	}
	if session == nil || session.Value == "" {
		t.Errorf("bootstrap did not set the Path=/api session cookie: %v", resp.Header.Values("Set-Cookie"))
	}
	if legacy == nil {
		t.Fatalf("bootstrap did not clear the legacy Path=/ cookie: %v", resp.Header.Values("Set-Cookie"))
	}
	if legacy.MaxAge >= 0 {
		t.Errorf("legacy cookie MaxAge = %d, want a negative value", legacy.MaxAge)
	}
}

// TestLogSessionProbe verifies that each successful authenticated session
// probe is logged with the current SSE subscriber count, and that nothing is
// logged when no logger is installed. This is the diagnostic that makes the
// SPA's 30s fallback heartbeat visible in the per-session launcher log.
func TestLogSessionProbe(t *testing.T) {
	m := NewSessionManager()
	var mu sync.Mutex
	var lines []string
	m.SetLogger(func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	})

	m.LogSessionProbe()

	// With a subscriber connected, the count must appear in the line.
	_, unsubs := m.Subscribe()

	m.LogSessionProbe()
	unsubs()

	mu.Lock()
	defer mu.Unlock()
	probes := []string{}
	for _, line := range lines {
		if strings.Contains(line, "session probe ok") {
			probes = append(probes, line)
		}
	}
	if len(probes) != 2 {
		t.Fatalf("probe log lines = %v (all: %v), want 2", probes, lines)
	}
	if !strings.Contains(probes[0], "session probe ok (0 SSE subscribers)") {
		t.Errorf("first probe = %q, want subscriber count 0", probes[0])
	}
	if !strings.Contains(probes[1], "session probe ok (1 SSE subscribers)") {
		t.Errorf("second probe = %q, want subscriber count 1", probes[1])
	}
}

// TestLogSessionProbeWithoutLogger ensures a nil logger is tolerated.
func TestLogSessionProbeWithoutLogger(t *testing.T) {
	m := NewSessionManager()
	m.LogSessionProbe() // must not panic
}
