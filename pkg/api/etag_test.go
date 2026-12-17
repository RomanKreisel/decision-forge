package api

import (
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

func TestFormatETag(t *testing.T) {
	if got := FormatETag(adr.ETag("abc123")); got != `"abc123"` {
		t.Errorf("FormatETag = %q, want %q", got, `"abc123"`)
	}
}

func TestParseIfMatch(t *testing.T) {
	tests := []struct {
		header string
		want   adr.ETag
	}{
		{`"abc123"`, adr.ETag("abc123")},
		{"  \"abc123\"  ", adr.ETag("abc123")},
		{"abc123", adr.ETag("abc123")},
		{"", adr.ETag("")},
		{`W/"abc123"`, adr.ETag(`W/"abc123"`)},
		{"*", adr.ETag("*")},
	}
	for _, tt := range tests {
		if got := ParseIfMatch(tt.header); got != tt.want {
			t.Errorf("ParseIfMatch(%q) = %q, want %q", tt.header, got, tt.want)
		}
	}
}

func TestETagRoundTrip(t *testing.T) {
	original := adr.ETag("deadbeef")
	if got := ParseIfMatch(FormatETag(original)); got != original {
		t.Errorf("round trip = %q, want %q", got, original)
	}
}
