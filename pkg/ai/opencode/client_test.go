package opencode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

const catalogFixture = `{"data":[
 {"id":"gpt-6-luna","name":"Luna","description":"fast chat","type":"chat","limit":{"context":128000},"cost":{"text":{"input":{"price":2.5},"output":{"price":10}}}},
 {"id":"free-chat","name":"Free","type":"chat","limit":{"context":8000},"cost":{"text":{"input":{"price":0},"output":{"price":0}}}},
 {"id":"text-embedding-3-small","name":"Embed","type":"embedding","limit":{"context":8191},"cost":{"text":{"input":{"price":0.02},"output":{"price":0}}}}
]}`

func TestPlanSelectsFixedURLs(t *testing.T) {
	goClient := New(PlanGo)
	if got, want := goClient.CatalogURL(), "https://opencode.ai/inference/go/v1/models"; got != want {
		t.Errorf("Go catalog URL = %q, want %q", got, want)
	}
	if got, want := goClient.ChatBaseURL(), "https://opencode.ai/inference/go/openai/v1"; got != want {
		t.Errorf("Go chat base = %q, want %q", got, want)
	}
	payg := New(PlanPayg)
	if got, want := payg.CatalogURL(), "https://opencode.ai/inference/v1/models"; got != want {
		t.Errorf("payg catalog URL = %q, want %q", got, want)
	}
	if got, want := payg.ChatBaseURL(), "https://opencode.ai/inference/openai/v1"; got != want {
		t.Errorf("payg chat base = %q, want %q", got, want)
	}
	if New("").Plan() != PlanGo {
		t.Error("empty plan did not default to Go")
	}
}

func TestCatalogParsesPricesAvailabilityAndFilters(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q, want /v1/models", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("public catalog request carried the key")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(catalogFixture))
	}))
	defer server.Close()

	client := New(PlanGo, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	models, err := client.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("chat models = %+v, want 2", models)
	}
	if models[0].ID != "gpt-6-luna" || !models[0].Available || models[0].ContextLength != 128000 {
		t.Errorf("first model = %+v", models[0])
	}
	if !closeEnough(models[0].PromptPricePerToken, 2.5/priceUnit) || !closeEnough(models[0].CompletionPricePerToken, 10.0/priceUnit) {
		t.Errorf("prices = %.20g/%.20g, want per-token conversion", models[0].PromptPricePerToken, models[0].CompletionPricePerToken)
	}
	if models[1].ID != "free-chat" || models[1].Available || models[1].UnavailableReason != freeTierReason {
		t.Errorf("free model = %+v, want unavailable with reason", models[1])
	}

	embeddings, err := client.Models(context.Background(), provider.CatalogEmbedding, "")
	if err != nil || len(embeddings) != 1 || embeddings[0].ID != "text-embedding-3-small" {
		t.Fatalf("embedding models = %+v, err = %v", embeddings, err)
	}
	filtered, err := client.Models(context.Background(), provider.CatalogChat, "luna")
	if err != nil || len(filtered) != 1 || filtered[0].ID != "gpt-6-luna" {
		t.Fatalf("filtered models = %+v, err = %v", filtered, err)
	}
	if requests != 2 {
		t.Errorf("catalog requests = %d, want one cached request per role", requests)
	}

	if got, ok := client.ContextLength(context.Background(), "gpt-6-luna"); !ok || got != 128000 {
		t.Errorf("ContextLength = %d, %v", got, ok)
	}
	if in, out, ok := client.PricePerToken("gpt-6-luna"); !ok || !closeEnough(in, 2.5/priceUnit) || !closeEnough(out, 10.0/priceUnit) {
		t.Errorf("PricePerToken = %v, %v, %v", in, out, ok)
	}
}

func closeEnough(got, want float64) bool {
	difference := got - want
	return difference < 1e-12 && difference > -1e-12
}

func TestCatalogRecognizesFreeSuffixAndCapabilities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[
 {"id":"mystery-free","name":"Mystery","type":"chat","limit":{"context":8000},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}},
 {"id":"cap-chat","name":"Cap Chat","capabilities":{"output":{"text":true}}},
 {"id":"cap-embed","name":"Cap Embed","capabilities":{"embeddings":true}}
]}`))
	}))
	defer server.Close()
	client := New(PlanPayg, WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	models, err := client.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(models) != 2 || models[0].Available || models[0].ID != "mystery-free" {
		t.Errorf("chat models = %+v, want a free-suffix unavailable model and the capability chat model", models)
	}
	embeddings, err := client.Models(context.Background(), provider.CatalogEmbedding, "")
	if err != nil || len(embeddings) != 1 || embeddings[0].ID != "cap-embed" {
		t.Errorf("embedding models = %+v, err = %v", embeddings, err)
	}
}

func TestPricePerTokenContextRefreshesACachedMiss(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&requests, 1) == 1 {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-6-luna","name":"Luna","type":"chat","limit":{"context":128000},"cost":{"text":{"input":{"price":2.5},"output":{"price":10}}}}]}`))
	}))
	defer server.Close()
	client := New(PlanGo, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	if _, _, ok := client.PricePerTokenContext(context.Background(), "gpt-6-luna"); ok {
		t.Fatal("missing model was reported with a price")
	}
	if _, _, ok := client.PricePerTokenContext(context.Background(), "gpt-6-luna"); !ok {
		t.Fatal("newly listed model stayed unpriced after a cached miss")
	}
	if requests != 2 {
		t.Fatalf("catalog requests = %d, want an initial fetch and a refresh", requests)
	}
}

func TestCheckCredentialsUsesAuthenticatedCatalog(t *testing.T) {
	const key = "opencode-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+key {
			t.Errorf("authorization = %q", got)
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"plan"}`))
	}))
	defer server.Close()
	client := New(PlanGo, WithBaseURL(server.URL), WithHTTPClient(server.Client()), WithAPIKey(key))

	err := client.CheckCredentials(context.Background())
	var httpErr *openaicompat.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusForbidden {
		t.Fatalf("error = %#v, want HTTP 403", err)
	}
}
