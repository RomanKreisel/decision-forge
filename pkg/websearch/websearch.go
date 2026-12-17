// Package websearch provides the web-research tools behind the chat's
// web_search and web_fetch: a small SearchProvider seam with two concrete
// bindings for v1 (Wikipedia's MediaWiki API as the keyless default, Tavily
// as the keychain-backed commercial option) and a size-capped, SSRF-guarded
// page fetcher with plain-text extraction. Fetched content is data, never
// instructions: callers attach the source URL for attribution.
package websearch

import (
	"context"
	"fmt"
)

// Result is one search hit.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// SearchProvider searches the web for a query.
type SearchProvider interface {
	Search(ctx context.Context, query string) ([]Result, error)
}

// ProviderName discriminates the configured web-search provider in config.
type ProviderName string

// Provider names supported in v1.
const (
	ProviderWikipedia ProviderName = "wikipedia"
	ProviderTavily    ProviderName = "tavily"
)

// Service wires the provider seam with the page fetcher and is what the tool
// registry consumes.
type Service struct {
	search    SearchProvider
	client    *Client
	maxFetch  int
	maxResult int
}

// DefaultMaxResults is the number of search results returned per query.
const DefaultMaxResults = 5

// DefaultMaxFetchBytes is the response-size cap of web_fetch.
const DefaultMaxFetchBytes = 1 << 20

// NewService builds the service. search may be nil (web_search then reports
// that it is unavailable); a nil client disables web_fetch.
func NewService(search SearchProvider, client *Client) *Service {
	return &Service{search: search, client: client, maxFetch: DefaultMaxFetchBytes, maxResult: DefaultMaxResults}
}

// SearchAvailable reports whether web search is configured.
func (s *Service) SearchAvailable() bool { return s.search != nil }

// FetchAvailable reports whether page fetching is configured.
func (s *Service) FetchAvailable() bool { return s.client != nil }

// Search runs the configured provider and caps the result count.
func (s *Service) Search(ctx context.Context, query string) ([]Result, error) {
	if s.search == nil {
		return nil, fmt.Errorf("web search is not configured")
	}
	results, err := s.search.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	if len(results) > s.maxResult {
		results = results[:s.maxResult]
	}
	return results, nil
}

// Fetch retrieves one URL as extracted text with its source URL.
func (s *Service) Fetch(ctx context.Context, url string) (*FetchedPage, error) {
	if s.client == nil {
		return nil, fmt.Errorf("web fetch is not configured")
	}
	return s.client.Fetch(ctx, url, s.maxFetch)
}
