package sessionid

import "testing"

func TestADRIsStableAndUsesTheBareUUID(t *testing.T) {
	const id = "11111111-2222-4333-8444-555555555555"
	if got, want := ADR(id), "ses_11111111222243338444555555555555"; got != want {
		t.Errorf("ADR = %q, want %q", got, want)
	}
	if ADR("  "+id+"  ") != ADR(id) {
		t.Error("ADR is not stable across whitespace")
	}
	if ADR("") != "" {
		t.Error("empty ADR id must produce an empty session")
	}
}

func TestContentIsStableAndKindScoped(t *testing.T) {
	first := Content("adr-labels", "Draft title", "## Context\n\nText.")
	if first == "" {
		t.Fatal("Content returned an empty session")
	}
	if got := Content("adr-labels", "  draft title  ", "## context\n\ntext."); got != first {
		t.Errorf("Content is not stable across whitespace and case: %q != %q", got, first)
	}
	if got := Content("other-task", "Draft title", "## Context\n\nText."); got == first {
		t.Error("different kinds produced the same session")
	}
	if got := Content("adr-labels", "Draft title", "## Context\n\nOther."); got == first {
		t.Error("different content produced the same session")
	}
}

func TestADRsHashesTheSortedUniqueSet(t *testing.T) {
	first := ADRs([]string{"bbbb", "aaaa", "bbbb"})
	if first == "" {
		t.Fatal("ADRs returned an empty session")
	}
	if got := ADRs([]string{"aaaa", "bbbb"}); got != first {
		t.Errorf("ADRs order/duplicate sensitive: %q != %q", got, first)
	}
	if got := ADRs([]string{"aaaa", "cccc"}); got == first {
		t.Error("different ADR sets produced the same session")
	}
	if ADRs(nil) != "" {
		t.Error("empty ADR set must produce an empty session")
	}
}
