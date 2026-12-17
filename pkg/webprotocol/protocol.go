// Package webprotocol defines the bidirectional newline-delimited JSON (JSONL)
// control protocol for `dfcli web --stdio=jsonl` and its Windows launcher.
//
// Events travel from the CLI to the launcher on stdout; commands travel from
// the launcher to the CLI on stdin. Both sides import this package so the
// schema, the compact encoding, and the protocol version cannot drift.
package webprotocol

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"sync"
)

// Version is the protocol version carried by every ready event. A consumer
// must reject a ready event whose version it does not understand.
const Version = 1

// Event types written to stdout.
const (
	EventReady         = "ready"
	EventTokenMinted   = "token.minted"
	EventTokenConsumed = "token.consumed"
	EventShutdown      = "shutdown"
	EventExit          = "exit"
	EventLog           = "log"
)

// Command types read from stdin.
const (
	CommandOpen     = "open"
	CommandShutdown = "shutdown"
)

// Log levels carried by log events.
const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Ready is the startup event. It reports the bound port, the plain UI and docs
// URLs, the initial single-use bootstrap token and link, and the active
// session count. It is the version handshake: consumers reject versions they
// do not understand.
type Ready struct {
	Type     string `json:"t"`
	Version  int    `json:"v"`
	Port     int    `json:"port"`
	URL      string `json:"url"`
	Docs     string `json:"docs"`
	Token    string `json:"token"`
	Link     string `json:"link"`
	Sessions int    `json:"sessions"`
}

// TokenMinted reports a fresh single-use bootstrap token and link. It answers
// an open command.
type TokenMinted struct {
	Type     string `json:"t"`
	Token    string `json:"token"`
	Link     string `json:"link"`
	Sessions int    `json:"sessions"`
}

// TokenConsumed reports a successful bootstrap exchange and the replacement
// token that is now live. The token that was just consumed is never echoed.
type TokenConsumed struct {
	Type     string `json:"t"`
	Token    string `json:"token"`
	Link     string `json:"link"`
	Sessions int    `json:"sessions"`
}

// Shutdown reports that the server is about to drain. It is written before the
// lifecycle shutdown broadcast and the HTTP drain.
type Shutdown struct {
	Type   string `json:"t"`
	Reason string `json:"reason"`
}

// Exit is the final event. Code is 0 after a clean drain and 1 after a startup
// or serve error.
type Exit struct {
	Type string `json:"t"`
	Code int    `json:"code"`
}

// Log carries a diagnostic that is not part of the human banner. In JSONL mode
// these replace the warning and error lines that human mode writes to stderr.
type Log struct {
	Type    string `json:"t"`
	Level   string `json:"lvl"`
	Message string `json:"msg"`
}

// Command is one stdin instruction. Reason is only meaningful for shutdown and
// is omitted from the JSON when empty (an open command is exactly {"t":"open"}).
type Command struct {
	Type   string `json:"t"`
	Reason string `json:"reason,omitempty"`
}

// Writer serializes events as compact JSON lines. It holds a mutex so
// concurrent writers cannot interleave bytes, and it never buffers: a reader
// waiting for ready sees it immediately.
type Writer struct {
	mu sync.Mutex
	w  io.Writer
}

// NewWriter returns a Writer that emits one JSON object per line to w.
func NewWriter(w io.Writer) *Writer {
	return &Writer{w: w}
}

// Write marshals event as compact JSON, appends a newline, and writes it in a
// single call.
func (w *Writer) Write(event any) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.w == nil {
		return io.ErrClosedPipe
	}
	_, err = w.w.Write(data)
	return err
}

// ErrEmptyCommand reports a blank command line.
var ErrEmptyCommand = errors.New("empty command")

// ErrUnknownCommand reports a well-formed command with an unsupported type.
var ErrUnknownCommand = errors.New("unknown command type")

// ParseCommand decodes one stdin line. Unknown command types wrap
// ErrUnknownCommand so callers can distinguish them from malformed JSON; both
// are recoverable and the server keeps serving.
func ParseCommand(line []byte) (Command, error) {
	line = bytes.TrimRight(line, "\r\n")
	if len(bytes.TrimSpace(line)) == 0 {
		return Command{}, ErrEmptyCommand
	}

	var cmd Command
	if err := json.Unmarshal(line, &cmd); err != nil {
		return Command{}, fmt.Errorf("invalid command JSON: %w", err)
	}
	if cmd.Type == "" {
		return Command{}, errors.New("missing command type")
	}

	switch cmd.Type {
	case CommandOpen, CommandShutdown:
		return cmd, nil
	default:
		return Command{}, fmt.Errorf("%w: %q", ErrUnknownCommand, cmd.Type)
	}
}
