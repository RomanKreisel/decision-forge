//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/webprotocol"
)

// TestLauncherSessionProtocolAgainstRealChild is the Windows-only integration
// test for the tray session lifecycle. It builds a real dfcli.exe, starts it
// through startSession (the same code the tray uses), waits for the ready
// event, exercises the open command, and shuts the session down through
// stopAllChildren.
//
// mainHwnd stays 0 so the test does not post a window message or open a real
// browser. The assertions instead prove the state the tray handler acts on:
// ready consumed openOnReady and left the startup link available, and the
// protocol commands produced token.minted, token.consumed, shutdown, and exit
// in the session log.
func TestLauncherSessionProtocolAgainstRealChild(t *testing.T) {
	// Keep every launcher side effect inside the test: no real keychain, no
	// real launcher state file, no real per-session log directory.
	t.Setenv("DF_SECRET_STORE", "memory")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	dfcli := buildDfcliForLauncherTest(t)

	previousChildren := children
	previousNextID := nextChildID
	previousDfcliPath := dfcliPath
	previousRecents := recents
	previousUIMode := uiMode
	previousHwnd := mainHwnd
	children = nil
	nextChildID = 0
	dfcliPath = dfcli
	mainHwnd = 0

	var child *childSession
	t.Cleanup(func() {
		if child != nil {
			select {
			case <-child.done:
			default:
				if child.cmd != nil && child.cmd.Process != nil {
					_ = child.cmd.Process.Kill()
				}
				select {
				case <-child.done:
				case <-time.After(5 * time.Second):
				}
			}
		}
		children = previousChildren
		nextChildID = previousNextID
		dfcliPath = previousDfcliPath
		recents = previousRecents
		uiMode = previousUIMode
		mainHwnd = previousHwnd
	})

	projectDir := t.TempDir()
	initCmd := exec.Command(dfcli, "init")
	initCmd.Dir = projectDir
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("dfcli init: %v\n%s", err, out)
	}

	startSession(projectDir)

	child = findSessionByDir(projectDir)
	if child == nil {
		t.Fatal("startSession did not register a session for the project")
	}

	ready := waitForLauncherReady(t, child)
	if ready.Port <= 0 {
		t.Errorf("ready.port = %d, want a bound port", ready.Port)
	}
	if !strings.HasPrefix(ready.URL, "http://127.0.0.1:") {
		t.Errorf("ready.url = %q, want a loopback URL", ready.URL)
	}
	if !strings.Contains(ready.Link, "#bootstrap=") {
		t.Errorf("ready.link = %q, want a bootstrap link", ready.Link)
	}

	child.mu.Lock()
	openOnReady := child.openOnReady
	pendingOpen := child.pendingOpen
	child.mu.Unlock()
	if openOnReady {
		t.Error("ready did not consume openOnReady; the first tray tab would never open")
	}
	if pendingOpen {
		t.Error("ready left a pending open behind")
	}
	if got := child.pendingOpenURL(); got != ready.Link {
		t.Errorf("pendingOpenURL = %q, want the startup link %q", got, ready.Link)
	}

	// This is the serving-click path: beginOpen reports the session is ready,
	// and the launcher sends the open command instead of reusing a stale link.
	if !child.beginOpen() {
		t.Fatal("beginOpen reported the session as not serving after ready")
	}
	if err := child.sendCommand(webprotocol.Command{Type: webprotocol.CommandOpen}); err != nil {
		t.Fatalf("send open command: %v", err)
	}

	var minted string
	select {
	case minted = <-child.links:
	case <-time.After(10 * time.Second):
		t.Fatalf("no token.minted link arrived; log:\n%s", readLauncherLog(t, child))
	}
	if !strings.Contains(minted, "#bootstrap=") {
		t.Errorf("minted link = %q, want a bootstrap link", minted)
	}

	// Drive the same bootstrap exchange a browser tab would: the CLI reports
	// token.consumed, and the launcher scanner must store the replacement link.
	_, token, ok := strings.Cut(minted, "#bootstrap=")
	if !ok || token == "" {
		t.Fatalf("minted link %q has no bootstrap token", minted)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(
		ready.URL+"/api/auth/bootstrap",
		"application/json",
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)),
	)
	if err != nil {
		t.Fatalf("bootstrap POST: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap POST status = %d: %s", resp.StatusCode, body)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		child.mu.Lock()
		lastLink := child.lastLink
		child.mu.Unlock()
		if lastLink != "" && lastLink != minted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("token.consumed did not replace the minted link; log:\n%s", readLauncherLog(t, child))
		}
		time.Sleep(25 * time.Millisecond)
	}

	stopAllChildren()
	select {
	case <-child.done:
	case <-time.After(10 * time.Second):
		t.Fatal("child did not exit after stopAllChildren")
	}

	if child.cmd.ProcessState == nil {
		t.Fatal("child process state is nil after exit")
	}
	if code := child.cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("child exit code = %d, want 0", code)
	}

	logText := readLauncherLog(t, child)
	for _, want := range []string{
		`"t":"ready"`,
		`"t":"token.minted"`,
		`"t":"token.consumed"`,
		`"t":"shutdown"`,
		`"t":"exit"`,
		`"reason":"launcher"`,
	} {
		if !strings.Contains(logText, want) {
			t.Errorf("session log does not contain %s:\n%s", want, logText)
		}
	}
	for _, secret := range []string{"#bootstrap=", `"token"`, `"link"`} {
		if strings.Contains(logText, secret) {
			t.Errorf("session log persisted bootstrap secret %s:\n%s", secret, logText)
		}
	}
}

func waitForLauncherReady(t *testing.T, child *childSession) webprotocol.Ready {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		child.mu.Lock()
		ready := child.ready
		event := webprotocol.Ready{
			Port: child.port,
			URL:  child.uiURL,
			Link: child.lastLink,
		}
		child.mu.Unlock()
		if ready {
			return event
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("ready event did not arrive; log:\n%s", readLauncherLog(t, child))
	return webprotocol.Ready{}
}

func readLauncherLog(t *testing.T, child *childSession) string {
	t.Helper()
	if child == nil || child.logFile == nil {
		return "(no log file)"
	}
	data, err := os.ReadFile(child.logFile.Name())
	if err != nil {
		return "(could not read log: " + err.Error() + ")"
	}
	return string(data)
}

// buildDfcliForLauncherTest builds the real CLI into a temp directory so the
// integration test does not depend on a previously built ./dfcli.exe. The
// launcher expects the CLI next to it; the test sets the dfcliPath global to
// the built binary instead.
func buildDfcliForLauncherTest(t *testing.T) string {
	t.Helper()

	repoRoot, err := launcherRepoRoot()
	if err != nil {
		t.Fatalf("locate repository root: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "dfcli.exe")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./apps/cli")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build dfcli for launcher test: %v\n%s", err, out)
	}

	// Fail before startSession can show a blocking message box on a broken
	// binary.
	if out, err := exec.Command(binary, "--version").CombinedOutput(); err != nil {
		t.Fatalf("built dfcli is not runnable: %v\n%s", err, out)
	}
	return binary
}

func launcherRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}
