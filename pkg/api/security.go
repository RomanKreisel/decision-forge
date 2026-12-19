package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SecurityHeaders wraps next, adding browser security headers to every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; font-src 'self' data:")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// HostAllowlist returns middleware that rejects requests whose Host header is
// not in the allowed set with 421 Misdirected Request.
func HostAllowlist(allowed []string, next http.Handler) http.Handler {
	set := make(map[string]struct{}, len(allowed))
	for _, h := range allowed {
		set[strings.ToLower(h)] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := set[strings.ToLower(r.Host)]; !ok {
			WriteProblem(w, http.StatusMisdirectedRequest, "host_not_allowed", "misdirected request")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// OriginCheck returns middleware enforcing Origin/Sec-Fetch-Site on
// state-changing requests.
func OriginCheck(allowedOrigins []string, next http.Handler) http.Handler {
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		originSet[strings.TrimRight(o, "/")] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check Origin on every method, including GET: some GET endpoints have
		// paid or mutating side effects (semantic search, preview, config
		// cleanup). A same-site page on another localhost port can otherwise
		// issue an authenticated no-cors GET. Requests without browser origin
		// metadata (CLI/tests) stay allowed.
		if origin := r.Header.Get("Origin"); origin != "" {
			if _, ok := originSet[strings.TrimRight(origin, "/")]; !ok {
				WriteProblem(w, http.StatusForbidden, "origin_forbidden", "forbidden")
				return
			}
		} else if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
			WriteProblem(w, http.StatusForbidden, "origin_forbidden", "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// bootstrapRateLimiter is a simple per-IP token bucket for bootstrap attempts.
type bootstrapRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    time.Duration
	burst   int
}

type bucket struct {
	tokens int
	last   time.Time
}

func newBootstrapRateLimiter() *bootstrapRateLimiter {
	return &bootstrapRateLimiter{buckets: make(map[string]*bucket), rate: time.Second, burst: 10}
}

func (l *bootstrapRateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	// refill
	elapsed := now.Sub(b.last)
	add := int(elapsed / l.rate)
	if add > 0 {
		b.tokens += add
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	if b.tokens <= 0 {
		return false
	}
	b.tokens--
	return true
}

// BootstrapRateLimit wraps next, rate-limiting POST /api/auth/bootstrap per
// remote address.
func BootstrapRateLimit(next http.Handler) http.Handler {
	limiter := newBootstrapRateLimiter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/auth/bootstrap" {
			key := r.RemoteAddr
			if host, _, err := net.SplitHostPort(key); err == nil {
				key = host
			}
			if !limiter.allow(key) {
				w.Header().Set("Retry-After", "1")
				WriteProblem(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
