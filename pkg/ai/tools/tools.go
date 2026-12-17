// Package tools implements the DecisionForge tool registry behind the chat
// agent loop: read-only research tools, immediate ADR/template change tools,
// and navigation tools, all namespaced with the "decision-forge." prefix.
// Every tool is data-in/data-out. Write tools perform the write through the
// guarded repository paths and the app records an undo chain; they never ask
// for confirmation.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Namespace is the prefix of every tool this registry exposes.
const Namespace = "decision-forge."

// ContentCap limits how much content one tool result may carry to the model.
const ContentCap = 24_000

// FileCap limits read_project_file results. A single file must not consume a
// large share of the working context; docs that big are usually ADRs and
// belong to read_adr.
const FileCap = 48_000

// Tool is one callable tool in the registry.
type Tool struct {
	name        string
	description string
	parameters  json.RawMessage
	run         func(ctx context.Context, arguments string) (agent.ToolResult, error)
}

// Name returns the namespaced tool name.
func (t *Tool) Name() string { return t.name }

// Description returns the model-facing description.
func (t *Tool) Description() string { return t.description }

// Parameters returns the JSON schema of the tool's arguments.
func (t *Tool) Parameters() json.RawMessage { return t.parameters }

// Run executes the tool.
func (t *Tool) Run(ctx context.Context, arguments string) (agent.ToolResult, error) {
	return t.run(ctx, arguments)
}

// Registry implements agent.Registry over the registered tools.
type Registry struct {
	tools map[string]*Tool
	order []string
}

// Definitions returns the provider-facing tool schemas in stable order.
func (r *Registry) Definitions() []provider.ToolDefinition {
	out := make([]provider.ToolDefinition, 0, len(r.order))
	for _, name := range r.order {
		tool := r.tools[name]
		out = append(out, provider.ToolDefinition{
			Name: tool.name, Description: tool.description, Parameters: tool.parameters,
		})
	}
	return out
}

// Get resolves one tool by name.
func (r *Registry) Get(name string) (agent.Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}

// Has reports whether a tool is registered.
func (r *Registry) Has(name string) bool {
	_, ok := r.tools[name]
	return ok
}

// Names returns the registered tool names (test aid).
func (r *Registry) Names() []string { return r.order }

// truncate cuts content to the cap with an explicit notice, so the model can
// ask for a narrower view instead of silently losing data.
func truncate(content string, cap int) string {
	if len(content) <= cap {
		return content
	}
	return content[:cap] + fmt.Sprintf("\n\n[truncated: showing first %d of %d characters]", cap, len(content))
}

// noArgs decodes an empty argument object, tolerating absent arguments.
func noArgs(arguments string) error {
	trimmed := strings.TrimSpace(arguments)
	if trimmed == "" || trimmed == "{}" {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	if len(parsed) > 0 {
		return fmt.Errorf("unexpected arguments: %v", parsed)
	}
	return nil
}
