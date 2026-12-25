package adr

import "testing"

func findFinding(t *testing.T, findings []Finding, code string) *Finding {
	t.Helper()
	for i := range findings {
		if findings[i].Code == code {
			return &findings[i]
		}
	}
	return nil
}

func buildADR(id, title, status, supersededBy, body string) *ADR {
	return &ADR{
		Frontmatter: Frontmatter{
			ID:           id,
			Status:       status,
			SupersededBy: supersededBy,
			Date:         "2026-06-01",
			DecisionMakers: []RoleMember{
				{Name: "Test", Email: "test@test.com"},
			},
		},
		Title: title,
		Body:  body,
	}
}
