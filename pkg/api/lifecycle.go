package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookieName   = "df_session"
	bootstrapTokenBytes = 32
	sessionIDBytes      = 32

	bootstrapTokenTTL  = 5 * time.Minute
	sessionIdleTTL     = 12 * time.Hour
	sessionAbsoluteTTL = 24 * time.Hour
)

// LifecycleEvent is broadcast to connected SSE clients.
type LifecycleEvent struct {
	Type  string `json:"type"`
	Count int    `json:"count,omitempty"`
}

// BootstrapConsumedEvent is delivered to CLI consumers when a bootstrap token
// is consumed and a replacement has been issued.
type BootstrapConsumedEvent struct {
	ReplacementToken string
	ActiveSessions   int
}

// sessionRecord tracks an authenticated session together with its creation and
// last-seen timestamps so idle/absolute expiry can be enforced.
type sessionRecord struct {
	createdAt time.Time
	lastSeen  time.Time
}

// SessionManager manages one-time bootstrap tokens, authenticated sessions,
// and lifecycle SSE subscribers for a running web server instance.
type SessionManager struct {
	mu sync.Mutex

	now func() time.Time

	bootstrapTokens map[string]time.Time
	sessions        map[string]sessionRecord
	subscribers     map[chan LifecycleEvent]struct{}

	// lastRejectedLog rate-limits noteRejectedAuth.
	lastRejectedLog time.Time

	bootstrapConsumed chan BootstrapConsumedEvent

	// logf optionally receives lifecycle diagnostics for the operator log.
	// Nil by default; RunWeb installs it so per-session launcher logs show
	// whether SSE subscribers ever connected.
	logf func(format string, args ...any)

	shutdownOnce sync.Once
	shutdownCh   chan struct{}
}

// NewSessionManager creates an empty session manager.
func NewSessionManager() *SessionManager {
	m := &SessionManager{
		now:               time.Now,
		bootstrapTokens:   make(map[string]time.Time),
		sessions:          make(map[string]sessionRecord),
		subscribers:       make(map[chan LifecycleEvent]struct{}),
		bootstrapConsumed: make(chan BootstrapConsumedEvent, 16),
		shutdownCh:        make(chan struct{}),
	}
	return m
}

// SetClock overrides the clock used for expiry checks. Intended for tests.
func (m *SessionManager) SetClock(now func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

// SetLogger installs a diagnostic logger for lifecycle events such as SSE
// subscriber changes. Passing nil disables logging (the default).
func (m *SessionManager) SetLogger(logf func(format string, args ...any)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logf = logf
}

// LogSessionProbe emits one diagnostic line per successful authenticated
// session probe. The SPA's fallback probe runs every 30s when the SSE event
// stream is unavailable, so these lines make its cadence visible in the
// per-session launcher log: probes arriving every ~30s mean the browser tab is
// alive; their absence after a successful bootstrap means the tab's JavaScript
// has gone silent.
func (m *SessionManager) LogSessionProbe() {
	m.mu.Lock()
	logf := m.logf
	subscribers := len(m.subscribers)
	m.mu.Unlock()
	if logf == nil {
		return
	}
	logf("session probe ok (%d SSE subscribers)", subscribers)
}

// BootstrapConsumed returns a channel receiving one event per successful
// bootstrap consumption. The channel is never closed.
func (m *SessionManager) BootstrapConsumed() <-chan BootstrapConsumedEvent {
	return m.bootstrapConsumed
}

// ShutdownSignal returns a channel that is closed when shutdown has started.
func (m *SessionManager) ShutdownSignal() <-chan struct{} {
	return m.shutdownCh
}

func (m *SessionManager) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *SessionManager) pruneLocked() {
	now := m.clock()
	for tok, created := range m.bootstrapTokens {
		if now.Sub(created) > bootstrapTokenTTL {
			delete(m.bootstrapTokens, tok)
		}
	}
	for sid, rec := range m.sessions {
		if now.Sub(rec.lastSeen) > sessionIdleTTL || now.Sub(rec.createdAt) > sessionAbsoluteTTL {
			delete(m.sessions, sid)
		}
	}
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewBootstrapToken creates, stores, and returns a new single-use bootstrap
// token with at least 256 bits of entropy. Previously issued, unconsumed tokens
// are invalidated (rotation) so terminal scrollback cannot accumulate live
// credentials.
func (m *SessionManager) NewBootstrapToken() (string, error) {
	token, err := randomToken(bootstrapTokenBytes)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	m.bootstrapTokens = map[string]time.Time{}
	m.bootstrapTokens[token] = m.clock()
	return token, nil
}

// ConsumeBootstrap atomically invalidates the bootstrap token and, on success,
// creates and returns a new session ID and a replacement bootstrap token.
func (m *SessionManager) ConsumeBootstrap(token string) (string, string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	if token == "" {
		return "", "", false, nil
	}
	if _, ok := m.bootstrapTokens[token]; !ok {
		if logf := m.logf; logf != nil {
			logf("bootstrap token rejected")
		}
		return "", "", false, nil
	}
	delete(m.bootstrapTokens, token)
	sid, err := randomToken(sessionIDBytes)
	if err != nil {
		return "", "", false, err
	}
	replacement, err := randomToken(bootstrapTokenBytes)
	if err != nil {
		return "", "", false, err
	}
	now := m.clock()
	m.sessions[sid] = sessionRecord{createdAt: now, lastSeen: now}
	m.bootstrapTokens[replacement] = now
	count := len(m.sessions)
	// Non-blocking notification decoupled from the request path.
	select {
	case m.bootstrapConsumed <- BootstrapConsumedEvent{ReplacementToken: replacement, ActiveSessions: count}:
	default:
	}
	return sid, replacement, true, nil
}

// SessionCount returns the number of active (non-expired) sessions.
func (m *SessionManager) SessionCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	return len(m.sessions)
}

// HasSession reports whether the session ID is active. Updates lastSeen.
func (m *SessionManager) HasSession(sid string) bool {
	if sid == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	rec, ok := m.sessions[sid]
	if !ok {
		return false
	}
	now := m.clock()
	rec.lastSeen = now
	m.sessions[sid] = rec
	return true
}

// Subscribe registers a lifecycle SSE subscriber and returns its event channel
// and an unsubscribe function. Subscriber channels are owned by the manager and
// are never closed; broadcasts are performed while holding the mutex so a
// snapshot can never outlive the lock.
func (m *SessionManager) Subscribe() (<-chan LifecycleEvent, func()) {
	ch := make(chan LifecycleEvent, 16)
	m.mu.Lock()
	m.subscribers[ch] = struct{}{}
	connected := len(m.subscribers)
	logf := m.logf
	m.mu.Unlock()
	if logf != nil {
		logf("SSE subscriber connected (%d open)", connected)
	}
	return ch, func() {
		m.mu.Lock()
		delete(m.subscribers, ch)
		remaining := len(m.subscribers)
		logf := m.logf
		m.mu.Unlock()
		if logf != nil {
			logf("SSE subscriber disconnected (%d open)", remaining)
		}
	}
}

// SubscriberCount returns the number of currently connected lifecycle SSE
// subscribers, i.e. open UI tabs. Unlike SessionCount it shrinks as soon as a
// tab disconnects, so it is a diagnostic for how many tabs are streaming (the
// server does not shut down based on it).
func (m *SessionManager) SubscriberCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.subscribers)
}

// Broadcast sends an event to all current subscribers without blocking the
// manager on slow consumers.
func (m *SessionManager) Broadcast(event LifecycleEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range m.subscribers {
		select {
		case ch <- event:
		default:
		}
	}
}

// BroadcastSessionCount emits the current session count to subscribers.
func (m *SessionManager) BroadcastSessionCount() {
	m.Broadcast(LifecycleEvent{Type: "session-count", Count: m.SessionCount()})
}

// BroadcastShutdown emits a shutdown event to subscribers and signals shutdown.
func (m *SessionManager) BroadcastShutdown() {
	m.shutdownOnce.Do(func() { close(m.shutdownCh) })
	m.Broadcast(LifecycleEvent{Type: "shutdown"})
}

// SessionCookie builds the authenticated session cookie.
func SessionCookie(sessionID string, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/api",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	}
}

// LegacySessionCookieClear expires the origin-wide df_session cookie used by
// older builds. The current cookie is scoped to /api; a stale Path=/ cookie can
// shadow it in duplicate-cookie parsers.
func LegacySessionCookieClear(secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	}
}

// SessionIDFromRequest extracts the session cookie value.
func SessionIDFromRequest(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// sessionContextKey carries the authenticated session ID from RequireSession to
// handlers that must not re-parse the Cookie header themselves.
type sessionContextKey struct{}

// SessionIDFromContext returns the session ID authenticated by RequireSession.
func SessionIDFromContext(ctx context.Context) string {
	sid, _ := ctx.Value(sessionContextKey{}).(string)
	return sid
}

// validSessionID returns the first df_session cookie that names a live session.
// Browsers can retain a legacy df_session cookie with Path=/ next to the
// current Path=/api cookie; the Cookie header order is not guaranteed to put
// the valid one first, so every candidate is checked.
func (m *SessionManager) validSessionID(r *http.Request) string {
	for _, c := range r.CookiesNamed(sessionCookieName) {
		if m.HasSession(c.Value) {
			return c.Value
		}
	}
	return ""
}

// writeUnauthorized emits a single RFC 9457-shaped 401 body.
func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"title":  "Unauthorized",
		"status": http.StatusUnauthorized,
		"detail": "authentication required",
	})
}

// RequireSession is HTTP middleware enforcing an authenticated session for
// protected API requests.
func (m *SessionManager) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sid := m.validSessionID(r); sid != "" {
			ctx := context.WithValue(r.Context(), sessionContextKey{}, sid)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		m.noteRejectedAuth(r)
		writeUnauthorized(w)
	})
}

// rejectedAuthLogInterval rate-limits the rejected-request diagnostics so a
// chatty unauthenticated client cannot spam the per-session launcher log.
const rejectedAuthLogInterval = 10 * time.Second

// noteRejectedAuth logs one rejected protected request. This is the diagnostic
// for the field-reported failure mode where a browser authenticates once (the
// bootstrap exchange succeeds and consumes the token) but the session cookie
// never arrives on any later request (dropped by the browser or an extension):
// the log then shows repeated rejections after the bootstrap instead of
// silence.
func (m *SessionManager) noteRejectedAuth(r *http.Request) {
	m.mu.Lock()
	logf := m.logf
	if logf == nil {
		m.mu.Unlock()
		return
	}
	now := m.clock()
	if !m.lastRejectedLog.IsZero() && now.Sub(m.lastRejectedLog) < rejectedAuthLogInterval {
		m.mu.Unlock()
		return
	}
	m.lastRejectedLog = now
	m.mu.Unlock()

	reason := "missing"
	if len(r.CookiesNamed(sessionCookieName)) > 0 {
		reason = "invalid"
	}
	logf("rejected %s %s (%s session cookie)", r.Method, r.URL.Path, reason)
}
