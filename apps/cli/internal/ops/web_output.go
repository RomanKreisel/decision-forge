package ops

import (
	"fmt"

	"github.com/romankreisel/decision-forge/pkg/webprotocol"
)

// webOutput is the split between the interactive human session and the
// launcher's JSONL protocol. Every piece of session output goes through it, so
// jsonl mode can never leak human text onto stdout.
type webOutput interface {
	Ready(webprotocol.Ready)
	TokenMinted(webprotocol.TokenMinted)
	TokenConsumed(webprotocol.TokenConsumed)
	Shutdown(reason string)
	Exit(code int)
	Log(level, message string)
}

// newWebOutput selects the session output channel. Only the explicit "jsonl"
// value selects the machine protocol; "" and "human" keep today's behavior.
func newWebOutput(env Env, stdio string) webOutput {
	if stdio == "jsonl" {
		return &jsonOutput{writer: webprotocol.NewWriter(env.Stdout)}
	}
	return &humanOutput{env: env}
}

// humanOutput reproduces the interactive banner and diagnostics that existing
// terminal users and the E2E helpers rely on.
type humanOutput struct {
	env Env
}

func (h *humanOutput) Ready(r webprotocol.Ready) {
	fmt.Fprintf(h.env.Stdout, "Serving:\n")
	fmt.Fprintf(h.env.Stdout, "API docs at %s\n", r.Docs)
	fmt.Fprintf(h.env.Stdout, "Web UI at %s\n", r.URL)
	fmt.Fprintf(h.env.Stdout, "Bootstrap link: %s\n", r.Link)
	fmt.Fprintf(h.env.Stdout, "Active Sessions: %d\n", r.Sessions)
	fmt.Fprintf(h.env.Stdout, "Press ENTER to generate a new bootstrap link, Q to shut down.\n")
}

func (h *humanOutput) TokenMinted(m webprotocol.TokenMinted) {
	fmt.Fprintf(h.env.Stdout, "New access link:\n%s\n\nActive Sessions: %d\n", m.Link, m.Sessions)
}

func (h *humanOutput) TokenConsumed(c webprotocol.TokenConsumed) {
	fmt.Fprintf(h.env.Stdout, "Bootstrap token consumed.\n\nNew access link:\n%s\n\nActive Sessions: %d\n", c.Link, c.Sessions)
}

func (h *humanOutput) Shutdown(reason string) {
	fmt.Fprintf(h.env.Stderr, "Shutting down (%s)...\n", reason)
}

func (h *humanOutput) Exit(int) {}

func (h *humanOutput) Log(level, message string) {
	switch level {
	case webprotocol.LevelError:
		fmt.Fprintf(h.env.Stderr, "Error: %s\n", message)
	case webprotocol.LevelWarn:
		fmt.Fprintf(h.env.Stderr, "Warning: %s\n", message)
	default:
		fmt.Fprintf(h.env.Stderr, "%s\n", message)
	}
}

// jsonOutput writes only compact JSONL events to stdout. The human diagnostics
// for jsonl mode live in the CLI's own stderr logging (lifecycle logs and
// graceful-shutdown messages), never here.
type jsonOutput struct {
	writer *webprotocol.Writer
}

func (j *jsonOutput) Ready(r webprotocol.Ready) {
	_ = j.writer.Write(r)
}

func (j *jsonOutput) TokenMinted(m webprotocol.TokenMinted) {
	_ = j.writer.Write(m)
}

func (j *jsonOutput) TokenConsumed(c webprotocol.TokenConsumed) {
	_ = j.writer.Write(c)
}

func (j *jsonOutput) Shutdown(reason string) {
	_ = j.writer.Write(webprotocol.Shutdown{Type: webprotocol.EventShutdown, Reason: reason})
}

func (j *jsonOutput) Exit(code int) {
	_ = j.writer.Write(webprotocol.Exit{Type: webprotocol.EventExit, Code: code})
}

func (j *jsonOutput) Log(level, message string) {
	_ = j.writer.Write(webprotocol.Log{Type: webprotocol.EventLog, Level: level, Message: message})
}
