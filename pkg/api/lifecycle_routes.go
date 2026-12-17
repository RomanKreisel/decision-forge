package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
)

// BootstrapRequest is the JSON body for POST /api/auth/bootstrap.
type BootstrapRequest struct {
	Token string `json:"token" minLength:"1" doc:"Single-use bootstrap token from the URL fragment"`
}

// BootstrapResponse is the response body for a successful bootstrap exchange.
type BootstrapResponse struct {
	OK bool `json:"ok"`
}

// SessionResponse is the body for GET /api/auth/session.
type SessionResponse struct {
	Authenticated bool `json:"authenticated"`
}

// BootstrapHumaInput is the Huma input for the bootstrap endpoint.
type BootstrapHumaInput struct {
	Body BootstrapRequest
}

// BootstrapHumaOutput is the Huma output for the bootstrap endpoint. SetCookie
// is a slice so the response carries both the new Path=/api session cookie and
// the expiry for a legacy Path=/ cookie.
type BootstrapHumaOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      BootstrapResponse
}

// LifecycleEventsInput is the Huma input for the SSE endpoint.
type LifecycleEventsInput struct {
	SessionCookie string `cookie:"df_session" doc:"Session cookie"`
}

// SessionCountPayload is one SSE event carrying the active session count.
type SessionCountPayload struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// ShutdownPayload is the SSE event signaling server shutdown.
type ShutdownPayload struct {
	Type string `json:"type"`
}

// CorpusChangedPayload is the SSE event signaling that the on-disk corpus
// changed outside the app. Clients revalidate every list and detail.
type CorpusChangedPayload struct {
	Type string `json:"type"`
}

func registerLifecycleRoutes(mux *http.ServeMux, humaAPI huma.API, lifecycle *SessionManager, secureCookies bool) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "bootstrap-session",
		Method:      http.MethodPost,
		Path:        "/api/auth/bootstrap",
		Summary:     "Exchange a one-time bootstrap token for a session cookie",
		Tags:        []string{"Auth"},
		Security:    []map[string][]string{},
	}, func(ctx context.Context, input *BootstrapHumaInput) (*BootstrapHumaOutput, error) {
		sid, _, ok, err := lifecycle.ConsumeBootstrap(input.Body.Token)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to create session")
		}
		if !ok {
			return nil, huma.Error401Unauthorized("invalid bootstrap token")
		}
		lifecycle.BroadcastSessionCount()
		return &BootstrapHumaOutput{
			SetCookie: []http.Cookie{
				*SessionCookie(sid, secureCookies),
				*LegacySessionCookieClear(secureCookies),
			},
			Body: BootstrapResponse{OK: true},
		}, nil
	})

	// Session probe: protected, returns 200 only with a valid session cookie.
	huma.Register(humaAPI, huma.Operation{
		OperationID: "get-session",
		Method:      http.MethodGet,
		Path:        "/api/auth/session",
		Summary:     "Report whether the current session cookie is valid",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, input *struct {
		SessionCookie string `cookie:"df_session"`
	}) (*struct {
		Body SessionResponse
	}, error) {
		// RequireSession already authenticated one of the request's df_session
		// cookies and put the winning ID in the context. Do not re-parse the
		// Cookie header here: Huma's map-based parser keeps the last duplicate,
		// which can be a legacy Path=/ cookie that shadows the valid Path=/api
		// cookie.
		if SessionIDFromContext(ctx) == "" {
			return nil, huma.Error401Unauthorized("authentication required")
		}
		// Diagnostic: successful probes are what keep a session alive when
		// the SSE stream is unavailable, so the log should show the SPA
		// fallback probe's cadence. The subscriber count explains which path
		// is keeping the session up.
		lifecycle.LogSessionProbe()
		return &struct {
			Body SessionResponse
		}{Body: SessionResponse{Authenticated: true}}, nil
	})

	// SSE lifecycle stream as a documented Huma operation.
	op := huma.Operation{
		OperationID: "lifecycle-events",
		Method:      http.MethodGet,
		Path:        "/api/events",
		Summary:     "Stream lifecycle events (session count, shutdown)",
		Tags:        []string{"Lifecycle"},
		Middlewares: []func(ctx huma.Context, next func(huma.Context)){
			func(ctx huma.Context, next func(huma.Context)) {
				// Extract the session cookie from the raw Cookie header.
				r := &http.Request{Header: http.Header{}}
				r.Header.Set("Cookie", ctx.Header("Cookie"))
				if lifecycle.validSessionID(r) == "" {
					_ = huma.WriteErr(humaAPI, ctx, http.StatusUnauthorized, "authentication required")
					return
				}
				next(ctx)
			},
		},
	}
	sse.Register(humaAPI, op, map[string]any{
		"session-count":  SessionCountPayload{},
		"shutdown":       ShutdownPayload{},
		"corpus.changed": CorpusChangedPayload{},
	}, func(ctx context.Context, input *LifecycleEventsInput, send sse.Sender) {
		ch, unsubscribe := lifecycle.Subscribe()
		defer unsubscribe()

		_ = send(sse.Message{Data: SessionCountPayload{Type: "session-count", Count: lifecycle.SessionCount()}})

		// No keepalive event: the server no longer shuts down on tab
		// inactivity, so there is nothing to detect. A closed tab ends this
		// handler through its request context, and the deferred unsubscribe
		// removes the subscription.
		for {
			select {
			case <-ctx.Done():
				return
			case <-lifecycle.ShutdownSignal():
				_ = send(sse.Message{Data: ShutdownPayload{Type: "shutdown"}})
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				switch ev.Type {
				case "session-count":
					_ = send(sse.Message{Data: SessionCountPayload{Type: "session-count", Count: ev.Count}})
				case "shutdown":
					_ = send(sse.Message{Data: ShutdownPayload{Type: "shutdown"}})
					return
				case "corpus.changed":
					_ = send(sse.Message{Data: CorpusChangedPayload{Type: "corpus.changed"}})
				}
			}
		}
	})
}
