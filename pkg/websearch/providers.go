package websearch

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// wikipediaEndpoint is the MediaWiki API root used for search. The English
// Wikipedia is the keyless default; the action API is stable and documented.
const wikipediaEndpoint = "https://en.wikipedia.org/w/api.php"

const requestTimeout = 20 * time.Second

// Wikipedia searches the MediaWiki action API (list=search). No API key is
// required.
type Wikipedia struct {
	client *http.Client
}

// NewWikipedia builds the Wikipedia search provider.
func NewWikipedia() *Wikipedia {
	return &Wikipedia{client: &http.Client{Timeout: requestTimeout}}
}

// wikipediaResponse is the subset of the MediaWiki search response used here.
type wikipediaResponse struct {
	Query struct {
		Search []struct {
			Title   string `json:"title"`
			Snippet string `json:"snippet"`
		} `json:"search"`
	} `json:"query"`
	Error *struct {
		Info string `json:"info"`
	} `json:"error"`
}

// Search queries Wikipedia and strips HTML from snippets.
func (w *Wikipedia) Search(ctx context.Context, query string) ([]Result, error) {
	params := url.Values{}
	params.Set("action", "query")
	params.Set("list", "search")
	params.Set("srsearch", query)
	params.Set("srlimit", "10")
	params.Set("format", "json")
	params.Set("origin", "*")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, wikipediaEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build Wikipedia request: %w", err)
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := w.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("Wikipedia search failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Wikipedia search failed with HTTP %d", response.StatusCode)
	}
	var payload wikipediaResponse
	if err := json.UnmarshalRead(response.Body, &payload); err != nil {
		return nil, fmt.Errorf("decode Wikipedia response: %w", err)
	}
	if payload.Error != nil && payload.Error.Info != "" {
		return nil, fmt.Errorf("Wikipedia search failed: %s", payload.Error.Info)
	}
	results := make([]Result, 0, len(payload.Query.Search))
	for _, hit := range payload.Query.Search {
		escapedTitle := url.PathEscape(strings.ReplaceAll(hit.Title, " ", "_"))
		escapedTitle = strings.NewReplacer("%28", "(", "%29", ")").Replace(escapedTitle)
		results = append(results, Result{
			Title:   hit.Title,
			URL:     "https://en.wikipedia.org/wiki/" + escapedTitle,
			Snippet: negativeFst.Replace(stripTags(hit.Snippet)),
		})
	}
	return results, nil
}

// Tavily is the commercial search provider built for LLM agents. Its key is
// stored per project in the OS keychain under the project-scoped web-search
// account, with TAVILY_API_KEY as the process-wide fallback.
type Tavily struct {
	client   *http.Client
	endpoint string
	apiKey   string
}

// TavilyEndpoint is Tavily's search API endpoint.
const TavilyEndpoint = "https://api.tavily.com/search"

// NewTavily builds the Tavily provider with a key from the caller (resolved
// from the keychain by the wiring layer).
func NewTavily(apiKey string) *Tavily {
	return &Tavily{client: &http.Client{Timeout: requestTimeout}, endpoint: TavilyEndpoint, apiKey: apiKey}
}

type tavilyRequest struct {
	APIKey     string `json:"api_key"`
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

type tavilyResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

// Search queries Tavily and returns trimmed content snippets.
func (t *Tavily) Search(ctx context.Context, query string) ([]Result, error) {
	body, err := json.Marshal(tavilyRequest{APIKey: t.apiKey, Query: query, MaxResults: 10})
	if err != nil {
		return nil, fmt.Errorf("build Tavily request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("build Tavily request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", userAgent)
	response, err := t.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("Tavily search failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Tavily search failed with HTTP %d", response.StatusCode)
	}
	var payload tavilyResponse
	if err := json.UnmarshalRead(response.Body, &payload); err != nil {
		return nil, fmt.Errorf("decode Tavily response: %w", err)
	}
	results := make([]Result, 0, len(payload.Results))
	for _, hit := range payload.Results {
		snippet := hit.Content
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		results = append(results, Result{Title: hit.Title, URL: hit.URL, Snippet: snippet})
	}
	return results, nil
}

// userAgent identifies DecisionForge to the search APIs.
const userAgent = "decision-forge-chat/1.0"
