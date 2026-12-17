// Package ops implements the CLI command operations (init, list, lint, create,
// edit, web) over the ADR and config packages.
package ops

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func webTestEnv(t *testing.T) (Env, string) {
	t.Helper()
	root, orgDir := setupProject(t)
	return Env{
		Stdin:        &bytes.Buffer{},
		Stdout:       &bytes.Buffer{},
		Stderr:       &bytes.Buffer{},
		EditorRunner: func(c *exec.Cmd) error { return nil },
		IsTTY:        func() bool { return false },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		Project:      projectFor(orgDir),
	}, root
}

// fetchUntilReady GETs url until the server answers or the deadline passes.
// RunWeb starts asynchronously, so a fixed sleep races on loaded machines.
func fetchUntilReady(t *testing.T, url string) *http.Response {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			return resp
		}
		lastErr = err
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("server not ready at %s: %v", url, lastErr)
	return nil
}

func TestRunWeb_ServesAngularSPA(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	env, _ := webTestEnv(t)
	go func() {
		_ = RunWeb(env, WebOptions{NoBrowser: true, Port: port})
	}()

	resp := fetchUntilReady(t, fmt.Sprintf("http://127.0.0.1:%d/", port))
	defer resp.Body.Close()

	buf := &bytes.Buffer{}
	buf.ReadFrom(resp.Body)
	body := buf.String()

	if body == "DecisionForge Web UI" {
		t.Error("H1 BUG: web server serves stub text instead of Angular SPA")
	}
	if !strings.Contains(body, "<!DOCTYPE html>") && !strings.Contains(body, "<html") {
		t.Errorf("expected Angular SPA HTML, got: %q", body[:min(200, len(body))])
	}
}

func TestRunWeb_SettingsEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	env, _ := webTestEnv(t)
	go func() {
		_ = RunWeb(env, WebOptions{NoBrowser: true, Port: port})
	}()

	resp := fetchUntilReady(t, fmt.Sprintf("http://127.0.0.1:%d/assets/settings.json", port))
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("settings.json status = %d, want 200", resp.StatusCode)
	}

	buf := &bytes.Buffer{}
	buf.ReadFrom(resp.Body)
	body := buf.String()
	if !strings.Contains(body, "apiBaseUrl") {
		t.Errorf("settings.json missing apiBasePath: %q", body)
	}
}

func TestRunList_NOColor(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "color-adr", "11111111-1111-4111-8111-111111111111", "Color ADR", "accepted", "2026-06-01")

	t.Setenv("NO_COLOR", "1")

	stdout := &bytes.Buffer{}
	orgDirFull := orgDir
	env := Env{
		Stdin:  &bytes.Buffer{},
		Stdout: stdout,
		Stderr: &bytes.Buffer{},
		IsTTY:  func() bool { return true },
		StdoutIsTTY: func() bool {
			if os.Getenv("NO_COLOR") != "" {
				return false
			}
			return true
		},
		StderrIsTTY: func() bool { return false },
		Project:     projectFor(orgDirFull),
	}

	_ = RunList(env, ListOptions{Format: "table"})

	output := stdout.String()
	if strings.Contains(output, "\033[") {
		t.Error("M1 BUG: NO_COLOR=1 but ANSI codes still emitted")
	}
}

func TestRunList_PipedStdout(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "pipe-adr", "11111111-1111-4111-8111-111111111111", "Pipe ADR", "accepted", "2026-06-01")

	stdout := &bytes.Buffer{}
	orgDirFull := orgDir
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      stdout,
		Stderr:      &bytes.Buffer{},
		IsTTY:       func() bool { return true },
		StdoutIsTTY: func() bool { return false },
		Project:     projectFor(orgDirFull),
	}

	_ = RunList(env, ListOptions{Format: "table"})

	output := stdout.String()
	if strings.Contains(output, "\033[") {
		t.Error("M1 BUG: StdoutIsTTY=false but ANSI codes still emitted")
	}
}

func TestRunLint_NOColor(t *testing.T) {
	_, orgDir := setupProject(t)
	content := "---\nid: \"11111111-1111-4111-8111-111111111111\"\ntitle: \"Bad ADR\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(orgDir+"/bad-adr_11111111-1111-4111-8111-111111111111.md", []byte(content), 0644)

	t.Setenv("NO_COLOR", "1")

	stderr := &bytes.Buffer{}
	orgDirFull := orgDir
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      &bytes.Buffer{},
		Stderr:      stderr,
		IsTTY:       func() bool { return true },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool {
			if os.Getenv("NO_COLOR") != "" {
				return false
			}
			return true
		},
		Project: projectFor(orgDirFull),
	}

	_ = RunLint(env, LintOptions{})

	output := stderr.String()
	if strings.Contains(output, "\033[") {
		t.Error("M1 BUG: NO_COLOR=1 but ANSI codes still emitted in lint output")
	}
}

func TestRunCreate_ProjectCalledOnce(t *testing.T) {
	_, orgDir := setupProject(t)

	var orgCallCount int32
	orgDirFull := orgDir
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      &bytes.Buffer{},
		Stderr:      &bytes.Buffer{},
		IsTTY:       func() bool { return false },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool { return false },
		Project: func() (*Project, error) {
			atomic.AddInt32(&orgCallCount, 1)
			return projectFor(orgDirFull)()
		},
	}

	_ = RunCreate(env, CreateOptions{
		Title:    "Test",
		Template: "Default ADR template",
		NoEdit:   true,
	})

	count := atomic.LoadInt32(&orgCallCount)
	if count > 1 {
		t.Errorf("L1 BUG: env.Project() called %d times, want 1", count)
	}
}

func TestRunList_ProjectCalledOnce(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "test-adr", "11111111-1111-4111-8111-111111111111", "Test ADR", "accepted", "2026-06-01")

	var orgCallCount int32
	orgDirFull := orgDir
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      &bytes.Buffer{},
		Stderr:      &bytes.Buffer{},
		IsTTY:       func() bool { return false },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool { return false },
		Project: func() (*Project, error) {
			atomic.AddInt32(&orgCallCount, 1)
			return projectFor(orgDirFull)()
		},
	}

	_ = RunList(env, ListOptions{Format: "table"})

	count := atomic.LoadInt32(&orgCallCount)
	if count > 1 {
		t.Errorf("L1 BUG: env.Project() called %d times, want 1", count)
	}
}

func TestRunEdit_ProjectCalledOnce(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "edit-test", "8a0de2ea-df9c-42b1-9d8f-a018989b425f", "Edit Test", "accepted", "2026-06-01")

	var orgCallCount int32
	orgDirFull := orgDir
	env := Env{
		Stdin:        &bytes.Buffer{},
		Stdout:       &bytes.Buffer{},
		Stderr:       &bytes.Buffer{},
		IsTTY:        func() bool { return false },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		EditorRunner: func(c *exec.Cmd) error { return nil },
		Project: func() (*Project, error) {
			atomic.AddInt32(&orgCallCount, 1)
			return projectFor(orgDirFull)()
		},
	}

	_ = RunEdit(env, EditOptions{Prefix: "8a", NoLint: true})

	count := atomic.LoadInt32(&orgCallCount)
	if count > 1 {
		t.Errorf("L1 BUG: env.Project() called %d times, want 1", count)
	}
}

func TestRunLint_ProjectCalledOnce(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "test-adr", "11111111-1111-4111-8111-111111111111", "Test ADR", "accepted", "2026-06-01")

	var orgCallCount int32
	orgDirFull := orgDir
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      &bytes.Buffer{},
		Stderr:      &bytes.Buffer{},
		IsTTY:       func() bool { return false },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool { return false },
		Project: func() (*Project, error) {
			atomic.AddInt32(&orgCallCount, 1)
			return projectFor(orgDirFull)()
		},
	}

	_ = RunLint(env, LintOptions{})

	count := atomic.LoadInt32(&orgCallCount)
	if count > 1 {
		t.Errorf("L1 BUG: env.Project() called %d times, want 1", count)
	}
}

func waitForBootstrapCookie(t *testing.T, env Env, baseURL string) string {
	t.Helper()
	stdout, ok := env.Stdout.(*bytes.Buffer)
	if !ok {
		t.Fatalf("stdout is not *bytes.Buffer")
	}
	re := regexp.MustCompile(`#bootstrap=([A-Za-z0-9_-]+)`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m := re.FindStringSubmatch(stdout.String())
		if len(m) == 2 {
			body := strings.NewReader(fmt.Sprintf("{\"token\":%q}", m[1]))
			resp, err := http.Post(baseURL+"/api/auth/bootstrap", "application/json", body)
			if err != nil {
				t.Fatalf("bootstrap: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatalf("bootstrap status = %d", resp.StatusCode)
			}
			cookie := resp.Header.Get("Set-Cookie")
			if cookie == "" {
				t.Fatalf("missing session cookie")
			}
			return strings.Split(cookie, ";")[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("bootstrap token not found in output: %s", stdout.String())
	return ""
}

func TestRunWeb_AdrAPIRoutable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	env, _ := webTestEnv(t)

	go func() {
		_ = RunWeb(env, WebOptions{NoBrowser: true, Port: port})
	}()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cookie := waitForBootstrapCookie(t, env, baseURL)

	// GET /adrs => 200
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/adrs", nil)
	req.Header.Set("Cookie", cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET adrs: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("list ADRs status = %d, want 200", resp.StatusCode)
	}

	// GET /health => 200 (public)
	resp, err = http.Get(baseURL + "/api/health")
	if err != nil {
		t.Fatalf("GET health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("health status = %d, want 200", resp.StatusCode)
	}

	// The removed org/versioned surface must stay gone.
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/20260730/orgs/x/adrs", baseURL), nil)
	req.Header.Set("Cookie", cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET old org path: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("old org path status = %d, want 404", resp.StatusCode)
	}
}

func TestRunWeb_ExplicitDefaultPortTaken(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:4300")
	if err != nil {
		t.Skipf("port 4300 already in use: %v", err)
	}
	defer blocker.Close()

	env, _ := webTestEnv(t)

	err = RunWeb(env, WebOptions{
		NoBrowser: true,
		Port:      4300,
	})
	if err == nil {
		t.Fatal("L2 BUG: expected error when explicit default port is taken")
	}
	if !strings.Contains(err.Error(), "listen") {
		t.Errorf("error = %q, want listen error", err.Error())
	}
}
