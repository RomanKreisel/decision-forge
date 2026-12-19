package adr

import (
	"sort"
	"strings"
)

// KeywordMatch is one literal keyword-search result. Location names the first
// matching field/line ("title", "status", "notes", "body:12", "decision-maker 1").
type KeywordMatch struct {
	Entry    *ADR
	Location string
	Snippet  string
	Title    bool
}

// KeywordSearch performs the single literal keyword search used by the CLI and
// the agent tools. It searches titles, status, notes, roles, and body lines
// case-insensitively and returns at most one match per ADR (the first matching
// location), ordered with title matches first, newest first, then title.
func KeywordSearch(entries []*ADR, query string) []KeywordMatch {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return nil
	}
	matches := make([]KeywordMatch, 0)
	for _, entry := range entries {
		if match, ok := keywordMatchEntry(entry, needle); ok {
			matches = append(matches, match)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Title != matches[j].Title {
			return matches[i].Title
		}
		if matches[i].Entry.Frontmatter.Date != matches[j].Entry.Frontmatter.Date {
			return matches[i].Entry.Frontmatter.Date > matches[j].Entry.Frontmatter.Date
		}
		return matches[i].Entry.Title < matches[j].Entry.Title
	})
	return matches
}

func keywordMatchEntry(a *ADR, needle string) (KeywordMatch, bool) {
	if location, snippet, ok := matchFieldLine("title", a.Title, needle); ok {
		return KeywordMatch{Entry: a, Location: location, Snippet: snippet, Title: true}, true
	}
	if location, snippet, ok := matchFieldLine("status", a.Frontmatter.Status, needle); ok {
		return KeywordMatch{Entry: a, Location: location, Snippet: snippet}, true
	}
	if location, snippet, ok := matchFieldLine("notes", a.Frontmatter.Notes, needle); ok {
		return KeywordMatch{Entry: a, Location: location, Snippet: snippet}, true
	}
	for _, role := range []struct {
		label   string
		members []RoleMember
	}{
		{label: "decision-maker", members: a.Frontmatter.DecisionMakers},
		{label: "consulted", members: a.Frontmatter.Consulted},
		{label: "informed", members: a.Frontmatter.Informed},
	} {
		for i, person := range role.members {
			text := person.Name + " <" + person.Email + "> " + person.Stance
			if location, snippet, ok := matchFieldLine(role.label+" "+itoa(i+1), text, needle); ok {
				return KeywordMatch{Entry: a, Location: location, Snippet: snippet}, true
			}
		}
	}
	for i, line := range strings.Split(a.Body, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			return KeywordMatch{
				Entry:    a,
				Location: "body:" + itoa(i+1),
				Snippet:  keywordSnippet(line),
			}, true
		}
	}
	return KeywordMatch{}, false
}

func matchFieldLine(location, text, needle string) (string, string, bool) {
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			if i > 0 {
				location += ":" + itoa(i+1)
			}
			return location, keywordSnippet(line), true
		}
	}
	return "", "", false
}

func keywordSnippet(line string) string {
	line = strings.TrimSpace(line)
	if len(line) > 200 {
		return line[:200] + "…"
	}
	return line
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
