package ops

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/api"
)

// syncBuffer is a concurrency-safe writer for capturing RunWeb output while it
// runs in a separate goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startWebAsync runs RunWeb in the background and returns its result channel.
func startWebAsync(env Env, opts WebOptions) <-chan error {
	resCh := make(chan error, 1)
	go func() {
		resCh <- RunWeb(env, opts)
	}()
	return resCh
}

// waitWebDone fails the test unless RunWeb returns within timeout.
func waitWebDone(t *testing.T, resCh <-chan error, timeout time.Duration) error {
	t.Helper()
	select {
	case err := <-resCh:
		return err
	case <-time.After(timeout):
		t.Fatalf("RunWeb did not return within %s", timeout)
		return nil
	}
}

// assertStillRunning fails the test if RunWeb returns before wait elapses.
func assertStillRunning(t *testing.T, resCh <-chan error, wait time.Duration) {
	t.Helper()
	select {
	case err := <-resCh:
		t.Fatalf("RunWeb returned early: %v", err)
	case <-time.After(wait):
	}
}

// freePort reserves an ephemeral TCP port for the test server.
func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// probeSession performs the SPA's authenticated session probe.
func probeSession(port int, sid string) (int, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/api/auth/session", port), nil)
	if err != nil {
		return 0, err
	}
	req.AddCookie(&http.Cookie{Name: "df_session", Value: sid})
	resp, err := (&http.Client{Timeout: time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

// waitForSessionProbe blocks until the server answers an authenticated probe.
func waitForSessionProbe(t *testing.T, port int, sid string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if code, err := probeSession(port, sid); err == nil && code == http.StatusOK {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session probe never succeeded on port %d", port)
}

// TestRunWeb_StaysRunningAfterLastSubscriberCloses pins the shipped behavior:
// closing the last UI tab does not shut the server down. It runs until Q,
// Ctrl+C/SIGTERM, a lifecycle shutdown request, or a serve error.
func TestRunWeb_StaysRunningAfterLastSubscriberCloses(t *testing.T) {
	env, _ := webTestEnv(t)
	lifecycle := api.NewSessionManager()
	ch, unsub := lifecycle.Subscribe()

	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      freePort(t),
		Lifecycle: lifecycle,
	})

	time.Sleep(300 * time.Millisecond)
	unsub()
	_ = ch

	// Longer than the retired grace period would have needed to fire.
	assertStillRunning(t, resCh, 1*time.Second)

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

// TestRunWeb_NoStartupTimeout covers the removed startup window: a server that
// nobody has opened yet keeps waiting for a UI connection indefinitely.
func TestRunWeb_NoStartupTimeout(t *testing.T) {
	env, _ := webTestEnv(t)
	lifecycle := api.NewSessionManager()

	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      freePort(t),
		Lifecycle: lifecycle,
	})

	assertStillRunning(t, resCh, 1500*time.Millisecond)

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

// TestRunWeb_KeepsServingIdleAuthenticatedTab verifies that an open tab that
// sends no events (the event stream never connected) is still served after the
// retired grace period elapsed. This used to be the auto-close fallback path.
func TestRunWeb_KeepsServingIdleAuthenticatedTab(t *testing.T) {
	env, _ := webTestEnv(t)
	lifecycle := api.NewSessionManager()
	token, err := lifecycle.NewBootstrapToken()
	if err != nil {
		t.Fatalf("bootstrap token: %v", err)
	}
	sid, _, ok, err := lifecycle.ConsumeBootstrap(token)
	if err != nil || !ok {
		t.Fatalf("consume bootstrap: ok=%v err=%v", ok, err)
	}

	port := freePort(t)
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      port,
		Lifecycle: lifecycle,
	})

	waitForSessionProbe(t, port, sid)
	assertStillRunning(t, resCh, 1200*time.Millisecond)

	// The server must still answer after the idle window.
	if code, err := probeSession(port, sid); err != nil || code != http.StatusOK {
		t.Fatalf("idle probe: code=%d err=%v", code, err)
	}

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

// TestRunWeb_LogsLifecycleDiagnosticsAndOmitsAutoCloseBanner covers what the
// launcher relies on: the lifecycle logger is always installed so the
// per-session log records probes and subscriber changes, while the retired
// auto-close "Reopen within" hint is gone.
func TestRunWeb_LogsLifecycleDiagnosticsAndOmitsAutoCloseBanner(t *testing.T) {
	env, _ := webTestEnv(t)
	stdout := &syncBuffer{}
	stderr := &syncBuffer{}
	env.Stdout = stdout
	env.Stderr = stderr

	lifecycle := api.NewSessionManager()
	token, err := lifecycle.NewBootstrapToken()
	if err != nil {
		t.Fatalf("bootstrap token: %v", err)
	}
	sid, _, ok, err := lifecycle.ConsumeBootstrap(token)
	if err != nil || !ok {
		t.Fatalf("consume bootstrap: ok=%v err=%v", ok, err)
	}

	port := freePort(t)
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      port,
		Lifecycle: lifecycle,
	})

	waitForSessionProbe(t, port, sid)

	if !strings.Contains(stderr.String(), "session probe ok") {
		t.Errorf("server did not log the authenticated probe; stderr: %q", stderr.String())
	}
	if strings.Contains(stdout.String(), "Reopen within") {
		t.Errorf("banner must not advertise a reopen grace window; stdout: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Web UI at http://127.0.0.1:") {
		t.Errorf("banner must still print the UI URL; stdout: %q", stdout.String())
	}

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

// TestRunWeb_ShutsDownOnLifecycleSignal keeps the one remaining programmatic
// shutdown path covered: a lifecycle shutdown request (Q, signals, or an
// in-process caller) stops the server gracefully.
func TestRunWeb_ShutsDownOnLifecycleSignal(t *testing.T) {
	env, _ := webTestEnv(t)
	stderr := &syncBuffer{}
	env.Stderr = stderr

	lifecycle := api.NewSessionManager()
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      freePort(t),
		Lifecycle: lifecycle,
	})

	assertStillRunning(t, resCh, 200*time.Millisecond)
	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
	if !strings.Contains(stderr.String(), "Shutting down (") {
		t.Errorf("shutdown reason missing; stderr: %q", stderr.String())
	}
}

func TestRunWeb_OpenDocsOpensDocsBeforeUI(t *testing.T) {
	env, _ := webTestEnv(t)

	var mu sync.Mutex
	var opened []string
	bothOpened := make(chan struct{}, 1)
	record := func(url string) error {
		mu.Lock()
		opened = append(opened, url)
		done := len(opened) == 2
		mu.Unlock()
		if done {
			select {
			case bothOpened <- struct{}{}:
			default:
			}
		}
		return nil
	}

	lifecycle := api.NewSessionManager()
	resCh := startWebAsync(env, WebOptions{
		Port:      freePort(t),
		OpenDocs:  true,
		OpenURL:   record,
		Lifecycle: lifecycle,
	})

	select {
	case <-bothOpened:
	case <-time.After(5 * time.Second):
		t.Fatalf("browser was not opened twice; opened: %v", opened)
	}

	mu.Lock()
	docs, ui := opened[0], opened[1]
	mu.Unlock()
	if !strings.HasSuffix(docs, "/docs") {
		t.Errorf("first opened URL = %q, want the docs URL", docs)
	}
	if !strings.Contains(ui, "#bootstrap=") {
		t.Errorf("second opened URL = %q, want the bootstrap UI URL", ui)
	}

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

func TestRunWeb_EphemeralPort(t *testing.T) {
	env, _ := webTestEnv(t)
	stdout := &syncBuffer{}
	env.Stdout = stdout

	lifecycle := api.NewSessionManager()
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      0,
		Lifecycle: lifecycle,
	})

	deadline := time.Now().Add(5 * time.Second)
	for {
		if strings.Contains(stdout.String(), "Web UI at http://127.0.0.1:") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never printed its URL; stdout: %q", stdout.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	out := stdout.String()
	rest := out[strings.Index(out, "Web UI at http://127.0.0.1:")+len("Web UI at http://127.0.0.1:"):]
	portStr := rest
	if i := strings.IndexAny(portStr, "\n\r"); i >= 0 {
		portStr = portStr[:i]
	}
	if portStr == "" || portStr == "0" {
		t.Fatalf("expected a non-zero OS-assigned port, got %q", portStr)
	}

	lifecycle.BroadcastShutdown()
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
}

// waitForProtocolEvent parses the complete stdout lines collected so far and
// returns the first event of the given type. Every complete line must be JSON:
// the jsonl mode contract is that stdout is only the protocol stream.
func waitForProtocolEvent(t *testing.T, stdout *syncBuffer, eventType string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, line := range strings.Split(stdout.String(), "\n") {
			if line == "" {
				continue
			}
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("stdout line is not JSON: %q: %v", line, err)
			}
			if event["t"] == eventType {
				return event
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q event appeared; stdout: %q", eventType, stdout.String())
	return nil
}

func assertJSONLOnly(t *testing.T, stdout string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if line == "" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Errorf("stdout line is not JSON: %q: %v", line, err)
			continue
		}
		if _, ok := event["t"]; !ok {
			t.Errorf("stdout event has no t field: %q", line)
		}
	}
	if strings.Contains(stdout, "Serving:") || strings.Contains(stdout, "Web UI at ") {
		t.Errorf("jsonl stdout leaked the human banner: %q", stdout)
	}
}

func TestRunWeb_JSONLProtocol(t *testing.T) {
	env, _ := webTestEnv(t)
	stdout := &syncBuffer{}
	stderr := &syncBuffer{}
	env.Stdout = stdout
	env.Stderr = stderr

	stdinR, stdinW := io.Pipe()
	env.Stdin = stdinR
	t.Cleanup(func() {
		_ = stdinW.Close()
		_ = stdinR.Close()
	})

	lifecycle := api.NewSessionManager()
	port := freePort(t)
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      port,
		Lifecycle: lifecycle,
		Stdio:     "jsonl",
	})

	ready := waitForProtocolEvent(t, stdout, "ready")
	if got := ready["v"]; got != float64(1) {
		t.Errorf("ready.v = %v, want 1", got)
	}
	if got := ready["port"]; got != float64(port) {
		t.Errorf("ready.port = %v, want %d", got, port)
	}
	uiURL, _ := ready["url"].(string)
	if !strings.HasPrefix(uiURL, "http://127.0.0.1:") {
		t.Errorf("ready.url = %q", uiURL)
	}
	if got, _ := ready["docs"].(string); got != uiURL+"/docs" {
		t.Errorf("ready.docs = %q, want %q", got, uiURL+"/docs")
	}
	initialToken, _ := ready["token"].(string)
	if initialToken == "" {
		t.Fatal("ready.token is empty")
	}
	if got, _ := ready["link"].(string); got != uiURL+"/#bootstrap="+initialToken {
		t.Errorf("ready.link = %q", got)
	}
	if got := ready["sessions"]; got != float64(0) {
		t.Errorf("ready.sessions = %v, want 0", got)
	}

	if _, err := fmt.Fprintf(stdinW, "{\"t\":\"open\"}\n"); err != nil {
		t.Fatalf("write open command: %v", err)
	}
	minted := waitForProtocolEvent(t, stdout, "token.minted")
	mintedToken, _ := minted["token"].(string)
	if mintedToken == "" || mintedToken == initialToken {
		t.Errorf("token.minted.token = %q, want a different non-empty token", mintedToken)
	}
	if got, _ := minted["link"].(string); got != uiURL+"/#bootstrap="+mintedToken {
		t.Errorf("token.minted.link = %q", got)
	}
	if got := minted["sessions"]; got != float64(0) {
		t.Errorf("token.minted.sessions = %v, want 0", got)
	}

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/api/auth/bootstrap", port),
		"application/json",
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, mintedToken)),
	)
	if err != nil {
		t.Fatalf("bootstrap POST: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap POST status = %d: %s", resp.StatusCode, string(body))
	}

	consumed := waitForProtocolEvent(t, stdout, "token.consumed")
	replacement, _ := consumed["token"].(string)
	if replacement == "" || replacement == mintedToken {
		t.Errorf("token.consumed.token = %q, want a different replacement", replacement)
	}
	if got, _ := consumed["link"].(string); got != uiURL+"/#bootstrap="+replacement {
		t.Errorf("token.consumed.link = %q", got)
	}
	if got := consumed["sessions"]; got != float64(1) {
		t.Errorf("token.consumed.sessions = %v, want 1", got)
	}

	if _, err := fmt.Fprintf(stdinW, "{\"t\":\"shutdown\",\"reason\":\"test\"}\n"); err != nil {
		t.Fatalf("write shutdown command: %v", err)
	}
	shutdown := waitForProtocolEvent(t, stdout, "shutdown")
	if got, _ := shutdown["reason"].(string); got != "test" {
		t.Errorf("shutdown.reason = %q, want test", got)
	}
	exit := waitForProtocolEvent(t, stdout, "exit")
	if got := exit["code"]; got != float64(0) {
		t.Errorf("exit.code = %v, want 0", got)
	}

	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
	assertJSONLOnly(t, stdout.String())
}

func TestRunWeb_JSONLWarnsOnMalformedCommandsAndKeepsServing(t *testing.T) {
	env, _ := webTestEnv(t)
	stdout := &syncBuffer{}
	stderr := &syncBuffer{}
	env.Stdout = stdout
	env.Stderr = stderr

	stdinR, stdinW := io.Pipe()
	env.Stdin = stdinR
	t.Cleanup(func() {
		_ = stdinW.Close()
		_ = stdinR.Close()
	})

	lifecycle := api.NewSessionManager()
	resCh := startWebAsync(env, WebOptions{
		NoBrowser: true,
		Port:      freePort(t),
		Lifecycle: lifecycle,
		Stdio:     "jsonl",
	})

	waitForProtocolEvent(t, stdout, "ready")

	if _, err := fmt.Fprintf(stdinW, "not json\n{\"t\":\"nope\"}\n"); err != nil {
		t.Fatalf("write malformed commands: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for strings.Count(stdout.String(), `"t":"log"`) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("expected two log warnings; stdout: %q", stdout.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(stdout.String(), "invalid command JSON") {
		t.Errorf("missing malformed-JSON warning; stdout: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "unknown command type") {
		t.Errorf("missing unknown-command warning; stdout: %q", stdout.String())
	}
	assertStillRunning(t, resCh, 200*time.Millisecond)

	if _, err := fmt.Fprintf(stdinW, "{\"t\":\"shutdown\"}\n"); err != nil {
		t.Fatalf("write shutdown command: %v", err)
	}
	shutdown := waitForProtocolEvent(t, stdout, "shutdown")
	if got, _ := shutdown["reason"].(string); got != "stdio" {
		t.Errorf("shutdown.reason = %q, want the stdio default", got)
	}
	waitForProtocolEvent(t, stdout, "exit")
	if err := waitWebDone(t, resCh, 5*time.Second); err != nil {
		t.Fatalf("RunWeb: %v", err)
	}
	assertJSONLOnly(t, stdout.String())
}

func TestRunWeb_JSONLStartupErrorEmitsLogAndExit(t *testing.T) {
	env, _ := webTestEnv(t)
	stdout := &syncBuffer{}
	env.Stdout = stdout
	env.Project = func() (*Project, error) {
		return nil, errors.New("project unavailable")
	}

	err := RunWeb(env, WebOptions{NoBrowser: true, Stdio: "jsonl"})
	if err == nil || !strings.Contains(err.Error(), "project unavailable") {
		t.Fatalf("RunWeb error = %v, want the project error", err)
	}

	logEvent := waitForProtocolEvent(t, stdout, "log")
	if got, _ := logEvent["lvl"].(string); got != "error" {
		t.Errorf("startup log level = %q, want error", got)
	}
	if got, _ := logEvent["msg"].(string); !strings.Contains(got, "project unavailable") {
		t.Errorf("startup log message = %q", got)
	}
	exit := waitForProtocolEvent(t, stdout, "exit")
	if got := exit["code"]; got != float64(1) {
		t.Errorf("startup exit.code = %v, want 1", got)
	}
	assertJSONLOnly(t, stdout.String())
}
