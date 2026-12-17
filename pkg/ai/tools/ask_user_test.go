package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type questionNotifier struct {
	asked  UserQuestion
	answer UserAnswer
	err    error
}

func (n *questionNotifier) ChangeApplied(ChangeEvent) {}
func (n *questionNotifier) UIOpen(UIOpenEvent)        {}
func (n *questionNotifier) AskDirtyTarget(context.Context, string, string) (DirtyDecision, error) {
	return DirtyDecline, nil
}
func (n *questionNotifier) AskUser(_ context.Context, question UserQuestion) (UserAnswer, error) {
	n.asked = question
	return n.answer, n.err
}

func runAskUser(t *testing.T, notifier Notifier, args map[string]any) (string, string, error) {
	t.Helper()
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	tool := askUserTool(Deps{Run: RunInfo{Notifier: notifier}})
	result, runErr := tool.Run(context.Background(), string(encoded))
	return result.Content, result.Detail, runErr
}

func TestAskUserReturnsSelectedOptionAndText(t *testing.T) {
	notifier := &questionNotifier{answer: UserAnswer{Selected: []string{"Option B"}, Text: "More detail"}}
	content, detail, err := runAskUser(t, notifier, map[string]any{
		"question":  "Which option?",
		"options":   []string{"Option A", "Option B", "Option B"},
		"allowText": true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.asked.Options) != 2 {
		t.Fatalf("options = %v, want duplicates removed", notifier.asked.Options)
	}
	for _, want := range []string{"Which option?", "Option B", "More detail"} {
		if !strings.Contains(content, want) {
			t.Errorf("content missing %q: %s", want, content)
		}
	}
	for _, want := range []string{"Question: Which option?", "Options: Option A | Option B", "Selected: Option B", "Text: More detail"} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail missing %q: %s", want, detail)
		}
	}
}

func TestAskUserReturnsSkip(t *testing.T) {
	notifier := &questionNotifier{answer: UserAnswer{Skipped: true}}
	content, detail, err := runAskUser(t, notifier, map[string]any{
		"question":  "Optional section?",
		"allowText": true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(content, "skipped") {
		t.Errorf("content = %q, want the skip notice", content)
	}
	if !strings.Contains(detail, "Answer: skipped") {
		t.Errorf("detail = %q, want the skip answer", detail)
	}
}

func TestAskUserRequiresAnAnswerPath(t *testing.T) {
	_, _, err := runAskUser(t, &questionNotifier{}, map[string]any{"question": "Anything?"})
	if err == nil || !strings.Contains(err.Error(), "option or set allowText=true") {
		t.Fatalf("error = %v, want the answer-path guidance", err)
	}
}

func TestAskUserRequiresAQuestion(t *testing.T) {
	_, _, err := runAskUser(t, &questionNotifier{}, map[string]any{"allowText": true})
	if err == nil || !strings.Contains(err.Error(), "question is required") {
		t.Fatalf("error = %v, want the missing-question error", err)
	}
}

func TestAskUserCapsOptions(t *testing.T) {
	options := make([]string, maxQuestionOptions+1)
	for i := range options {
		options[i] = "option"
	}
	_, _, err := runAskUser(t, &questionNotifier{}, map[string]any{"question": "Pick", "options": options})
	if err == nil || !strings.Contains(err.Error(), "too many options") {
		t.Fatalf("error = %v, want the option cap", err)
	}
}
