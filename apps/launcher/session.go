// Platform-neutral session bookkeeping for the DecisionForge tray launcher.
//
// main_windows.go holds the Win32 wiring; everything in this file is plain Go
// so the scanner and the path-keyed registry are covered by `go test ./...` on
// Linux CI, where main_windows.go is not built at all.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/webprotocol"
)

// Registry of live launcher-managed sessions. The launcher owns at most one
// `dfcli web` child per canonical project directory. The slice is only mutated
// on the message-loop thread; the scanner goroutine reaches the individual
// sessions through their mutexes.
var (
	children    []*childSession
	nextChildID uint32
)

// childSession is one hidden `dfcli web` child the launcher started.
type childSession struct {
	id      uint32
	dir     string // canonical project directory, the registry key
	cmd     *exec.Cmd
	logFile *os.File
	start   time.Time
	done    chan struct{}

	// cmdStdin is the write end of the child's stdin pipe. The launcher writes
	// webprotocol.Command lines: open requests a fresh single-use bootstrap
	// link, shutdown asks for a graceful stop.
	cmdStdin *os.File
	stdinMu  sync.Mutex

	// links receives every URL minted in answer to an open command. The channel
	// is buffered so the stdout scanner never blocks on a click handler.
	links chan string

	mu sync.Mutex
	// port is the bound loopback port from the ready event.
	port int
	// uiURL is the plain UI URL from ready; empty until the child is serving.
	uiURL string
	// lastLink is the most recent bootstrap link (startup, minted, or
	// replacement). A click drains it because bootstrap tokens are single-use.
	lastLink string
	// ready reports that the ready event has been applied.
	ready bool
	// pendingOpen records a click that arrived while the child was booting;
	// ready fulfils it with the startup link.
	pendingOpen bool
	// openOnReady records that a user-started session should open its first
	// browser tab as soon as ready arrives.
	openOnReady   bool
	stopRequested bool
}

func newChildSession(id uint32, dir string) *childSession {
	return &childSession{
		id:    id,
		dir:   dir,
		start: time.Now(),
		done:  make(chan struct{}),
		links: make(chan string, 1),
	}
}

// uiURLValue returns the stored UI URL, or "" while the child is still booting.
func (c *childSession) uiURLValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.uiURL
}

// beginOpen starts a browser-open request. It clears any previous link (a
// single-use token is consumed once) and reports whether the session is
// already serving. While the child is still booting it records a pending open
// that the ready event fulfils with the startup link; the caller must not send
// an open command in that case, because the startup token is still live (the
// launcher starts the child with --no-browser).
func (c *childSession) beginOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastLink = ""
	// Drop an unconsumed link from an earlier click: tokens are single-use, so
	// reopening a stale one would land on an auth error.
	for {
		select {
		case <-c.links:
			continue
		default:
		}
		break
	}
	if c.ready {
		return true
	}
	c.pendingOpen = true
	return false
}

// setReady applies the ready event and reports true when a browser tab should
// open now: either a click arrived while booting or this is a user-started
// session. Both flags are consumed once.
func (c *childSession) setReady(r webprotocol.Ready) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.port = r.Port
	c.uiURL = r.URL
	c.lastLink = r.Link
	c.ready = true
	open := c.pendingOpen || c.openOnReady
	c.pendingOpen = false
	c.openOnReady = false
	return open
}

// setLink stores a bootstrap link. When offer is true it is also handed to a
// click handler already waiting on the links channel; the buffer keeps that
// non-blocking. token.consumed stores the replacement link without offering it:
// the click already used the token it was waiting for.
func (c *childSession) setLink(link string, offer bool) {
	c.mu.Lock()
	c.lastLink = link
	c.mu.Unlock()

	if !offer {
		return
	}
	select {
	case c.links <- link:
	default:
	}
}

// pendingOpenURL returns the best URL for a pending click: the freshest link if
// one arrived, else the plain UI URL.
func (c *childSession) pendingOpenURL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastLink != "" {
		return c.lastLink
	}
	return c.uiURL
}

// markStopping records that the launcher asked this session to shut down, so a
// non-zero exit during the shutdown window is not misreported as a startup
// failure.
func (c *childSession) markStopping() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopRequested = true
}

func (c *childSession) stopping() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stopRequested
}

// sendCommand writes one JSONL command to the child's stdin. A nil or closed
// pipe reports an error instead of panicking; the caller degrades to the plain
// UI URL.
func (c *childSession) sendCommand(command webprotocol.Command) error {
	data, err := json.Marshal(command)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	if c.cmdStdin == nil {
		return os.ErrClosed
	}
	_, err = c.cmdStdin.Write(data)
	return err
}

// canonicalDir returns the absolute, cleaned directory used as the registry
// key. On Windows the key is case-folded because NTFS is case-insensitive.
func canonicalDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return canonicalPathForOS(abs, runtime.GOOS), nil
}

// canonicalPathForOS canonicalizes an absolute path for an explicit platform.
// The platform parameter keeps the Windows rules testable on Linux CI.
func canonicalPathForOS(abs, goos string) string {
	if goos == "windows" {
		// Treat backslashes as separators regardless of the host OS, let
		// path.Clean collapse `.`/`..`, then restore the native separator and
		// fold case. A UNC/extended path starts with two backslashes that
		// path.Clean would collapse, so preserve the prefix explicitly.
		prefix := ""
		if strings.HasPrefix(abs, `\\`) {
			prefix = `\\`
			abs = abs[2:]
		}
		normalized := strings.ReplaceAll(abs, `\`, "/")
		cleaned := path.Clean(normalized)
		return prefix + strings.ToLower(strings.ReplaceAll(cleaned, "/", `\`))
	}
	return filepath.Clean(abs)
}

// findSessionByDir returns the running session for a project directory, or nil.
func findSessionByDir(dir string) *childSession {
	key, err := canonicalDir(dir)
	if err != nil {
		return nil
	}
	for _, child := range children {
		if child.dir == key {
			return child
		}
	}
	return nil
}

// findSessionByID returns the running session with the given launcher-local id.
func findSessionByID(id uint32) *childSession {
	for _, child := range children {
		if child.id == id {
			return child
		}
	}
	return nil
}

// removeChild drops a session from the registry and returns it, so the caller
// can report an early failure from its log. A missing id is a no-op.
func removeChild(id uint32) *childSession {
	for i, child := range children {
		if child.id != id {
			continue
		}
		children = append(children[:i], children[i+1:]...)
		return child
	}
	return nil
}

// ----------------------------------------------------------------------------
// stdout JSONL scanner.
// ----------------------------------------------------------------------------

// protocolHandlers receives decoded stdout events. Every callback runs on the
// stdout copy goroutine; handlers that touch a childSession must use its mutex.
type protocolHandlers struct {
	onReady              func(webprotocol.Ready)
	onTokenMinted        func(webprotocol.TokenMinted)
	onTokenConsumed      func(webprotocol.TokenConsumed)
	onShutdown           func(webprotocol.Shutdown)
	onLog                func(webprotocol.Log)
	onUnsupportedVersion func(version int)
}

// protocolScanner is an io.Writer that logs redacted protocol events while
// decoding complete JSONL lines from `dfcli web --stdio=jsonl`.
//
// Writes arrive from the os/exec stdout copy goroutine; the child-session
// callbacks may be consumed from the message-loop thread.
type protocolScanner struct {
	out      io.Writer
	handlers protocolHandlers

	mu      sync.Mutex
	partial []byte
}

func newProtocolScanner(out io.Writer, handlers protocolHandlers) *protocolScanner {
	return &protocolScanner{out: out, handlers: handlers}
}

// Write buffers stdout bytes and decodes complete lines. Only redacted events
// reach the session log: bootstrap tokens and links live in memory and must
// never be persisted to disk.
func (s *protocolScanner) Write(p []byte) (int, error) {
	var lines [][]byte
	s.mu.Lock()
	s.partial = append(s.partial, p...)
	for {
		idx := bytes.IndexByte(s.partial, '\n')
		if idx < 0 {
			break
		}
		line := append([]byte(nil), s.partial[:idx]...)
		s.partial = s.partial[idx+1:]
		lines = append(lines, line)
	}
	s.mu.Unlock()

	var writeErr error
	for _, line := range lines {
		if err := s.logLine(line); err != nil && writeErr == nil {
			writeErr = err
		}
		s.dispatch(line)
	}
	if writeErr != nil {
		return 0, writeErr
	}
	return len(p), nil
}

// logLine writes a protocol event to the diagnostic log with token-bearing
// fields removed. Malformed lines are omitted rather than persisted raw so a
// truncated secret-bearing frame cannot bypass redaction.
func (s *protocolScanner) logLine(line []byte) error {
	if s.out == nil {
		return nil
	}
	line = bytes.TrimRight(line, "\r")
	if len(bytes.TrimSpace(line)) == 0 {
		return nil
	}
	var event map[string]any
	if err := json.Unmarshal(line, &event); err == nil {
		delete(event, "token")
		delete(event, "link")
		redacted, err := json.Marshal(event)
		if err == nil {
			_, err = fmt.Fprintf(s.out, "%s\n", redacted)
			return err
		}
	}
	_, err := fmt.Fprintf(s.out, "[malformed protocol line omitted: %d bytes]\n", len(line))
	return err
}

// dispatch decodes one line by its t field. Unknown event types and malformed
// lines are ignored: the redacted line already reached the session log, and the
// launcher must not fail a session on a diagnostic it does not understand.
func (s *protocolScanner) dispatch(line []byte) {
	line = bytes.TrimRight(line, "\r")
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}

	var envelope struct {
		Type string `json:"t"`
	}
	if err := json.Unmarshal(line, &envelope); err != nil {
		return
	}

	switch envelope.Type {
	case webprotocol.EventReady:
		var event webprotocol.Ready
		if err := json.Unmarshal(line, &event); err != nil {
			return
		}
		if event.Version != webprotocol.Version {
			if s.out != nil {
				fmt.Fprintf(s.out, "launcher: unsupported protocol version %d (expected %d)\n", event.Version, webprotocol.Version)
			}
			if s.handlers.onUnsupportedVersion != nil {
				s.handlers.onUnsupportedVersion(event.Version)
			}
			return
		}
		if s.handlers.onReady != nil {
			s.handlers.onReady(event)
		}
	case webprotocol.EventTokenMinted:
		var event webprotocol.TokenMinted
		if err := json.Unmarshal(line, &event); err != nil {
			return
		}
		if s.handlers.onTokenMinted != nil {
			s.handlers.onTokenMinted(event)
		}
	case webprotocol.EventTokenConsumed:
		var event webprotocol.TokenConsumed
		if err := json.Unmarshal(line, &event); err != nil {
			return
		}
		if s.handlers.onTokenConsumed != nil {
			s.handlers.onTokenConsumed(event)
		}
	case webprotocol.EventShutdown:
		var event webprotocol.Shutdown
		if err := json.Unmarshal(line, &event); err != nil {
			return
		}
		if s.handlers.onShutdown != nil {
			s.handlers.onShutdown(event)
		}
	case webprotocol.EventLog:
		var event webprotocol.Log
		if err := json.Unmarshal(line, &event); err != nil {
			return
		}
		if s.handlers.onLog != nil {
			s.handlers.onLog(event)
		}
	}
}
