package agent

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// errCodeFor normalizes provider failures into run.error codes. HTTP 401/403
// must surface as key_rejected so the UI can point at the settings instead of
// reporting a generic provider failure (observed live: a stale keychain entry
// produced opaque "HTTP 401" errors on every chat message).
func TestErrCodeForMapsRejectedKeyStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "401 stream error maps to key_rejected",
			err:  &provider.StreamError{StatusCode: http.StatusUnauthorized, Message: "OpenRouter request failed with HTTP 401"},
			want: ErrCodeKeyRejected,
		},
		{
			name: "403 stream error maps to key_rejected",
			err:  &provider.StreamError{StatusCode: http.StatusForbidden, Message: "OpenRouter request failed with HTTP 403"},
			want: ErrCodeKeyRejected,
		},
		{
			name: "500 stream error stays provider_error",
			err:  &provider.StreamError{StatusCode: http.StatusInternalServerError, Message: "OpenRouter request failed with HTTP 500"},
			want: ErrCodeProviderError,
		},
		{
			name: "stream error without status stays provider_error",
			err:  &provider.StreamError{Message: "decode OpenRouter stream chunk"},
			want: ErrCodeProviderError,
		},
		{
			name: "wrapped 401 stream error maps to key_rejected",
			err:  fmt.Errorf("stream: %w", &provider.StreamError{StatusCode: http.StatusUnauthorized, Message: "HTTP 401"}),
			want: ErrCodeKeyRejected,
		},
		{
			name: "plain error stays provider_error",
			err:  errors.New("OpenRouter request failed with HTTP 401"),
			want: ErrCodeProviderError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errCodeFor(tt.err); got != tt.want {
				t.Fatalf("errCodeFor(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestSummarizeArguments_ChangeSetPrefersTheSummary(t *testing.T) {
	args := `{"changes":[{"operation":"update","reference":"adr://x/y.md","body":"long body"}],"summary":"Add the WAL rationale"}`
	if got, want := summarizeArguments(args), `summary="Add the WAL rationale"`; got != want {
		t.Fatalf("summarizeArguments = %q, want %q", got, want)
	}
}

func TestSummarizeArguments_ChangeSetWithoutSummaryNamesTheFirstTitle(t *testing.T) {
	args := `{"changes":[{"operation":"update","title":"Retitle the decision","body":"nested [map[noise]]"}]}`
	got := summarizeArguments(args)
	if !strings.Contains(got, `first title="Retitle the decision"`) {
		t.Fatalf("summarizeArguments = %q, want the first change title", got)
	}
	if strings.Contains(got, "map[") {
		t.Fatalf("summarizeArguments dumped a nested map: %q", got)
	}
}
