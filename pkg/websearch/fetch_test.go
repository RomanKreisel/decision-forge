package websearch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// scriptedResolver answers with the scripted IP sets in order and repeats the
// last one. A second answer that differs from the first models a name whose
// DNS answer is re-bound between the guard's lookup and the connection.
type scriptedResolver struct {
	mu      sync.Mutex
	answers [][]net.IPAddr
	lookups int
	err     error
}

func (r *scriptedResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lookups++
	if r.err != nil {
		return nil, r.err
	}
	if len(r.answers) == 0 {
		return nil, nil
	}
	index := min(r.lookups-1, len(r.answers)-1)
	return r.answers[index], nil
}

func (r *scriptedResolver) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lookups
}

// stubConn is a net.Conn that no test reads or writes; dial seams return it so
// the guard can be exercised without opening sockets.
type stubConn struct{}

func (stubConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (stubConn) Write(p []byte) (int, error)      { return len(p), nil }
func (stubConn) Close() error                     { return nil }
func (stubConn) LocalAddr() net.Addr              { return stubAddr("local") }
func (stubConn) RemoteAddr() net.Addr             { return stubAddr("remote") }
func (stubConn) SetDeadline(time.Time) error      { return nil }
func (stubConn) SetReadDeadline(time.Time) error  { return nil }
func (stubConn) SetWriteDeadline(time.Time) error { return nil }

type stubAddr string

func (a stubAddr) Network() string { return "stub" }
func (a stubAddr) String() string  { return string(a) }

// TestGuardDialPinsValidatedIPAgainstRebinding is the regression test for DNS
// rebinding: the validation answer is public, but a connect-time lookup would
// return loopback. The guard must dial the validated IP and never ask the
// resolver again.
func TestGuardDialPinsValidatedIPAgainstRebinding(t *testing.T) {
	resolver := &scriptedResolver{answers: [][]net.IPAddr{
		{{IP: net.ParseIP("93.184.216.34")}}, // checked answer: public
		{{IP: net.ParseIP("127.0.0.1")}},     // re-bound answer: loopback
	}}

	var dialed []string
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if net.ParseIP(host) == nil {
			// Model the resolver call a name-dialing transport makes. This is
			// where a rebinding answer would swap in a private address.
			addrs, err := resolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			host = addrs[0].IP.String()
			if isBlockedIP(addrs[0].IP) {
				return nil, fmt.Errorf("connected to blocked address %s", host)
			}
		}
		dialed = append(dialed, net.JoinHostPort(host, port))
		return stubConn{}, nil
	}

	conn, err := guardDial(resolver, dial)(context.Background(), "tcp", "rebind.example:443")
	if err != nil {
		t.Fatalf("guardDial() error = %v; want the validated public IP to be dialed", err)
	}
	_ = conn.Close()

	if len(dialed) != 1 || dialed[0] != "93.184.216.34:443" {
		t.Fatalf("dialed %v, want [93.184.216.34:443]", dialed)
	}
	if got := resolver.callCount(); got != 1 {
		t.Fatalf("resolver called %d times, want 1 (no re-resolution at dial time)", got)
	}
}

func TestGuardDialRejectsNonPublicAnswer(t *testing.T) {
	blocked := []string{
		"127.0.0.1",       // loopback
		"10.1.2.3",        // private
		"169.254.169.254", // link-local (cloud metadata)
		"::1",             // IPv6 loopback
		"fc00::1",         // IPv6 unique-local
		"0.0.0.0",         // unspecified
	}
	for _, ip := range blocked {
		t.Run(ip, func(t *testing.T) {
			resolver := &scriptedResolver{answers: [][]net.IPAddr{{{IP: net.ParseIP(ip)}}}}
			dialed := false
			dial := func(context.Context, string, string) (net.Conn, error) {
				dialed = true
				return stubConn{}, nil
			}

			_, err := guardDial(resolver, dial)(context.Background(), "tcp", "internal.example:80")
			if err == nil || !strings.Contains(err.Error(), "non-public") {
				t.Fatalf("guardDial() error = %v, want a non-public rejection", err)
			}
			if dialed {
				t.Fatal("guardDial dialed a host it had rejected")
			}
		})
	}
}

func TestGuardDialRejectsReservedIPv4Ranges(t *testing.T) {
	reserved := []string{
		"100.64.0.1",      // RFC 6598 shared address space (CGNAT)
		"100.127.255.254", // top of the shared address space
		"192.0.0.1",       // RFC 6890 IETF protocol assignments
		"192.0.2.1",       // TEST-NET-1 documentation range
		"198.18.0.1",      // benchmarking range
		"198.51.100.1",    // TEST-NET-2 documentation range
		"203.0.113.1",     // TEST-NET-3 documentation range
		"240.0.0.1",       // reserved future-use range
		"255.255.255.255", // limited broadcast
	}
	for _, ip := range reserved {
		t.Run(ip, func(t *testing.T) {
			resolver := &scriptedResolver{answers: [][]net.IPAddr{{{IP: net.ParseIP(ip)}}}}
			dialed := false
			_, err := guardDial(resolver, func(context.Context, string, string) (net.Conn, error) {
				dialed = true
				return stubConn{}, nil
			})(context.Background(), "tcp", "internal.example:80")
			if err == nil || !strings.Contains(err.Error(), "non-public") {
				t.Fatalf("guardDial() error = %v, want a non-public rejection for reserved IPv4 %s", err, ip)
			}
			if dialed {
				t.Fatal("guardDial dialed a reserved IPv4 address")
			}
		})
	}
}

func TestGuardDialRejectsHostWithAnyNonPublicAnswer(t *testing.T) {
	resolver := &scriptedResolver{answers: [][]net.IPAddr{{
		{IP: net.ParseIP("93.184.216.34")},
		{IP: net.ParseIP("10.0.0.7")}, // hidden behind a public first answer
	}}}
	dialed := false

	_, err := guardDial(resolver, func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return stubConn{}, nil
	})(context.Background(), "tcp", "mixed.example:80")
	if err == nil || !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("guardDial() error = %v, want a non-public rejection", err)
	}
	if dialed {
		t.Fatal("guardDial dialed a host with a blocked answer")
	}
}

func TestGuardDialRejectsNonPublicLiteralWithoutResolving(t *testing.T) {
	for _, address := range []string{"127.0.0.1:80", "[::1]:443"} {
		t.Run(address, func(t *testing.T) {
			resolver := &scriptedResolver{}
			_, err := guardDial(resolver, func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("dial must not run for a blocked literal")
				return nil, nil
			})(context.Background(), "tcp", address)
			if err == nil || !strings.Contains(err.Error(), "non-public") {
				t.Fatalf("guardDial() error = %v, want a non-public rejection", err)
			}
			if got := resolver.callCount(); got != 0 {
				t.Fatalf("resolver called %d times for an IP literal, want 0", got)
			}
		})
	}
}

func TestGuardDialDialsLiteralAddressUnchanged(t *testing.T) {
	var dialed string
	_, err := guardDial(&scriptedResolver{}, func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = address
		return stubConn{}, nil
	})(context.Background(), "tcp", "[2001:4860:4860::8888]:443")
	if err != nil {
		t.Fatalf("guardDial() error = %v", err)
	}
	if want := "[2001:4860:4860::8888]:443"; dialed != want {
		t.Fatalf("dialed %q, want %q", dialed, want)
	}
}

func TestGuardDialTriesEachValidatedIP(t *testing.T) {
	resolver := &scriptedResolver{answers: [][]net.IPAddr{{
		{IP: net.ParseIP("2606:4700:4700::1111")},
		{IP: net.ParseIP("93.184.216.34")},
	}}}

	var dialed []string
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if len(dialed) == 1 {
			return nil, errors.New("unreachable")
		}
		return stubConn{}, nil
	}

	if _, err := guardDial(resolver, dial)(context.Background(), "tcp", "multi.example:443"); err != nil {
		t.Fatalf("guardDial() error = %v; want the second validated IP to be tried", err)
	}
	want := []string{"[2606:4700:4700::1111]:443", "93.184.216.34:443"}
	if strings.Join(dialed, ",") != strings.Join(want, ",") {
		t.Fatalf("dialed %v, want %v", dialed, want)
	}
}

func TestGuardDialReportsResolverAndEmptyAnswers(t *testing.T) {
	resolveErr := errors.New("dns is down")
	_, err := guardDial(&scriptedResolver{err: resolveErr}, stubDial)(context.Background(), "tcp", "down.example:443")
	if !errors.Is(err, resolveErr) {
		t.Fatalf("guardDial() error = %v, want wrapped %v", err, resolveErr)
	}

	_, err = guardDial(&scriptedResolver{answers: [][]net.IPAddr{{}}}, stubDial)(context.Background(), "tcp", "empty.example:443")
	if err == nil || !strings.Contains(err.Error(), "no addresses") {
		t.Fatalf("guardDial() error = %v, want a no-addresses error", err)
	}
}

func stubDial(context.Context, string, string) (net.Conn, error) {
	return stubConn{}, nil
}

// TestClientPinsIPAndKeepsHostForTLS proves the guard dials the validated IP
// while the HTTP request still uses the hostname: the Host header and the TLS
// SNI stay "example.com", so certificate verification is unaffected.
func TestClientPinsIPAndKeepsHostForTLS(t *testing.T) {
	var (
		mu      sync.Mutex
		gotSNI  string
		gotHost string
	)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotHost = r.Host
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	server.TLS = &tls.Config{
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			gotSNI = hello.ServerName
			mu.Unlock()
			return nil, nil // fall back to the server's test certificate
		},
	}
	server.StartTLS()
	defer server.Close()

	port := server.Listener.Addr().(*net.TCPAddr).Port
	resolver := &scriptedResolver{answers: [][]net.IPAddr{{{IP: net.ParseIP("93.184.216.34")}}}}

	transport := server.Client().Transport.(*http.Transport).Clone()
	var dialed string
	transport.DialContext = guardDial(resolver, func(ctx context.Context, network, address string) (net.Conn, error) {
		dialed = address
		// Connect to the local test listener in place of the pinned public
		// address; this test inspects the guard's decision, not routing.
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	})
	transport.Proxy = nil
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	target := fmt.Sprintf("https://example.com:%d/", port)
	resp, err := client.Get(target)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	_ = resp.Body.Close()

	if want := net.JoinHostPort("93.184.216.34", strconv.Itoa(port)); dialed != want {
		t.Errorf("dialed %q, want the pinned address %q", dialed, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotSNI != "example.com" {
		t.Errorf("TLS SNI = %q, want example.com", gotSNI)
	}
	if want := fmt.Sprintf("example.com:%d", port); gotHost != want {
		t.Errorf("Host header = %q, want %q", gotHost, want)
	}
	if got := resolver.callCount(); got != 1 {
		t.Errorf("resolver called %d times, want 1", got)
	}
}

func TestFetchRejectsUnsupportedScheme(t *testing.T) {
	client := &Client{client: &http.Client{}}
	_, err := client.Fetch(context.Background(), "file:///etc/passwd", DefaultMaxFetchBytes)
	if err == nil || !strings.Contains(err.Error(), "only http and https") {
		t.Fatalf("Fetch() error = %v, want an unsupported scheme rejection", err)
	}
}

func TestFetchPreflightRejectsLoopbackURL(t *testing.T) {
	client := &Client{client: &http.Client{Timeout: time.Second}}
	_, err := client.Fetch(context.Background(), "http://127.0.0.1/", DefaultMaxFetchBytes)
	if err == nil || !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("Fetch() error = %v, want a non-public rejection", err)
	}
}
