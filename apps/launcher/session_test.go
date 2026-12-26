package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/webprotocol"
)

// protocolRecorder captures scanner callbacks in order.
type protocolRecorder struct {
	mu          sync.Mutex
	ready       []webprotocol.Ready
	minted      []webprotocol.TokenMinted
	consumed    []webprotocol.TokenConsumed
	shutdown    []webprotocol.Shutdown
	logs        []webprotocol.Log
	unsupported []int
}

func (r *protocolRecorder) onReady(event webprotocol.Ready) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ready = append(r.ready, event)
}

func (r *protocolRecorder) onTokenMinted(event webprotocol.TokenMinted) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.minted = append(r.minted, event)
}

func (r *protocolRecorder) onTokenConsumed(event webprotocol.TokenConsumed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.consumed = append(r.consumed, event)
}

func (r *protocolRecorder) onShutdown(event webprotocol.Shutdown) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.shutdown = append(r.shutdown, event)
}

func (r *protocolRecorder) onLog(event webprotocol.Log) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.logs = append(r.logs, event)
}

func (r *protocolRecorder) onUnsupportedVersion(version int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unsupported = append(r.unsupported, version)
}

func (r *protocolRecorder) handlers() protocolHandlers {
	return protocolHandlers{
		onReady:              r.onReady,
		onTokenMinted:        r.onTokenMinted,
		onTokenConsumed:      r.onTokenConsumed,
		onShutdown:           r.onShutdown,
		onLog:                r.onLog,
		onUnsupportedVersion: r.onUnsupportedVersion,
	}
}

func readyLine(port int, token, link string) string {
	return `{"t":"ready","v":1,"port":` + strconv.Itoa(port) + `,"url":"http://127.0.0.1:` + strconv.Itoa(port) +
		`","docs":"http://127.0.0.1:` + strconv.Itoa(port) + `/docs","token":"` + token +
		`","link":"` + link + `","sessions":0}` + "\n"
}

func TestProtocolScannerParsesReadyAcrossPartialWrites(t *testing.T) {
	var log bytes.Buffer
	rec := &protocolRecorder{}
	scanner := newProtocolScanner(&log, rec.handlers())

	input := readyLine(54321, "initial", "http://127.0.0.1:54321/#bootstrap=initial")
	// Split mid-JSON to prove partial lines are buffered, not decoded early.
	for _, chunk := range []string{
		input[:20],
		input[20:55],
		input[55:],
	} {
		if _, err := scanner.Write([]byte(chunk)); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}

	if len(rec.ready) != 1 {
		t.Fatalf("ready callbacks = %d, want 1", len(rec.ready))
	}
	got := rec.ready[0]
	if got.Version != webprotocol.Version || got.Port != 54321 {
		t.Errorf("ready = %+v, want version 1 port 54321", got)
	}
	if got.URL != "http://127.0.0.1:54321" {
		t.Errorf("ready URL = %q", got.URL)
	}
	if got.Link != "http://127.0.0.1:54321/#bootstrap=initial" {
		t.Errorf("ready link = %q", got.Link)
	}
	if strings.Contains(log.String(), "#bootstrap=") || strings.Contains(log.String(), `"token"`) || strings.Contains(log.String(), `"link"`) {
		t.Errorf("session log persisted a bootstrap secret: %q", log.String())
	}
	if !strings.Contains(log.String(), `"t":"ready"`) || !strings.Contains(log.String(), `"port":54321`) {
		t.Errorf("session log lost the redacted ready event: %q", log.String())
	}
	if len(rec.minted) != 0 {
		t.Errorf("minted callbacks = %v, want none", rec.minted)
	}
}

func TestProtocolScannerParsesMintedAndConsumedLinksAmongLifecycleNoise(t *testing.T) {
	var log bytes.Buffer
	rec := &protocolRecorder{}
	scanner := newProtocolScanner(&log, rec.handlers())

	input := strings.Join([]string{
		readyLine(41000, "initial", "http://127.0.0.1:41000/#bootstrap=initial"),
		`{"t":"token.minted","token":"fresh-token","link":"http://127.0.0.1:41000/#bootstrap=fresh-token","sessions":0}`,
		`{"t":"log","lvl":"info","msg":"lifecycle: session probe ok"}`,
		`{"t":"token.consumed","token":"replacement-token","link":"http://127.0.0.1:41000/#bootstrap=replacement-token","sessions":1}`,
		`{"t":"token.minted","token":"second-token","link":"http://127.0.0.1:41000/#bootstrap=second-token","sessions":1}`,
		"",
	}, "\n")

	if _, err := scanner.Write([]byte(input)); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if len(rec.ready) != 1 || rec.ready[0].Port != 41000 {
		t.Errorf("ready callbacks = %+v, want one for port 41000", rec.ready)
	}
	wantMinted := []string{
		"http://127.0.0.1:41000/#bootstrap=fresh-token",
		"http://127.0.0.1:41000/#bootstrap=second-token",
	}
	if len(rec.minted) != len(wantMinted) {
		t.Fatalf("minted callbacks = %+v, want %v", rec.minted, wantMinted)
	}
	for i := range wantMinted {
		if rec.minted[i].Link != wantMinted[i] {
			t.Errorf("minted[%d].Link = %q, want %q", i, rec.minted[i].Link, wantMinted[i])
		}
	}
	if len(rec.consumed) != 1 || rec.consumed[0].Token != "replacement-token" {
		t.Errorf("consumed callbacks = %+v", rec.consumed)
	}
	if len(rec.logs) != 1 || rec.logs[0].Level != webprotocol.LevelInfo {
		t.Errorf("log callbacks = %+v", rec.logs)
	}
	for _, want := range []string{`"t":"token.minted"`, `"t":"token.consumed"`, `"t":"log"`} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("redacted log missing %s: %q", want, log.String())
		}
	}
	if strings.Contains(log.String(), "#bootstrap=") || strings.Contains(log.String(), `"token"`) || strings.Contains(log.String(), `"link"`) {
		t.Errorf("session log persisted bootstrap secrets: %q", log.String())
	}
}

func TestProtocolScannerBuffersPartialJSONLines(t *testing.T) {
	var log bytes.Buffer
	rec := &protocolRecorder{}
	scanner := newProtocolScanner(&log, rec.handlers())

	line := `{"t":"token.minted","token":"fresh","link":"http://127.0.0.1:41000/#bootstrap=fresh","sessions":0}`
	if _, err := scanner.Write([]byte(line[:15])); err != nil {
		t.Fatalf("Write first half: %v", err)
	}
	if len(rec.minted) != 0 {
		t.Fatalf("decoded an incomplete line: %+v", rec.minted)
	}
	if _, err := scanner.Write([]byte(line[15:] + "\n")); err != nil {
		t.Fatalf("Write second half: %v", err)
	}
	if len(rec.minted) != 1 || rec.minted[0].Token != "fresh" {
		t.Errorf("minted callbacks = %+v, want one fresh token", rec.minted)
	}
}

func TestProtocolScannerIgnoresUnknownAndMalformedLines(t *testing.T) {
	var log bytes.Buffer
	rec := &protocolRecorder{}
	scanner := newProtocolScanner(&log, rec.handlers())

	input := "{\"t\":\"mystery\",\"x\":1}\nnot json\n\n"
	if _, err := scanner.Write([]byte(input)); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if len(rec.ready)+len(rec.minted)+len(rec.consumed)+len(rec.shutdown)+len(rec.logs) != 0 {
		t.Errorf("unknown/malformed lines produced callbacks: %+v", rec)
	}
	if strings.Contains(log.String(), "not json") || !strings.Contains(log.String(), "malformed protocol line omitted") {
		t.Errorf("log = %q, want malformed line omitted", log.String())
	}
	if !strings.Contains(log.String(), `"t":"mystery"`) {
		t.Errorf("log = %q, want redacted unknown event", log.String())
	}
}

func TestProtocolScannerRejectsUnsupportedVersion(t *testing.T) {
	var log bytes.Buffer
	rec := &protocolRecorder{}
	scanner := newProtocolScanner(&log, rec.handlers())

	input := `{"t":"ready","v":2,"port":41000,"url":"http://127.0.0.1:41000","docs":"http://127.0.0.1:41000/docs","token":"initial","link":"http://127.0.0.1:41000/#bootstrap=initial","sessions":0}` + "\n"
	if _, err := scanner.Write([]byte(input)); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if len(rec.ready) != 0 {
		t.Errorf("unsupported ready was applied: %+v", rec.ready)
	}
	if len(rec.unsupported) != 1 || rec.unsupported[0] != 2 {
		t.Errorf("unsupported callbacks = %v, want [2]", rec.unsupported)
	}
	if !strings.Contains(log.String(), "launcher: unsupported protocol version 2 (expected 1)") {
		t.Errorf("log = %q, want the version mismatch line", log.String())
	}
	if strings.Contains(log.String(), "#bootstrap=") || strings.Contains(log.String(), `"token"`) || strings.Contains(log.String(), `"link"`) {
		t.Errorf("unsupported ready leaked bootstrap secrets to the log: %q", log.String())
	}
}

func TestChildSessionBootingClickDefersToReady(t *testing.T) {
	child := newChildSession(1, `C:\project`)

	if child.beginOpen() {
		t.Fatal("beginOpen reported serving before ready")
	}
	if !child.pendingOpen {
		t.Fatal("beginOpen did not record the pending open")
	}
	link := "http://127.0.0.1:4000/#bootstrap=startup"
	if !child.setReady(webprotocol.Ready{URL: "http://127.0.0.1:4000", Port: 4000, Link: link}) {
		t.Fatal("setReady did not fulfil the pending open")
	}
	if child.pendingOpen {
		t.Error("setReady left pendingOpen set")
	}
	if got := child.pendingOpenURL(); got != link {
		t.Errorf("pendingOpenURL = %q, want the startup link", got)
	}
	if got := child.port; got != 4000 {
		t.Errorf("port = %d, want 4000", got)
	}
}

func TestChildSessionUserStartedSessionOpensOnReady(t *testing.T) {
	child := newChildSession(1, `/project`)
	child.openOnReady = true

	if !child.setReady(webprotocol.Ready{URL: "http://127.0.0.1:4000", Link: "http://127.0.0.1:4000/#bootstrap=startup"}) {
		t.Fatal("setReady did not report the user-started open")
	}
	if child.openOnReady {
		t.Error("setReady left openOnReady set")
	}
}

func TestChildSessionReadyWithEmptyLinkFulfillsPendingOpenWithURL(t *testing.T) {
	child := newChildSession(1, `/project`)
	child.beginOpen()

	var opened string
	scanner := newProtocolScanner(nil, protocolHandlers{
		onReady: func(event webprotocol.Ready) {
			if child.setReady(event) {
				opened = child.pendingOpenURL()
			}
		},
	})
	if _, err := scanner.Write([]byte(`{"t":"ready","v":1,"port":4000,"url":"http://127.0.0.1:4000","docs":"http://127.0.0.1:4000/docs","token":"initial","link":"","sessions":0}` + "\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if opened != "http://127.0.0.1:4000" {
		t.Errorf("opened = %q, want the plain UI URL", opened)
	}
	child.mu.Lock()
	lastLink := child.lastLink
	child.mu.Unlock()
	if lastLink != "" {
		t.Errorf("lastLink = %q, want empty", lastLink)
	}
}

func TestChildSessionReadyDoesNotOfferStartupLink(t *testing.T) {
	child := newChildSession(1, `/project`)
	link := "http://127.0.0.1:4000/#bootstrap=startup"
	scanner := newProtocolScanner(nil, protocolHandlers{
		onReady: func(event webprotocol.Ready) {
			child.setReady(event)
		},
	})
	if _, err := scanner.Write([]byte(`{"t":"ready","v":1,"port":4000,"url":"http://127.0.0.1:4000","docs":"http://127.0.0.1:4000/docs","token":"startup","link":"` + link + `","sessions":0}` + "\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	select {
	case got := <-child.links:
		t.Fatalf("ready offered the startup link to the click channel: %q", got)
	default:
	}
	child.mu.Lock()
	lastLink := child.lastLink
	child.mu.Unlock()
	if lastLink != link {
		t.Errorf("lastLink = %q, want the startup link", lastLink)
	}
}

func TestChildSessionServingOpenDrainsStaleLink(t *testing.T) {
	child := newChildSession(1, `/project`)
	child.setReady(webprotocol.Ready{URL: "http://127.0.0.1:4000", Port: 4000})
	child.setLink("http://127.0.0.1:4000/#bootstrap=stale", false)

	if !child.beginOpen() {
		t.Fatal("beginOpen reported not serving after ready")
	}
	select {
	case link := <-child.links:
		t.Fatalf("beginOpen left a stale link in the channel: %q", link)
	default:
	}
	child.setLink("http://127.0.0.1:4000/#bootstrap=fresh", true)
	select {
	case link := <-child.links:
		if link != "http://127.0.0.1:4000/#bootstrap=fresh" {
			t.Errorf("links channel = %q, want the fresh link", link)
		}
	case <-time.After(time.Second):
		t.Fatal("fresh link was not delivered to the links channel")
	}
}

func TestChildSessionTokenConsumedStoresWithoutOffering(t *testing.T) {
	child := newChildSession(1, `/project`)
	link := "http://127.0.0.1:4000/#bootstrap=replacement"
	child.setLink(link, false)

	child.mu.Lock()
	lastLink := child.lastLink
	child.mu.Unlock()
	if lastLink != link {
		t.Errorf("lastLink = %q, want the replacement", lastLink)
	}
	select {
	case got := <-child.links:
		t.Fatalf("token.consumed offered %q to a waiting click", got)
	default:
	}
}

func TestChildSessionSendCommandWithoutPipe(t *testing.T) {
	child := newChildSession(1, `/project`)
	if err := child.sendCommand(webprotocol.Command{Type: webprotocol.CommandShutdown, Reason: "launcher"}); err == nil {
		t.Fatal("sendCommand accepted a nil stdin")
	}
}

func TestChildSessionSendCommandEncodesExactJSON(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})

	child := newChildSession(1, `/project`)
	child.cmdStdin = writer
	buffered := bufio.NewReader(reader)

	if err := child.sendCommand(webprotocol.Command{Type: webprotocol.CommandOpen}); err != nil {
		t.Fatalf("sendCommand(open): %v", err)
	}
	line, err := buffered.ReadString('\n')
	if err != nil {
		t.Fatalf("read open command: %v", err)
	}
	if line != "{\"t\":\"open\"}\n" {
		t.Errorf("open command = %q", line)
	}

	if err := child.sendCommand(webprotocol.Command{Type: webprotocol.CommandShutdown, Reason: "launcher"}); err != nil {
		t.Fatalf("sendCommand(shutdown): %v", err)
	}
	line, err = buffered.ReadString('\n')
	if err != nil {
		t.Fatalf("read shutdown command: %v", err)
	}
	if line != "{\"t\":\"shutdown\",\"reason\":\"launcher\"}\n" {
		t.Errorf("shutdown command = %q", line)
	}
}

func TestChildSessionStopRequest(t *testing.T) {
	child := newChildSession(1, `/project`)
	if child.stopping() {
		t.Fatal("new session is marked stopping")
	}
	child.markStopping()
	if !child.stopping() {
		t.Fatal("markStopping was not recorded")
	}
}

func TestCanonicalPathForOSWindowsFoldsCaseAndDots(t *testing.T) {
	first := canonicalPathForOS(`C:\a\b`, "windows")
	second := canonicalPathForOS(`c:\A\B\.`, "windows")
	if first != second {
		t.Fatalf("Windows canonical keys differ: %q vs %q", first, second)
	}
	if first != `c:\a\b` {
		t.Errorf("Windows canonical key = %q, want %q", first, `c:\a\b`)
	}

	parent := canonicalPathForOS(`C:\a\b\..\b`, "windows")
	if parent != first {
		t.Errorf("dot-dot canonical key = %q, want %q", parent, first)
	}

	unc := canonicalPathForOS(`\\Server\Share\Project`, "windows")
	if unc != `\\server\share\project` {
		t.Errorf("UNC canonical key = %q, want %q", unc, `\\server\share\project`)
	}
}

func TestCanonicalPathForOSLinuxKeepsCase(t *testing.T) {
	upper := canonicalPathForOS("/tmp/Project", "linux")
	lower := canonicalPathForOS("/tmp/project", "linux")
	if upper == lower {
		t.Fatalf("Linux canonical keys must stay case-sensitive, both %q", upper)
	}
	if got := canonicalPathForOS("/tmp/Project/./", "linux"); got != upper {
		t.Errorf("Linux canonical key = %q, want %q", got, upper)
	}
}

func TestFindSessionByDirCanonicalizesLookups(t *testing.T) {
	dir := t.TempDir()
	key, err := canonicalDir(dir)
	if err != nil {
		t.Fatalf("canonicalDir: %v", err)
	}

	previous := children
	t.Cleanup(func() { children = previous })
	children = []*childSession{{id: 1, dir: key}}

	if got := findSessionByDir(dir + string(os.PathSeparator) + "."); got == nil {
		t.Fatalf("lookup with a trailing dot did not find the session (key %q)", key)
	}
	if got := findSessionByDir(key); got == nil {
		t.Fatalf("lookup with the canonical key did not find the session")
	}
	if got := findSessionByID(1); got == nil {
		t.Fatalf("findSessionByID(1) did not find the session")
	}
	if got := findSessionByID(99); got != nil {
		t.Errorf("findSessionByID(99) = %v, want nil", got)
	}

	removed := removeChild(1)
	if removed == nil {
		t.Fatal("removeChild(1) = nil")
	}
	if len(children) != 0 {
		t.Errorf("children after remove = %d, want 0", len(children))
	}
	if removeChild(1) != nil {
		t.Errorf("removeChild(1) on an empty registry must be a no-op")
	}
}

// Ensure the test data is valid JSON before it reaches the scanner, so a typo
// in a fixture fails the test rather than being silently ignored.
func TestProtocolFixturesAreValidJSON(t *testing.T) {
	for _, line := range []string{
		strings.TrimSpace(readyLine(54321, "initial", "http://127.0.0.1:54321/#bootstrap=initial")),
		`{"t":"token.minted","token":"fresh","link":"http://127.0.0.1:41000/#bootstrap=fresh","sessions":0}`,
	} {
		var value map[string]any
		if err := json.Unmarshal([]byte(line), &value); err != nil {
			t.Errorf("fixture is not JSON: %v (%q)", err, line)
		}
	}
}
