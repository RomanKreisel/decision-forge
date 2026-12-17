package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
)

// cliHelpTool exposes the same help cobra prints for the dfcli command tree.
// The model must not guess flags from memory; it can read the authoritative
// text the user would see with `--help`.
func cliHelpTool(deps Deps) *Tool {
	return &Tool{
		name:        Namespace + "cli_help",
		description: "Read the dfcli command-line help, generated from the same command tree as `dfcli --help`. Pass a command path such as \"adr lint\", \"cleanup\", or \"web\"; omit it for the root help. Use this whenever the user asks about CLI commands or flags.",
		parameters: schema(map[string]param{
			"command": {Type: "string", Description: "Optional command path, e.g. \"adr lint\"; omit for root help"},
		}, nil),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Command string `json:"command"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			path := strings.Fields(strings.TrimSpace(args.Command))
			text, err := deps.CLIHelp(path...)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("no CLI help for %q: %w", args.Command, err)
			}
			if strings.TrimSpace(text) == "" {
				return agent.ToolResult{}, fmt.Errorf("no CLI help for %q", args.Command)
			}
			label := strings.TrimSpace(args.Command)
			if label == "" {
				label = "dfcli"
			}
			return agent.ToolResult{
				Content: truncate(text, ContentCap),
				Summary: fmt.Sprintf("cli help %q", label),
			}, nil
		},
	}
}
