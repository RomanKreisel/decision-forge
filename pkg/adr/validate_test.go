package adr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeValidADR(dir, slug, id, title, status, date string) *ADR {
	content := "---\nid: \"" + id + "\"\nstatus: \"" + status + "\"\nsupersededBy: \"\"\ndate: " + date + "\ndecision-makers:\n  - name: \"Roman Kreisel\"\n    email: \"mail@romankreisel.de\"\n\n---\n\n# " + title + "\n\n## Context\n\nBody.\n"
	path := filepath.Join(dir, slug+"_"+id+".md")
	os.WriteFile(path, []byte(content), 0644)
	data, _ := os.ReadFile(path)
	adr, _ := ParseBytes(data)
	return adr
}

func TestValidate_ValidADR(t *testing.T) {
	dir := t.TempDir()
	adr := makeValidADR(dir, "valid-adr", "11111111-1111-4111-8111-111111111111", "Valid ADR", "accepted", "2026-06-01")

	findings := Validate(adr)
	if len(findings) != 0 {
		for _, f := range findings {
			t.Errorf("unexpected finding: %s: %s", f.Severity, f.Message)
		}
	}
}

func TestValidate_AllRealADRsFromSetupOrgDir(t *testing.T) {
	dir := setupOrgDir(t)

	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || strings.EqualFold(entry.Name(), "README.md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		adr, err := ParseBytes(data)
		if err != nil {
			continue
		}
		findings := Validate(adr)
		if len(findings) != 0 {
			for _, f := range findings {
				t.Errorf("%s: unexpected finding: %s: %s", entry.Name(), f.Severity, f.Message)
			}
		}
	}
}

func TestValidate_MissingRequiredFields(t *testing.T) {
	content := []byte("---\n---\n\nBody.\n")

	adr, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	findings := Validate(adr)
	if len(findings) == 0 {
		t.Fatal("expected findings for empty frontmatter")
	}

	hasIDFinding := false
	hasTitleFinding := false
	hasStatusFinding := false
	hasDateFinding := false
	hasDecisionMakersFinding := false
	for _, f := range findings {
		if strings.Contains(f.Message, "id is required") {
			hasIDFinding = true
		}
		if strings.Contains(f.Message, "title is required") {
			hasTitleFinding = true
		}
		if strings.Contains(f.Message, "status is required") {
			hasStatusFinding = true
		}
		if strings.Contains(f.Message, "date is required") {
			hasDateFinding = true
		}
		if strings.Contains(f.Message, "decision-maker") {
			hasDecisionMakersFinding = true
		}
	}
	if !hasIDFinding {
		t.Error("missing 'id is required' finding")
	}
	if !hasTitleFinding {
		t.Error("missing 'title is required' finding")
	}
	if !hasStatusFinding {
		t.Error("missing 'status is required' finding")
	}
	if !hasDateFinding {
		t.Error("missing 'date is required' finding")
	}
	if !hasDecisionMakersFinding {
		t.Error("missing decision-maker finding")
	}
}

func TestValidate_InvalidStatus(t *testing.T) {
	dir := t.TempDir()
	adr := makeValidADR(dir, "bad-status", "22222222-2222-4222-8222-222222222222", "Bad Status", "draft", "2026-06-01")

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "invalid status") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'invalid status' finding")
	}
}

func TestValidate_InvalidUUID(t *testing.T) {
	content := []byte("---\nid: \"not-a-uuid\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Bad UUID\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "invalid UUID") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'invalid UUID' finding")
	}
}

func TestValidate_UUIDv3NotAccepted(t *testing.T) {
	content := []byte("---\nid: \"11111111-1111-3111-8111-111111111111\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# UUID v3\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "not UUID v4") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'not UUID v4' finding for v3 UUID")
	}
}

func TestValidate_DoesNotCheckFilename(t *testing.T) {
	adr := &ADR{
		Frontmatter: Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "accepted",
			Date:   "2026-06-01",
			DecisionMakers: []RoleMember{
				{Name: "Test", Email: "test@test.com"},
			},
		},
		Title: "Some Title",
	}

	findings := Validate(adr)
	for _, f := range findings {
		if strings.Contains(f.Message, "filename") {
			t.Errorf("Validate should not check filename, but got: %s", f.Message)
		}
	}
}

func TestValidate_FutureDate(t *testing.T) {
	dir := t.TempDir()
	adr := makeValidADR(dir, "future-adr", "33333333-3333-4333-8333-333333333333", "Future ADR", "accepted", "2999-01-01")

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "future") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'date in the future' finding")
	}
}

func TestIsFutureDate_UsesLocalCalendarDate(t *testing.T) {
	// 2026-11-09 00:30 in CET is still 2026-11-08 in UTC. The local date is
	// what the user sees and what the SPA seeds into a new ADR.
	now := time.Date(2026, time.November, 9, 0, 30, 0, 0, time.FixedZone("CET", 60*60))
	tests := []struct {
		name string
		date string
		want bool
	}{
		{name: "yesterday", date: "2026-11-08", want: false},
		{name: "today", date: "2026-11-09", want: false},
		{name: "tomorrow", date: "2026-11-10", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isFutureDate(tt.date, now); got != tt.want {
				t.Errorf("isFutureDate(%q, %v) = %v, want %v", tt.date, now, got, tt.want)
			}
		})
	}
}

func TestValidate_InvalidEmail(t *testing.T) {
	content := []byte("---\nid: \"44444444-4444-4444-8444-444444444444\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"notanemail\"\n\n---\n\n# Bad Email\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "invalid email") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'invalid email' finding")
	}
}

func TestValidate_DecisionMakersRequired(t *testing.T) {
	content := []byte("---\nid: \"55555555-5555-4555-8555-555555555555\"\nstatus: \"accepted\"\ndate: 2026-06-01\nconsulted:\n  - name: \"Test\"\n    email: \"test@test.com\"\n---\n\n# No Decision Makers\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if f.Code == "decisionMakersRequired" {
			found = true
		}
	}
	if !found {
		t.Error("expected decisionMakersRequired finding")
	}
}

func TestValidate_OptionalDecisionMakerStance(t *testing.T) {
	content := []byte("---\nid: \"55555555-5555-4555-8555-555555555555\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Ada\"\n    email: \"ada@example.com\"\n    stance: agree\nconsulted:\n  - name: \"Grace\"\n    email: \"grace@example.com\"\n---\n\n# Optional Stance\n\nBody.\n")
	adr, _ := ParseBytes(content)

	for _, f := range Validate(adr) {
		if f.Code == "roleStanceInvalid" || f.Code == "roleStanceNotAllowed" {
			t.Errorf("unexpected stance finding: %+v", f)
		}
	}
}

func TestValidate_StanceOnlyAllowedForDecisionMakers(t *testing.T) {
	content := []byte("---\nid: \"55555555-5555-4555-8555-555555555555\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Ada\"\n    email: \"ada@example.com\"\n    stance: unsure\nconsulted:\n  - name: \"Grace\"\n    email: \"grace@example.com\"\n    stance: agree\n---\n\n# Invalid Stance\n\nBody.\n")
	adr, _ := ParseBytes(content)

	codes := map[string]bool{}
	for _, f := range Validate(adr) {
		codes[f.Code] = true
	}
	if !codes["roleStanceInvalid"] {
		t.Error("expected roleStanceInvalid for the decision-maker")
	}
	if !codes["roleStanceNotAllowed"] {
		t.Error("expected roleStanceNotAllowed for the consulted person")
	}
}

func TestValidate_PlaceholderRoleMembers(t *testing.T) {
	content := []byte("---\nid: \"55555555-5555-4555-8555-555555555555\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"<Full Name>\"\n    email: \"<email@example.com>\"\n---\n\n# Unfilled Template\n\nBody.\n")
	adr, _ := ParseBytes(content)

	codes := map[string]bool{}
	for _, f := range Validate(adr) {
		codes[f.Code] = true
	}
	if !codes["roleMemberNamePlaceholder"] {
		t.Error("expected roleMemberNamePlaceholder finding")
	}
	if !codes["roleMemberEmailPlaceholder"] {
		t.Error("expected roleMemberEmailPlaceholder finding")
	}
}

func TestValidate_SupersededWithoutSupersededBy(t *testing.T) {
	content := []byte("---\nid: \"66666666-6666-4666-8666-666666666666\"\nstatus: \"superseded\"\nsupersededBy: \"\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Superseded ADR\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "supersededBy is required") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'supersededBy is required' finding")
	}
}

func TestValidate_SupersededWithSupersededBy(t *testing.T) {
	content := []byte("---\nid: \"77777777-7777-4777-8777-777777777777\"\nstatus: \"superseded\"\nsupersededBy: \"new-adr_88888888-8888-4888-8888-888888888888.md\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Superseded ADR\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	for _, f := range findings {
		if strings.Contains(f.Message, "supersededBy") {
			t.Errorf("unexpected supersededBy finding: %s", f.Message)
		}
	}
}

func TestValidate_NonSupersededWithSupersededBy(t *testing.T) {
	content := []byte("---\nid: \"88888888-8888-4888-8888-888888888888\"\nstatus: \"accepted\"\nsupersededBy: \"some-other_99999999-9999-4999-8999-999999999999.md\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Bad SupersededBy\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if strings.Contains(f.Message, "supersededBy must be empty") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'supersededBy must be empty' finding")
	}
}

func TestValidate_LenientSupersededByAbsence(t *testing.T) {
	content := []byte("---\nid: \"99999999-9999-4999-8999-999999999999\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# No SupersededBy Field\n\nBody.\n")
	adr, _ := ParseBytes(content)

	findings := Validate(adr)
	for _, f := range findings {
		if strings.Contains(f.Message, "supersededBy") {
			t.Errorf("unexpected supersededBy finding for absent field: %s", f.Message)
		}
	}
}

func TestValidate_SupersededByFormat(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "filename form", value: "new-adr_88888888-8888-4888-8888-888888888888.md", valid: true},
		{name: "api form on disk", value: "adr://88888888-8888-4888-8888-888888888888/new-adr.md", valid: false},
		{name: "bare uuid", value: "88888888-8888-4888-8888-888888888888", valid: false},
		{name: "missing slug", value: "adr://88888888-8888-4888-8888-888888888888/", valid: false},
		{name: "uppercase slug", value: "adr://88888888-8888-4888-8888-888888888888/New-ADR.md", valid: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := []byte("---\nid: \"77777777-7777-4777-8777-777777777777\"\nstatus: \"superseded\"\nsupersededBy: \"" + tt.value + "\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Superseded ADR\n\nBody.\n")
			a, err := ParseBytes(content)
			if err != nil {
				t.Fatalf("ParseBytes: %v", err)
			}

			var formatFinding *Finding
			for _, f := range Validate(a) {
				if f.Code == "supersededByFormat" {
					found := f
					formatFinding = &found
				}
			}
			if tt.valid && formatFinding != nil {
				t.Errorf("unexpected format finding for %q: %s", tt.value, formatFinding.Message)
			}
			if !tt.valid && formatFinding == nil {
				t.Errorf("expected supersededByFormat finding for %q", tt.value)
			}
		})
	}
}
