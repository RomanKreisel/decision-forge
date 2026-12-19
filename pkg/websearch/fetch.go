package websearch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// FetchedPage is the extracted text of a fetched page plus its source URL
// for attribution ("from page X" travels with the content).
type FetchedPage struct {
	URL   string
	Title string
	Text  string
}

// Client performs SSRF-guarded, size-capped page fetches. It never sends
// cookies or credentials, and passes only extracted text to the model.
type Client struct {
	// client pins the validated IP for every connection it opens, so a
	// hostname cannot resolve differently between the guard and the dial.
	client *http.Client
}

// NewClient builds the fetch client. The custom dialer resolves each host once,
// validates every answer, and then dials the validated IP; the transport
// disallows proxies so connections cannot be smuggled past the guard.
func NewClient() *Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		DialContext:           guardDial(net.DefaultResolver, dialer.DialContext),
		ForceAttemptHTTP2:     true,
		Proxy:                 nil,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &Client{client: &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
		// Every redirect hop dials through the guard, so each hop is
		// re-resolved and re-validated.
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}}
}

// ipResolver is the DNS lookup seam. Tests substitute a scripted resolver to
// model a name whose answer changes between validation and connection.
type ipResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// dialFunc opens a connection to a literal host:port address.
type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// guardDial wraps dial so every connection (including redirect hops) targets
// an address validated during that same dial. It looks the hostname up exactly
// once, rejects non-public answers, and then connects to the validated IP
// literals instead of the name. Dialing the name would resolve it a second time
// and let a rebinding answer swap a checked public address for a private one.
//
// TLS is unaffected: http.Transport derives SNI and certificate verification
// from the request URL host, not from the address passed to DialContext.
func guardDial(resolve ipResolver, dial dialFunc) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address %q: %w", address, err)
		}
		ips, err := resolvePublicIPs(ctx, resolve, host)
		if err != nil {
			return nil, err
		}
		// Try the validated addresses in resolver order; a failed connect is
		// not a reason to fall back to the unvalidated hostname.
		var lastErr error
		for _, ip := range ips {
			conn, err := dial(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
			if ctx.Err() != nil {
				break
			}
		}
		return nil, fmt.Errorf("dial %q: %w", host, lastErr)
	}
}

// resolvePublicIPs returns the validated IPs for host. An IP literal is checked
// in place without resolving; a name is resolved once and rejected if any
// answer is non-public, so an attacker cannot hide a reachable private address
// behind a second A record.
func resolvePublicIPs(ctx context.Context, resolve ipResolver, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return nil, fmt.Errorf("blocked address %q: non-public IP (%s)", host, ip)
		}
		return []net.IP{ip}, nil
	}
	addrs, err := resolve.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("resolve %q: no addresses", host)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if isBlockedIP(addr.IP) {
			return nil, fmt.Errorf("blocked address %q resolves to a non-public IP (%s)", host, addr.IP)
		}
		ips = append(ips, addr.IP)
	}
	return ips, nil
}

// blockedIPv4Nets lists reserved or special-purpose IPv4 ranges that must never
// be fetched. Go's net.IP predicates cover the common private/loopback ranges;
// these cover the shared, documentation, benchmarking, and future-use ranges
// that are otherwise reported as globally routable.
var blockedIPv4Nets = mustCIDRs(
	"0.0.0.0/8",       // "this network" / unspecified
	"100.64.0.0/10",   // RFC 6598 shared address space (CGNAT)
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // TEST-NET-1
	"192.88.99.0/24",  // 6to4 relay anycast (deprecated)
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // TEST-NET-2
	"203.0.113.0/24",  // TEST-NET-3
	"240.0.0.0/4",     // reserved future use, including limited broadcast
)

// blockedIPv6Nets lists IPv6 ranges that are not publicly routable or are
// translation/tunneling prefixes that can encode an unsafe IPv4 destination.
var blockedIPv6Nets = mustCIDRs(
	"64:ff9b::/96",   // well-known NAT64 prefix
	"64:ff9b:1::/48", // local-use NAT64 prefix
	"100::/64",       // discard-only
	"2001::/32",      // Teredo
	"2001:2::/48",    // benchmarking
	"2001:db8::/32",  // documentation
	"2002::/16",      // 6to4
	"fec0::/10",      // deprecated site-local
)

func mustCIDRs(values ...string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			panic(fmt.Sprintf("invalid blocked IP range %q: %v", value, err))
		}
		nets = append(nets, network)
	}
	return nets
}

// isBlockedIP reports whether the IP may not be fetched: loopback, private,
// link-local, multicast, unspecified, and other non-global ranges.
func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	// IPv4-mapped IPv6 addresses must be judged by their v4 half.
	if v4 := ip.To4(); v4 != nil {
		if v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast() || v4.IsMulticast() || v4.IsUnspecified() {
			return true
		}
		for _, network := range blockedIPv4Nets {
			if network.Contains(v4) {
				return true
			}
		}
		return false
	}
	for _, network := range blockedIPv6Nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// Fetch retrieves url and returns size-capped extracted text.
func (c *Client) Fetch(ctx context.Context, rawURL string, maxBytes int) (*FetchedPage, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("only http and https URLs may be fetched")
	}
	// Pre-flight host check for a friendly early error. The dial guard, not
	// this lookup, is the authoritative and rebinding-safe check.
	if host := parsed.Hostname(); host != "" {
		ips, err := net.LookupIP(host)
		if err == nil && slices.ContainsFunc(ips, isBlockedIP) {
			return nil, fmt.Errorf("blocked: %q resolves to a non-public address", host)
		}
		// DNS failures are left to the request itself.
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch failed with HTTP %d", response.StatusCode)
	}
	limited := io.LimitReader(response.Body, int64(maxBytes)+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if len(data) > maxBytes {
		data = data[:maxBytes]
	}
	contentType := response.Header.Get("Content-Type")
	var title, text string
	switch {
	case strings.Contains(contentType, "text/html"), strings.Contains(contentType, "application/xhtml"):
		title, text = extractHTML(string(data))
	case strings.Contains(contentType, "application/json"):
		text = stripTags(strings.TrimSpace(string(data)))
	default:
		text = strings.TrimSpace(string(data))
	}
	if len(text) > maxBytes {
		text = text[:maxBytes]
	}
	return &FetchedPage{URL: response.Request.URL.String(), Title: title, Text: text}, nil
}

var (
	titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	// RE2 has no backreferences, so each strip target gets its own
	// non-greedy arm in one alternation.
	scriptRe    = regexp.MustCompile(`(?is)<script\b.*?</script\s*>|<style\b.*?</style\s*>|<noscript\b.*?</noscript\s*>|<svg\b.*?</svg\s*>|<head\b.*?</head\s*>`)
	blockEndRe  = regexp.MustCompile(`(?i)</(p|div|section|article|h[1-6]|li|tr|blockquote|pre|br|td|th)\s*>`)
	tagRe       = regexp.MustCompile(`(?s)<[^>]*>`)
	negativeFst = strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&apos;", "'", "&nbsp;", " ", "&amp;", "&",
	)
)

// extractHTML strips scripts/styles/tags and collapses whitespace to plain
// text. It keeps the text of code blocks like any other text.
func extractHTML(html string) (title, text string) {
	if match := titleRe.FindStringSubmatch(html); match != nil {
		title = strings.TrimSpace(negativeFst.Replace(stripTags(match[1])))
	}
	html = scriptRe.ReplaceAllString(html, " ")
	html = blockEndRe.ReplaceAllString(html, "\n")
	html = tagRe.ReplaceAllString(html, "")
	html = negativeFst.Replace(html)
	text = collapseWhitespace(html)
	return title, text
}

var whitespaceRe = regexp.MustCompile(`[ \t]+`)
var blankLinesRe = regexp.MustCompile(`\n\s*\n+`)

// collapseWhitespace normalizes runs of whitespace so the text is compact.
func collapseWhitespace(s string) string {
	s = whitespaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	s = blankLinesRe.ReplaceAllString(s, "\n\n")
	return s
}

// stripTags removes HTML tags from a fragment (search snippets use <span>
// highlighting).
func stripTags(fragment string) string {
	return tagRe.ReplaceAllString(fragment, "")
}
