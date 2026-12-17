package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
)

// Question bounds keep one interactive pause readable and prevent a runaway
// option list from overflowing the card.
const (
	maxQuestionChars   = 2_000
	maxOptionChars     = 200
	maxQuestionOptions = 20
)

// askUserTool pauses a run and asks the user a structured question. The chat
// service owns the transport; this tool only validates the question and turns
// the validated answer into model-facing text.
func askUserTool(deps Deps) *Tool {
	return &Tool{
		name: Namespace + "ask_user",
		description: "Ask the user a question and wait for the answer. Use options for a multiple-choice question (set multiple=true to allow several selections), and set allowText=true to keep a free-text answer available. " +
			"For an ADR interview, ask one template question at a time and always set allowText=true so the user can answer freely. The user can skip a question.",
		parameters: schema(map[string]param{
			"question": {Type: "string", Description: "The question shown to the user"},
			"options":  {Type: "array", Items: &param{Type: "string"}, Description: "Multiple-choice answers; omit for a free-text question"},
			"multiple": {Type: "boolean", Description: "Allow selecting more than one option"},
			"allowText": {
				Type:        "boolean",
				Description: "Show an optional free-text field next to the options; required for ADR interview questions",
			},
		}, []string{"question"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Question  string   `json:"question"`
				Options   []string `json:"options"`
				Multiple  bool     `json:"multiple"`
				AllowText bool     `json:"allowText"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			question := strings.TrimSpace(args.Question)
			if question == "" {
				return agent.ToolResult{}, fmt.Errorf("question is required")
			}
			if len(question) > maxQuestionChars {
				return agent.ToolResult{}, fmt.Errorf("question is too long (%d characters; cap %d)", len(question), maxQuestionChars)
			}
			options, err := normalizeQuestionOptions(args.Options)
			if err != nil {
				return agent.ToolResult{}, err
			}
			if len(options) == 0 && !args.AllowText {
				return agent.ToolResult{}, fmt.Errorf("provide at least one option or set allowText=true; otherwise the user can only skip")
			}
			if deps.Run.Notifier == nil {
				return agent.ToolResult{}, fmt.Errorf("asking the user is not available in this run")
			}
			answer, err := deps.Run.Notifier.AskUser(ctx, UserQuestion{
				Question:  question,
				Options:   options,
				Multiple:  args.Multiple,
				AllowText: args.AllowText,
			})
			if err != nil {
				return agent.ToolResult{}, err
			}
			return questionResult(question, options, answer), nil
		},
	}
}

// normalizeQuestionOptions trims, de-duplicates, and bounds the option list.
func normalizeQuestionOptions(raw []string) ([]string, error) {
	if len(raw) > maxQuestionOptions {
		return nil, fmt.Errorf("too many options (%d; cap %d)", len(raw), maxQuestionOptions)
	}
	options := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		option := strings.TrimSpace(value)
		if option == "" {
			continue
		}
		if len(option) > maxOptionChars {
			return nil, fmt.Errorf("option %q is too long (%d characters; cap %d)", option, len(option), maxOptionChars)
		}
		key := strings.ToLower(option)
		if seen[key] {
			continue
		}
		seen[key] = true
		options = append(options, option)
	}
	return options, nil
}

// questionResult renders the validated answer for the model and a durable
// human-readable detail for the chat transcript.
func questionResult(question string, options []string, answer UserAnswer) agent.ToolResult {
	detail := questionDetail(question, options, answer)
	if answer.Skipped {
		return agent.ToolResult{
			Content: fmt.Sprintf("The user skipped the question %q. Continue with the next question or leave that section empty.", question),
			Summary: fmt.Sprintf("skipped %q", chipText(question)),
			Detail:  detail,
		}
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("The user answered the question %q.", question))
	if len(answer.Selected) > 0 {
		lines = append(lines, "Selected: "+strings.Join(answer.Selected, ", "))
	}
	if strings.TrimSpace(answer.Text) != "" {
		lines = append(lines, "Text: "+answer.Text)
	}
	return agent.ToolResult{
		Content: truncate(strings.Join(lines, "\n"), ContentCap),
		Summary: fmt.Sprintf("answered %q", chipText(question)),
		Detail:  detail,
	}
}

// questionDetail builds the persisted question-and-answer recap. It is kept
// separate from the model-facing content so the UI can show the options the
// user chose from even after a reload.
func questionDetail(question string, options []string, answer UserAnswer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Question: %s\n", question)
	if len(options) > 0 {
		fmt.Fprintf(&b, "Options: %s\n", strings.Join(options, " | "))
	}
	if answer.Skipped {
		b.WriteString("Answer: skipped\n")
		return truncate(b.String(), ContentCap)
	}
	if len(answer.Selected) > 0 {
		fmt.Fprintf(&b, "Selected: %s\n", strings.Join(answer.Selected, ", "))
	}
	if text := strings.TrimSpace(answer.Text); text != "" {
		fmt.Fprintf(&b, "Text: %s\n", text)
	}
	return truncate(b.String(), ContentCap)
}
