package adr

import (
	"fmt"
	"strings"
	"time"
	"uuid"
)

// Severity values for Finding.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Finding is a single validation or lint issue found in an ADR, optionally
// referencing a line number. Code is a stable machine-readable identifier for
// the rule that produced the finding; Field names the frontmatter field (or
// body) the finding applies to. Message is the human-readable detail.
// Target is a locator-style payload for rules whose Message is a full sentence
// (e.g. the broken-link target filename). Empty for rules that have no
// locator.
type Finding struct {
	Line     int
	Severity string
	Code     string
	Field    string
	Target   string
	Message  string
}

var validStatuses = map[string]bool{
	"proposed":   true,
	"accepted":   true,
	"deprecated": true,
	"superseded": true,
	"rejected":   true,
}

// validStances is the optional stance set for decision-makers.
var validStances = map[string]bool{
	"agree":    true,
	"disagree": true,
	"neutral":  true,
}

// Validate checks a single ADR's frontmatter against the required schema rules
// and returns all findings, or nil if the ADR is valid.
func Validate(a *ADR) []Finding {
	var findings []Finding
	fm := a.Frontmatter

	if fm.ID == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "idRequired", Field: "id", Message: "id is required"})
	}
	if a.Title == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "titleRequired", Field: "title", Message: "title is required: the body must begin with a single H1 line (# <title>)"})
	} else if hasH1Line(stripCodeFences(a.Body)) {
		findings = append(findings, Finding{Severity: SeverityError, Code: "titleMultiple", Field: "title", Message: "the body must contain exactly one H1 line; found an additional H1 below the title"})
	}
	if fm.Status == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "statusRequired", Field: "status", Message: "status is required"})
	}
	if fm.Date == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "dateRequired", Field: "date", Message: "date is required"})
	}
	if len(fm.DecisionMakers) == 0 {
		findings = append(findings, Finding{Severity: SeverityError, Code: "decisionMakersRequired", Field: "decision-makers", Message: "at least one decision-maker is required"})
	}

	if fm.Status != "" && !validStatuses[fm.Status] {
		findings = append(findings, Finding{Severity: SeverityError, Code: "invalidStatus", Field: "status", Message: fmt.Sprintf("invalid status %q (must be one of: proposed, accepted, deprecated, superseded, rejected)", fm.Status)})
	}

	if fm.ID != "" {
		parsed, err := uuid.Parse(fm.ID)
		if err != nil {
			findings = append(findings, Finding{Severity: SeverityError, Code: "invalidUuid", Field: "id", Message: fmt.Sprintf("invalid UUID %q: %v", fm.ID, err)})
		} else if version := UUIDVersion(parsed); version != 4 {
			findings = append(findings, Finding{Severity: SeverityError, Code: "uuidNotV4", Field: "id", Message: fmt.Sprintf("id is not UUID v4 (got version %d)", version)})
		} else if !IsCanonicalUUIDv4(fm.ID) {
			findings = append(findings, Finding{Severity: SeverityError, Code: "uuidNotCanonical", Field: "id", Message: fmt.Sprintf("id %q must be a canonical lowercase hyphenated UUID v4", fm.ID)})
		}
	}

	// Compare calendar dates in the machine's local timezone. Using UTC here
	// rejects a local "today" as future for several hours after local midnight
	// in timezones ahead of UTC.
	if fm.Date != "" {
		_, err := time.Parse("2006-01-02", fm.Date)
		if err != nil {
			findings = append(findings, Finding{Severity: SeverityError, Code: "invalidDateFormat", Field: "date", Message: fmt.Sprintf("invalid date format %q (expected YYYY-MM-DD)", fm.Date)})
		} else if isFutureDate(fm.Date, time.Now()) {
			findings = append(findings, Finding{Severity: SeverityError, Code: "dateFuture", Field: "date", Message: fmt.Sprintf("date %q is in the future", fm.Date)})
		}
	}

	for _, role := range []struct {
		key     string
		label   string
		members []RoleMember
	}{
		{key: "decision-makers", label: "decision-maker", members: fm.DecisionMakers},
		{key: "consulted", label: "consulted person", members: fm.Consulted},
		{key: "informed", label: "informed person", members: fm.Informed},
	} {
		for i, p := range role.members {
			if p.Name == "" {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleMemberNameRequired", Field: role.key, Message: fmt.Sprintf("%s %d: name is required", role.label, i+1)})
			} else if isPlaceholder(p.Name) {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleMemberNamePlaceholder", Field: role.key, Message: fmt.Sprintf("%s %d: name still contains the template placeholder %q", role.label, i+1, p.Name)})
			}
			if p.Email == "" {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleMemberEmailRequired", Field: role.key, Message: fmt.Sprintf("%s %d: email is required", role.label, i+1)})
			} else if isPlaceholder(p.Email) {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleMemberEmailPlaceholder", Field: role.key, Message: fmt.Sprintf("%s %d: email still contains the template placeholder %q", role.label, i+1, p.Email)})
			} else if !isValidEmail(p.Email) {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleMemberEmailInvalid", Field: role.key, Message: fmt.Sprintf("%s %d: invalid email %q", role.label, i+1, p.Email)})
			}
			if role.key == "decision-makers" {
				if p.Stance != "" {
					if isPlaceholder(p.Stance) {
						findings = append(findings, Finding{Severity: SeverityError, Code: "roleStancePlaceholder", Field: role.key, Message: fmt.Sprintf("%s %d: stance still contains the template placeholder %q", role.label, i+1, p.Stance)})
					} else if !validStances[p.Stance] {
						findings = append(findings, Finding{Severity: SeverityError, Code: "roleStanceInvalid", Field: role.key, Message: fmt.Sprintf("%s %d: invalid stance %q (must be one of: agree, disagree, neutral)", role.label, i+1, p.Stance)})
					}
				}
			} else if p.Stance != "" {
				findings = append(findings, Finding{Severity: SeverityError, Code: "roleStanceNotAllowed", Field: role.key, Message: fmt.Sprintf("%s %d: stance is only allowed for decision-makers", role.label, i+1)})
			}
		}
	}

	if fm.Status == "superseded" && fm.SupersededBy == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "supersededByRequired", Field: "supersededBy", Message: "supersededBy is required when status is 'superseded'"})
	}
	if fm.Status != "superseded" && fm.SupersededBy != "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "supersededByNotAllowed", Field: "supersededBy", Message: fmt.Sprintf("supersededBy must be empty when status is %q (got %q)", fm.Status, fm.SupersededBy)})
	}
	if fm.SupersededBy != "" {
		if _, ok := ParseAdrFilename(fm.SupersededBy); !ok {
			findings = append(findings, Finding{Severity: SeverityError, Code: "supersededByFormat", Field: "supersededBy", Message: fmt.Sprintf("supersededBy must be a relative <slug>_<uuid>.md filename (got %q)", fm.SupersededBy)})
		}
	}

	return findings
}

// IsCanonicalUUIDv4 reports whether id is exactly the canonical lowercase
// hyphenated form of a UUID v4. uuid.Parse accepts uppercase, unhyphenated,
// braced, and URN forms; letting any of those into a filename breaks the ADR
// filename convention and damages the corpus identity.
func IsCanonicalUUIDv4(id string) bool {
	parsed, err := uuid.Parse(id)
	if err != nil || UUIDVersion(parsed) != 4 {
		return false
	}
	return parsed.String() == id
}

// isFutureDate compares YYYY-MM-DD calendar dates in the machine's local
// timezone. Comparing against UTC would reject a local "today" as future for
// several hours after local midnight in timezones ahead of UTC.
func isFutureDate(date string, now time.Time) bool {
	return date > now.Format("2006-01-02")
}

func isValidEmail(email string) bool {
	at := strings.IndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	return strings.Contains(domain, ".")
}

// isPlaceholder reports whether value is still an unfilled template token such
// as <Full Name>. A created ADR must not pass validation with placeholder
// people, even though the token is a non-empty string.
func isPlaceholder(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "<") && strings.HasSuffix(value, ">")
}
