package adr

import "testing"

func lintAttachmentFixture() ([]*ADR, AttachmentInventory) {
	owner := "11111111-1111-4111-8111-111111111111"
	other := "22222222-2222-4222-8222-222222222222"
	ghost := "33333333-3333-4333-8333-333333333333"
	ownerADR := &ADR{
		Frontmatter: Frontmatter{ID: owner, Status: "accepted", Date: "2026-01-02"},
		Title:       "Owner",
		Body: "## Context\n\n" +
			"![present](attachments/" + owner + "/present.png)\n\n" +
			"[missing](attachments/" + owner + "/missing.png)\n\n" +
			"[foreign](attachments/" + other + "/foreign.png)\n\n" +
			"[ghost](attachments/" + ghost + "/gone.png)\n\n" +
			"[malformed](adr://attachment/not-a-uuid/x.png)\n",
	}
	otherADR := &ADR{
		Frontmatter: Frontmatter{ID: other, Status: "accepted", Date: "2026-01-02"},
		Title:       "Other",
		Body:        "## Context\n\nNo attachments here.\n",
	}
	inventory := AttachmentInventory{
		Owners: map[string]map[string]bool{
			owner: {"present.png": true, "unused.png": true},
			other: {"foreign.png": true, "gone.png": true},
		},
		Legacy: []string{"legacy.png"},
	}
	return []*ADR{ownerADR, otherADR}, inventory
}

func hasAttachmentFinding(findings []ADRFindings, code, target string) bool {
	for _, af := range findings {
		for _, finding := range af.Findings {
			if finding.Code == code && (target == "" || finding.Target == target) {
				return true
			}
		}
	}
	return false
}

func TestLintAttachmentsReportsAllCodes(t *testing.T) {
	adrs, inventory := lintAttachmentFixture()
	findings := LintAllWithAttachments(adrs, inventory)

	owner := "11111111-1111-4111-8111-111111111111"
	other := "22222222-2222-4222-8222-222222222222"
	cases := []struct {
		code   string
		target string
	}{
		{"attachmentTargetNotFound", "attachments/" + owner + "/missing.png"},
		{"attachmentCrossAdr", "attachments/" + other + "/foreign.png"},
		{"attachmentOwnerNotFound", "attachments/33333333-3333-4333-8333-333333333333/gone.png"},
		{"attachmentMalformedRef", "adr://attachment/not-a-uuid/x.png"},
		{"attachmentUnreferenced", "attachments/" + owner + "/unused.png"},
		{"attachmentLegacyLayout", "attachments/legacy.png"},
	}
	for _, tc := range cases {
		if !hasAttachmentFinding(findings, tc.code, tc.target) {
			t.Errorf("missing %s for %q in %+v", tc.code, tc.target, findings)
		}
	}
	if hasAttachmentFinding(findings, "attachmentTargetNotFound", "attachments/"+owner+"/present.png") {
		t.Error("referenced present.png was reported missing")
	}

	for _, af := range findings {
		for i, finding := range af.Findings {
			if isAttachmentCode(finding.Code) {
				if fixable, kind := ClassifyFix(i, finding); fixable || kind != "" {
					t.Errorf("%s must not be auto-fixable (fixable=%v kind=%q)", finding.Code, fixable, kind)
				}
			}
		}
	}
}

func TestLintOneWithAttachmentsReportsOwnerUnreferenced(t *testing.T) {
	adrs, inventory := lintAttachmentFixture()
	owner := "11111111-1111-4111-8111-111111111111"
	findings := LintOneWithAttachments(adrs, owner, inventory)
	if !hasAttachmentFinding(findings, "attachmentUnreferenced", "attachments/"+owner+"/unused.png") {
		t.Fatalf("expected owner unreferenced finding in %+v", findings)
	}
	other := "22222222-2222-4222-8222-222222222222"
	if hasAttachmentFinding(findings, "attachmentUnreferenced", "attachments/"+other+"/foreign.png") {
		t.Fatal("one-ADR lint reported another owner's file as unreferenced")
	}
}

func isAttachmentCode(code string) bool {
	switch code {
	case "attachmentTargetNotFound", "attachmentCrossAdr", "attachmentOwnerNotFound",
		"attachmentMalformedRef", "attachmentUnreferenced", "attachmentLegacyLayout":
		return true
	default:
		return false
	}
}
