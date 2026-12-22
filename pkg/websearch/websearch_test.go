package websearch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type staticSearchProvider struct {
	results []Result
	err     error
	query   string
}

func (s *staticSearchProvider) Search(_ context.Context, query string) ([]Result, error) {
	s.query = query
	if s.err != nil {
		return nil, s.err
	}
	return s.results, nil
}

func TestServiceAvailabilityAndUnconfiguredErrors(t *testing.T) {
	service := NewService(nil, nil)
	if service.SearchAvailable() || service.FetchAvailable() {
		t.Fatal("nil dependencies must report unavailable")
	}
	if _, err := service.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("Search error = %v", err)
	}
	if _, err := service.Fetch(context.Background(), "https://example.com"); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("Fetch error = %v", err)
	}
}

func TestServiceSearchCapsResultsAndPropagatesErrors(t *testing.T) {
	var results []Result
	for i := 0; i < 8; i++ {
		results = append(results, Result{Title: string(rune('A' + i))})
	}
	provider := &staticSearchProvider{results: results}
	service := NewService(provider, nil)
	if !service.SearchAvailable() || service.FetchAvailable() {
		t.Fatalf("availability = %v/%v, want search only", service.SearchAvailable(), service.FetchAvailable())
	}

	got, err := service.Search(context.Background(), "caching")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if provider.query != "caching" {
		t.Errorf("provider query = %q", provider.query)
	}
	if len(got) != DefaultMaxResults {
		t.Fatalf("results = %d, want %d", len(got), DefaultMaxResults)
	}
	if got[0].Title != "A" || got[4].Title != "E" {
		t.Errorf("capped results = %+v", got)
	}

	failing := &staticSearchProvider{err: errors.New("upstream unavailable")}
	if _, err := NewService(failing, nil).Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "upstream unavailable") {
		t.Fatalf("Search error = %v", err)
	}
}

func TestServiceFetchDelegatesToTheFetcher(t *testing.T) {
	client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return fakeResponse(request, http.StatusOK, "text/plain", "  fetched text  "), nil
	})}}
	service := NewService(nil, client)
	if service.SearchAvailable() || !service.FetchAvailable() {
		t.Fatalf("availability = %v/%v, want fetch only", service.SearchAvailable(), service.FetchAvailable())
	}

	page, err := service.Fetch(context.Background(), "http://93.184.216.34/page")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if page.Text != "fetched text" || page.URL != "http://93.184.216.34/page" {
		t.Fatalf("page = %+v", page)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read broke") }
func (failingReader) Close() error             { return nil }

var _ io.ReadCloser = failingReader{}

func TestFetchExtractsTextAndCapsTheBody(t *testing.T) {
	t.Run("html", func(t *testing.T) {
		body := `<html><head><title>Hello &amp; <b>World</b></title>` +
			`<style>.x{color:red}</style><script>alert(1)</script></head>` +
			`<body><p>First &lt;para&gt;</p><div>Second&nbsp;part</div></body></html>`
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "text/html; charset=utf-8", body), nil
		})}}

		page, err := client.Fetch(context.Background(), "http://93.184.216.34/page", DefaultMaxFetchBytes)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if page.Title != "Hello & World" {
			t.Errorf("Title = %q", page.Title)
		}
		if strings.Contains(page.Text, "alert") || strings.Contains(page.Text, "color:red") {
			t.Errorf("Text still contains script/style: %q", page.Text)
		}
		if !strings.Contains(page.Text, "First <para>") || !strings.Contains(page.Text, "Second part") {
			t.Errorf("Text = %q, want decoded entities and block text", page.Text)
		}
	})

	t.Run("json strips tags", func(t *testing.T) {
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "application/json", `{"text":"<b>bold</b>"}`), nil
		})}}
		page, err := client.Fetch(context.Background(), "http://93.184.216.34/api", 100)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if page.Text != `{"text":"bold"}` {
			t.Errorf("Text = %q", page.Text)
		}
	})

	t.Run("plain text trims whitespace", func(t *testing.T) {
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "text/plain", "  hello world  "), nil
		})}}
		page, err := client.Fetch(context.Background(), "http://93.184.216.34/text", 100)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if page.Text != "hello world" {
			t.Errorf("trimmed Text = %q", page.Text)
		}
	})

	t.Run("size cap", func(t *testing.T) {
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "text/plain", "123456789"), nil
		})}}
		page, err := client.Fetch(context.Background(), "http://93.184.216.34/text", 5)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if page.Text != "12345" {
			t.Errorf("capped Text = %q, want five bytes", page.Text)
		}
	})
}

func TestFetchReportsHttpAndReadFailures(t *testing.T) {
	t.Run("http status", func(t *testing.T) {
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusNotFound, "text/plain", "missing"), nil
		})}}
		if _, err := client.Fetch(context.Background(), "http://93.184.216.34/missing", 100); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
			t.Fatalf("Fetch error = %v", err)
		}
	})

	t.Run("read error", func(t *testing.T) {
		client := &Client{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			response := fakeResponse(request, http.StatusOK, "text/plain", "")
			response.Body = failingReader{}
			return response, nil
		})}}
		if _, err := client.Fetch(context.Background(), "http://93.184.216.34/fail", 100); err == nil || !strings.Contains(err.Error(), "read response") {
			t.Fatalf("Fetch error = %v", err)
		}
	})
}

func TestNewClientRedirectLimit(t *testing.T) {
	client := NewClient()
	request := &http.Request{}
	if err := client.client.CheckRedirect(request, make([]*http.Request, 4)); err != nil {
		t.Fatalf("CheckRedirect before limit: %v", err)
	}
	if err := client.client.CheckRedirect(request, make([]*http.Request, 5)); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("CheckRedirect at limit = %v, want error", err)
	}
}
