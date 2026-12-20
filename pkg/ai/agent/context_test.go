package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func TestReadNudgeRemindsAfterThreeReadsWithoutWrite(t *testing.T) {
	nudge := newReadNudge()
	for range 3 {
		nudge.read()
	}
	reminder, ok := nudge.reminder()
	if !ok || !strings.Contains(reminder, "3 ADR read(s)") {
		t.Fatalf("reminder = %q, %v; want a three-read nudge", reminder, ok)
	}
	for range 2 {
		nudge.read()
	}
	if _, ok := nudge.reminder(); ok {
		t.Fatal("reminder repeated before the next threshold")
	}
	nudge.read()
	if _, ok := nudge.reminder(); !ok {
		t.Fatal("reminder missing at the next threshold")
	}
	nudge.write()
	if _, ok := nudge.reminder(); ok {
		t.Fatal("write did not clear the read nudge")
	}
	for range 3 {
		nudge.read()
	}
	if _, ok := nudge.reminder(); !ok {
		t.Fatal("reminder missing after a write reset")
	}
}

func TestInsertPinnedMessageAfterSystemPrompt(t *testing.T) {
	messages := []provider.Message{
		{Role: provider.RoleSystem, Content: "system"},
		{Role: provider.RoleUser, Content: "hello"},
	}
	out, index := insertPinnedMessage(messages)
	if index != 1 {
		t.Fatalf("index = %d, want 1", index)
	}
	if out[0].Content != "system" || out[1].Role != provider.RoleUser || out[2].Content != "hello" {
		t.Fatalf("pinned insertion changed the message order/role: %+v", out)
	}
}

func readResult(id, ref string, size int, keep bool) (provider.Message, ToolResultMeta) {
	return provider.Message{Role: provider.RoleTool, ToolCallID: id, Content: strings.Repeat("x", size)},
		ToolResultMeta{Name: "decision-forge.read_adr", Summary: "read " + ref, Reference: ref, Kind: "read", Keep: keep}
}

func readHistory(count, size int) ([]provider.Message, map[string]ToolResultMeta) {
	messages := []provider.Message{{Role: provider.RoleUser, Content: "go"}}
	meta := map[string]ToolResultMeta{}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("call-%d", i)
		ref := fmt.Sprintf("adr://00000000-0000-4000-8000-%012d/data.md", i)
		message, info := readResult(id, ref, size, false)
		messages = append(messages, message)
		meta[id] = info
	}
	return messages, meta
}

func TestCompactContextLeavesSmallHistoryAlone(t *testing.T) {
	messages, meta := readHistory(6, 10_000)
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("compactContext: %v", err)
	}
	for i := 1; i < len(out); i++ {
		if len(out[i].Content) != 10_000 {
			t.Errorf("tool result %d was elided below the soft limit", i)
		}
	}
}

func TestCompactContextDeduplicatesOlderStatesOfTheSameAdr(t *testing.T) {
	messages := []provider.Message{{Role: provider.RoleUser, Content: "go"}}
	meta := map[string]ToolResultMeta{}
	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("call-%d", i)
		message, info := readResult(id, "adr://11111111-1111-4111-8111-111111111111/data.md", 12_000, false)
		messages = append(messages, message)
		meta[id] = info
	}
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("compactContext: %v", err)
	}
	for i := 1; i <= 17; i++ {
		if !isElided(out[i].Content) {
			t.Errorf("older state %d of the same ADR was not elided", i)
		}
	}
	for i := 18; i <= 20; i++ {
		if len(out[i].Content) != 12_000 {
			t.Errorf("recent ADR state %d was elided", i)
		}
	}
}

func TestCompactContextElidesNonFocusReadsBeforeFocusReads(t *testing.T) {
	messages, meta := readHistory(30, 12_000)
	focus := []string{"adr://00000000-0000-4000-8000-000000000028/data.md", "adr://00000000-0000-4000-8000-000000000029/data.md"}
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, focus)
	if err != nil {
		t.Fatalf("compactContext: %v", err)
	}
	if total := contextChars(out); total > 300_000 {
		t.Errorf("compacted history = %d chars, want at most 300000", total)
	}
	elidedNonFocus := 0
	for i := 1; i <= 28; i++ {
		if isElided(out[i].Content) {
			elidedNonFocus++
		}
	}
	if elidedNonFocus == 0 {
		t.Error("no non-focus read was elided")
	}
	for _, index := range []int{29, 30} {
		if isElided(out[index].Content) {
			t.Errorf("focus read %d was elided before non-focus reads", index)
		}
	}
}

func TestCompactContextKeepsErrorsAndWriteConfirmations(t *testing.T) {
	messages := []provider.Message{{Role: provider.RoleUser, Content: "go"}}
	meta := map[string]ToolResultMeta{}
	for i := 0; i < 30; i++ {
		id := fmt.Sprintf("call-%d", i)
		keep := i < 5
		message, info := readResult(id, fmt.Sprintf("adr://00000000-0000-4000-8000-%012d/data.md", i), 12_000, keep)
		messages = append(messages, message)
		meta[id] = info
	}
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("compactContext: %v", err)
	}
	for i := 1; i <= 5; i++ {
		if len(out[i].Content) != 12_000 {
			t.Errorf("kept tool result %d was elided", i)
		}
	}
	elided := 0
	for i := 6; i <= 30; i++ {
		if isElided(out[i].Content) {
			elided++
		}
	}
	if elided == 0 {
		t.Error("no elidable result was elided")
	}
}

func TestCompactContextElisionIsIdempotent(t *testing.T) {
	messages, meta := readHistory(30, 12_000)
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("first compactContext: %v", err)
	}
	stub := ""
	for i := 1; i < len(out); i++ {
		if isElided(out[i].Content) {
			stub = out[i].Content
			break
		}
	}
	if stub == "" {
		t.Fatal("first pass elided nothing")
	}
	for i := 30; i < 50; i++ {
		id := fmt.Sprintf("call-%d", i)
		message, info := readResult(id, fmt.Sprintf("adr://00000000-0000-4000-8000-%012d/data.md", i), 12_000, false)
		out = append(out, message)
		meta[id] = info
	}
	again, err := compactContext(out, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("second compactContext: %v", err)
	}
	found := false
	for i := 1; i < len(again); i++ {
		if again[i].Content == stub {
			found = true
			break
		}
	}
	if !found {
		t.Error("elided stub changed across compactions")
	}
	for i := 1; i < len(again); i++ {
		if strings.Count(again[i].Content, elisionPrefix) > 1 {
			t.Errorf("stub was rewritten: %q", again[i].Content)
		}
	}
}

func TestCompactContextElidesRecentWindowWhenItAloneIsTooLarge(t *testing.T) {
	messages, meta := readHistory(5, 80_000)
	out, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil)
	if err != nil {
		t.Fatalf("compactContext: %v", err)
	}
	for i := 1; i <= 2; i++ {
		if !isElided(out[i].Content) {
			t.Errorf("recent tool result %d was not elided in the emergency pass", i)
		}
	}
	for i := 3; i <= 5; i++ {
		if len(out[i].Content) != 80_000 {
			t.Errorf("newest tool result %d was elided unnecessarily", i)
		}
	}
}

func TestCompactContextRejectsOverBudgetHistory(t *testing.T) {
	messages := []provider.Message{{Role: provider.RoleUser, Content: "go"}}
	meta := map[string]ToolResultMeta{}
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("call-%d", i)
		messages = append(messages, provider.Message{
			Role: provider.RoleTool, ToolCallID: id, Content: strings.Repeat("x", 40_000),
		})
		meta[id] = ToolResultMeta{Name: "decision-forge.update_adr", Summary: "write", Keep: true}
	}
	if _, err := compactContext(messages, meta, ContextBudget{SoftChars: 200_000, HardChars: 300_000}, nil); err == nil ||
		!strings.Contains(err.Error(), "working context is full") ||
		!strings.Contains(err.Error(), "follow-up") {
		t.Fatalf("compactContext error = %v, want a working-context failure with follow-up guidance", err)
	}
}

func TestContextBudgetScalesWithTheModelWindow(t *testing.T) {
	small := NewContextBudget(32_000, 10_000)
	large := NewContextBudget(128_000, 10_000)
	unknown := NewContextBudget(0, 10_000)
	if small.HardChars >= large.HardChars {
		t.Fatalf("32K hard=%d, 128K hard=%d; want a smaller window for 32K", small.HardChars, large.HardChars)
	}
	if small.SoftChars >= small.HardChars {
		t.Fatalf("soft=%d, hard=%d; want soft below hard", small.SoftChars, small.HardChars)
	}
	if unknown.HardChars != DefaultHardChars || unknown.SoftChars != DefaultSoftChars {
		t.Fatalf("unknown model budget = %+v, want defaults", unknown)
	}
	if large.HardChars <= 0 {
		t.Fatalf("large model hard budget = %d", large.HardChars)
	}
	withoutTools := NewContextBudget(128_000, 0)
	if withoutTools.HardChars-large.HardChars != 10_000 {
		t.Fatalf("tool definition reservation = %d, want 10000", withoutTools.HardChars-large.HardChars)
	}
}

func TestTimeBudgetNudgeWarnsOnceAtEachThreshold(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	deadline := start.Add(100 * time.Second)
	warned70, warned85 := false, false
	if got := timeBudgetNudge(start.Add(60*time.Second), start, deadline, &warned70, &warned85); got != "" {
		t.Fatalf("60%% nudge = %q, want none", got)
	}
	if got := timeBudgetNudge(start.Add(70*time.Second), start, deadline, &warned70, &warned85); !strings.Contains(got, "30%") {
		t.Fatalf("70%% nudge = %q, want the 30%% warning", got)
	}
	if got := timeBudgetNudge(start.Add(71*time.Second), start, deadline, &warned70, &warned85); got != "" {
		t.Fatalf("repeated 70%% nudge = %q, want none", got)
	}
	if got := timeBudgetNudge(start.Add(85*time.Second), start, deadline, &warned70, &warned85); !strings.Contains(got, "15%") {
		t.Fatalf("85%% nudge = %q, want the 15%% warning", got)
	}
	if got := timeBudgetNudge(start.Add(90*time.Second), start, deadline, &warned70, &warned85); got != "" {
		t.Fatalf("repeated 85%% nudge = %q, want none", got)
	}
}
