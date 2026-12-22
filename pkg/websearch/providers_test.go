package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func fakeResponse(request *http.Request, status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func TestWikipediaSearchBuildsRequestAndStripsSnippetTags(t *testing.T) {
	var got *http.Request
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		got = request
		body := `{"query":{"search":[` +
			`{"title":"Go (programming language)","snippet":"<span class=\"searchmatch\">Go</span> &quot;language&quot;"},` +
			`{"title":"Go to","snippet":"second"}` +
			`]}}`
		return fakeResponse(request, http.StatusOK, "application/json", body), nil
	})}
	wikipedia := &Wikipedia{client: client}

	results, err := wikipedia.Search(context.Background(), "go lang")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if got == nil || got.Method != http.MethodGet {
		t.Fatalf("request = %#v", got)
	}
	query := got.URL.Query()
	for key, want := range map[string]string{
		"action":   "query",
		"list":     "search",
		"srsearch": "go lang",
		"srlimit":  "10",
		"format":   "json",
		"origin":   "*",
	} {
		if query.Get(key) != want {
			t.Errorf("query %s = %q, want %q", key, query.Get(key), want)
		}
	}
	if got.Header.Get("User-Agent") != userAgent {
		t.Errorf("User-Agent = %q, want %q", got.Header.Get("User-Agent"), userAgent)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v, want 2", results)
	}
	if results[0].Title != "Go (programming language)" || results[0].URL != "https://en.wikipedia.org/wiki/Go_(programming_language)" {
		t.Errorf("first result = %+v", results[0])
	}
	if results[0].Snippet != `Go "language"` {
		t.Errorf("snippet = %q, want tags stripped and entities decoded", results[0].Snippet)
	}
}

func TestWikipediaSearchReportsFailures(t *testing.T) {
	t.Run("transport", func(t *testing.T) {
		wikipedia := &Wikipedia{client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial failed")
		})}}
		if _, err := wikipedia.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "Wikipedia search failed") {
			t.Fatalf("Search error = %v", err)
		}
	})

	t.Run("http status", func(t *testing.T) {
		wikipedia := &Wikipedia{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusServiceUnavailable, "text/plain", "down"), nil
		})}}
		if _, err := wikipedia.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "HTTP 503") {
			t.Fatalf("Search error = %v", err)
		}
	})

	t.Run("decode", func(t *testing.T) {
		wikipedia := &Wikipedia{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "application/json", "not-json"), nil
		})}}
		if _, err := wikipedia.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "decode Wikipedia response") {
			t.Fatalf("Search error = %v", err)
		}
	})

	t.Run("api error", func(t *testing.T) {
		wikipedia := &Wikipedia{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "application/json", `{"error":{"info":"bad query"}}`), nil
		})}}
		if _, err := wikipedia.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "bad query") {
			t.Fatalf("Search error = %v", err)
		}
	})
}

func TestTavilySearchPostsRequestAndTrimsSnippets(t *testing.T) {
	var (
		gotRequest *http.Request
		gotBody    tavilyRequest
	)
	longSnippet := strings.Repeat("a", 350)
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		gotRequest = request
		if err := json.NewDecoder(request.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		body := fmt.Sprintf(`{"results":[`+
			`{"title":"First","url":"https://example.com/one","content":%q},`+
			`{"title":"Second","url":"https://example.com/two","content":"short"}`+
			`]}`, longSnippet)
		return fakeResponse(request, http.StatusOK, "application/json", body), nil
	})}
	tavily := &Tavily{client: client, endpoint: "https://api.tavily.com/search", apiKey: "secret-key"}

	results, err := tavily.Search(context.Background(), "caching")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotRequest == nil || gotRequest.Method != http.MethodPost || gotRequest.URL.String() != "https://api.tavily.com/search" {
		t.Fatalf("request = %#v", gotRequest)
	}
	if gotRequest.Header.Get("Content-Type") != "application/json" || gotRequest.Header.Get("User-Agent") != userAgent {
		t.Errorf("headers = %v", gotRequest.Header)
	}
	if gotBody.APIKey != "secret-key" || gotBody.Query != "caching" || gotBody.MaxResults != 10 {
		t.Errorf("request body = %+v", gotBody)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v, want 2", results)
	}
	if len(results[0].Snippet) != 300 || results[0].Title != "First" || results[0].URL != "https://example.com/one" {
		t.Errorf("first result = %+v", results[0])
	}
	if results[1].Snippet != "short" {
		t.Errorf("second snippet = %q", results[1].Snippet)
	}
}

func TestTavilySearchReportsFailures(t *testing.T) {
	t.Run("transport", func(t *testing.T) {
		tavily := &Tavily{client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial failed")
		})}, endpoint: "https://api.tavily.com/search"}
		if _, err := tavily.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "Tavily search failed") {
			t.Fatalf("Search error = %v", err)
		}
	})

	t.Run("http status", func(t *testing.T) {
		tavily := &Tavily{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusUnauthorized, "application/json", `{}`), nil
		})}, endpoint: "https://api.tavily.com/search"}
		if _, err := tavily.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("Search error = %v", err)
		}
	})

	t.Run("decode", func(t *testing.T) {
		tavily := &Tavily{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return fakeResponse(request, http.StatusOK, "application/json", "not-json"), nil
		})}, endpoint: "https://api.tavily.com/search"}
		if _, err := tavily.Search(context.Background(), "q"); err == nil || !strings.Contains(err.Error(), "decode Tavily response") {
			t.Fatalf("Search error = %v", err)
		}
	})
}

func TestProviderConstructorsSetDefaults(t *testing.T) {
	wikipedia := NewWikipedia()
	if wikipedia.client == nil || wikipedia.client.Timeout != requestTimeout {
		t.Fatalf("NewWikipedia client = %#v", wikipedia.client)
	}
	tavily := NewTavily("key")
	if tavily.client == nil || tavily.client.Timeout != requestTimeout || tavily.endpoint != TavilyEndpoint || tavily.apiKey != "key" {
		t.Fatalf("NewTavily = %+v", tavily)
	}
}
