package prompts

import (
	"strings"
	"testing"
)

// TestChatSystemDefaultIsEditableWorkflowOnly pins the split: behavior the
// server depends on lives in fixed rules, while the editable prompt carries
// persona, style, and only a pointer to the new-ADR interview workflow.
func TestChatSystemDefaultIsEditableWorkflowOnly(t *testing.T) {
	for _, forbidden := range []string{
		"Writes happen immediately",
		"Before changing an ADR",
		"In read mode you have no write tool",
		"allowText=true",
		"read_adr_samples",
	} {
		if strings.Contains(ChatSystemDefault, forbidden) {
			t.Errorf("editable prompt still contains server-owned behavior %q", forbidden)
		}
	}
	for _, want := range []string{
		"Creating a new ADR",
		"server-owned new-ADR interview rule",
		"interactive question tool",
		"cancel the interview",
		"do not create an ADR",
	} {
		if !strings.Contains(ChatSystemDefault, want) {
			t.Errorf("editable prompt missing interview pointer %q", want)
		}
	}
}

func TestChatSystemDefaultPrefersEasyEnglish(t *testing.T) {
	if !strings.Contains(ChatSystemDefault, "Prefer easy English") {
		t.Error("editable chat prompt must prefer easy English")
	}
}

// TestADRInterviewRulePinsTheContract guards the behavior that must survive a
// customized editable prompt.
func TestADRInterviewRulePinsTheContract(t *testing.T) {
	for _, want := range []string{
		"more than one template",
		"one option per configured template",
		"allowText=true",
		"read_adr_samples",
		"three most recent",
		"ask_user",
		`explicit "go"`,
		"at least one decision-maker",
		"no template instructions",
		"do not create an ADR",
	} {
		if !strings.Contains(ADRInterviewRule, want) {
			t.Errorf("interview rule missing %q", want)
		}
	}
	found := false
	for _, entry := range ReadOnly() {
		if entry.ID == IDInterview {
			found = true
		}
	}
	if !found {
		t.Fatalf("read-only prompts omit %q", IDInterview)
	}
}

func TestReadOnlyIncludesWriteContract(t *testing.T) {
	found := false
	for _, entry := range ReadOnly() {
		if entry.ID == IDWriteContract {
			found = true
			for _, want := range []string{
				"Never stage a proposal",
				"include at least one decision-maker",
				"overrides any conflicting instruction",
			} {
				if !strings.Contains(entry.Content, want) {
					t.Errorf("write contract missing %q: %q", want, entry.Content)
				}
			}
		}
	}
	if !found {
		t.Fatalf("read-only prompts omit %q", IDWriteContract)
	}
}

func TestReadOnlyIncludesToolHistoryRule(t *testing.T) {
	found := false
	for _, entry := range ReadOnly() {
		if entry.ID != IDToolHistory {
			continue
		}
		found = true
		for _, want := range []string{
			"five most recent large tool results",
			"replaced by a short marker",
			"call the tool again rather than guessing",
		} {
			if !strings.Contains(entry.Content, want) {
				t.Errorf("tool history rule missing %q: %q", want, entry.Content)
			}
		}
	}
	if !found {
		t.Fatalf("read-only prompts omit %q", IDToolHistory)
	}
}
