// Command eval measures the semantic-search release gate described in
// docs/adr/whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md.
//
// It runs a fixed query set against the keyword baseline and the semantic
// pipeline and reports top-N hit rate, latency, and provider-reported token
// usage. The semantic half makes real OpenRouter requests and therefore needs
// an API key and a spending budget; the keyword half runs offline.
//
//	go run ./pkg/rag/eval -keyword-only
//	OPENROUTER_API_KEY=... go run ./pkg/rag/eval -corpus docs/adr
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	aiopencode "github.com/romankreisel/decision-forge/pkg/ai/opencode"
	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

type querySpec struct {
	Query    string   `json:"query"`
	Expected []string `json:"expected"`
}

type result struct {
	Query         string `json:"query"`
	KeywordRank   int    `json:"keywordRank"`
	SemanticRank  int    `json:"semanticRank"`
	SemanticErr   string `json:"semanticError,omitempty"`
	KeywordNanos  int64  `json:"keywordNanos"`
	SemanticNanos int64  `json:"semanticNanos"`
}

type summary struct {
	Queries           int      `json:"queries"`
	TopN              int      `json:"topN"`
	KeywordHitRate    float64  `json:"keywordHitRate"`
	SemanticHitRate   float64  `json:"semanticHitRate"`
	KeywordAvgMillis  float64  `json:"keywordAvgMillis"`
	SemanticAvgMillis float64  `json:"semanticAvgMillis"`
	PromptTokens      int      `json:"semanticPromptTokens"`
	CompletionTokens  int      `json:"semanticCompletionTokens"`
	EstimatedUSD      float64  `json:"semanticEstimatedUSD"`
	GatePassed        bool     `json:"gatePassed"`
	Results           []result `json:"results"`
}

type usageEmbeddingClient interface {
	EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, openaicompat.Usage, error)
}

type usageEmbedder struct {
	client usageEmbeddingClient
	usage  openaicompat.Usage
}

func (u *usageEmbedder) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	vectors, usage, err := u.client.EmbeddingsWithUsage(ctx, model, inputs)
	u.usage.PromptTokens += usage.PromptTokens
	u.usage.TotalTokens += usage.TotalTokens
	return vectors, err
}

func main() {
	corpus := flag.String("corpus", filepath.Join("docs", "adr"), "ADR directory to evaluate")
	queriesPath := flag.String("queries", filepath.Join("pkg", "rag", "eval", "queries.json"), "query set JSON")
	topN := flag.Int("top", 3, "top-N rank used for the hit rate")
	keywordOnly := flag.Bool("keyword-only", false, "run only the offline keyword baseline")
	providerName := flag.String("provider", config.ProviderOpenRouter, "provider preset to evaluate (openrouter or opencode)")
	planName := flag.String("plan", config.OpenCodePlanGo, "OpenCode plan when -provider=opencode (go or payg)")
	embeddingModel := flag.String("embedding-model", "", "embedding model to evaluate (defaults to the provider default)")
	apiKeyEnv := flag.String("api-key-env", "", "environment variable holding the provider key (defaults per provider)")
	keychain := flag.Bool("keychain", false, "read the provider key from the OS keychain (service decisionforge, account = provider)")
	asJSON := flag.Bool("json", false, "print the report as JSON")
	flag.Parse()
	if *embeddingModel == "" {
		*embeddingModel = config.ProviderDefaultModels(*providerName).EmbeddingModel
	}
	if *apiKeyEnv == "" {
		if *providerName == config.ProviderOpenCode {
			*apiKeyEnv = "OPENCODE_API_KEY"
		} else {
			*apiKeyEnv = "OPENROUTER_API_KEY"
		}
	}

	queries, err := readQueries(*queriesPath)
	if err != nil {
		fail(err)
	}
	documents, err := readCorpus(*corpus)
	if err != nil {
		fail(err)
	}

	report := summary{Queries: len(queries), TopN: *topN}
	var embedder *usageEmbedder
	var service *rag.Service
	var client *aiopenrouter.Client
	if !*keywordOnly {
		apiKey := os.Getenv(*apiKeyEnv)
		if *keychain {
			store := secrets.NewKeyringStore("decisionforge")
			resolved, err := store.Get(*providerName)
			if err != nil {
				fail(fmt.Errorf("read the %s key from the OS keychain: %w", *providerName, err))
			}
			apiKey = resolved
		}
		if strings.TrimSpace(apiKey) == "" {
			fail(fmt.Errorf("semantic evaluation needs a %s key in %s (or -keychain); rerun with -keyword-only to measure the baseline only", *providerName, *apiKeyEnv))
		}
		switch *providerName {
		case config.ProviderOpenRouter:
			client = aiopenrouter.NewClient(apiKey)
			embedder = &usageEmbedder{client: client}
		case config.ProviderOpenCode:
			embedder = &usageEmbedder{client: aiopencode.New(aiopencode.Plan(*planName), aiopencode.WithAPIKey(apiKey))}
		default:
			fail(fmt.Errorf("unsupported provider %q (supported: %s, %s)", *providerName, config.ProviderOpenRouter, config.ProviderOpenCode))
		}
		service = rag.NewService(*corpus, *embeddingModel, embedder)
	}

	var keywordHits, semanticHits int
	var keywordNanos, semanticNanos int64
	for _, query := range queries {
		row := result{Query: query.Query}

		start := time.Now()
		keywordOrder := keywordRanking(documents, query.Query)
		row.KeywordNanos = time.Since(start).Nanoseconds()
		keywordNanos += row.KeywordNanos
		row.KeywordRank = firstExpected(keywordOrder, query.Expected)
		if row.KeywordRank > 0 && row.KeywordRank <= *topN {
			keywordHits++
		}

		if service != nil {
			start = time.Now()
			semantic, searchErr := service.Search(context.Background(), query.Query, allStatuses())
			row.SemanticNanos = time.Since(start).Nanoseconds()
			semanticNanos += row.SemanticNanos
			if searchErr != nil {
				row.SemanticErr = searchErr.Error()
			} else {
				ids := make([]string, 0, len(semantic.Hits))
				for _, hit := range semantic.Hits {
					ids = append(ids, hit.ID)
				}
				row.SemanticRank = firstExpected(ids, query.Expected)
				if row.SemanticRank > 0 && row.SemanticRank <= *topN {
					semanticHits++
				}
			}
		}
		report.Results = append(report.Results, row)
	}

	report.KeywordHitRate = ratio(keywordHits, len(queries))
	report.KeywordAvgMillis = float64(keywordNanos) / float64(len(queries)) / float64(time.Millisecond)
	if service != nil {
		report.SemanticHitRate = ratio(semanticHits, len(queries))
		report.SemanticAvgMillis = float64(semanticNanos) / float64(len(queries)) / float64(time.Millisecond)
		report.PromptTokens = embedder.usage.PromptTokens
		report.EstimatedUSD = estimateCost(client, *embeddingModel, embedder.usage)
		report.GatePassed = report.SemanticHitRate > report.KeywordHitRate
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fail(err)
		}
		fmt.Println(string(encoded))
		return
	}
	printReport(report, *keywordOnly, *embeddingModel)
}

func readQueries(path string) ([]querySpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read query set: %w", err)
	}
	var queries []querySpec
	if err := json.Unmarshal(data, &queries); err != nil {
		return nil, fmt.Errorf("decode query set: %w", err)
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("query set %s is empty", path)
	}
	for _, query := range queries {
		if strings.TrimSpace(query.Query) == "" || len(query.Expected) == 0 {
			return nil, fmt.Errorf("query set entries need a query and at least one expected ADR ID")
		}
	}
	return queries, nil
}

type corpusDocument struct {
	id     string
	title  string
	status string
	date   string
}

func readCorpus(dir string) ([]corpusDocument, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read corpus: %w", err)
	}
	documents := make([]corpusDocument, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "README.md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		parsed, err := adr.ParseBytes(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		documents = append(documents, corpusDocument{
			id: parsed.Frontmatter.ID, title: parsed.Title,
			status: parsed.Frontmatter.Status, date: parsed.Frontmatter.Date,
		})
	}
	return documents, nil
}

// keywordRanking mirrors the shipped SPA keyword search: a case-insensitive
// substring match over title, status, and date, ordered newest first.
func keywordRanking(documents []corpusDocument, query string) []string {
	needle := strings.ToLower(strings.TrimSpace(query))
	matches := make([]corpusDocument, 0, len(documents))
	for _, document := range documents {
		haystack := strings.ToLower(strings.Join([]string{document.title, document.status, document.date}, " "))
		if strings.Contains(haystack, needle) {
			matches = append(matches, document)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].date != matches[j].date {
			return matches[i].date > matches[j].date
		}
		return matches[i].id < matches[j].id
	})
	ids := make([]string, len(matches))
	for index, match := range matches {
		ids[index] = match.id
	}
	return ids
}

func firstExpected(ranked []string, expected []string) int {
	wanted := make(map[string]bool, len(expected))
	for _, id := range expected {
		wanted[id] = true
	}
	for index, id := range ranked {
		if wanted[id] {
			return index + 1
		}
	}
	return 0
}

func estimateCost(client *aiopenrouter.Client, embeddingModel string, embeddings openaicompat.Usage) float64 {
	if client == nil {
		return 0
	}
	models, err := client.Models(context.Background(), aiopenrouter.EmbeddingRole, "")
	if err != nil {
		return 0
	}
	embeddingPrice := priceFor(models, embeddingModel, true)
	return float64(embeddings.PromptTokens) * embeddingPrice
}

func priceFor(models []aiopenrouter.Model, id string, prompt bool) float64 {
	for _, model := range models {
		if model.ID != id {
			continue
		}
		raw := model.CompletionPricePerToken
		if prompt {
			raw = model.PromptPricePerToken
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < 0 {
			return 0
		}
		return value
	}
	return 0
}

func ratio(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total)
}

func printReport(report summary, keywordOnly bool, embeddingModel string) {
	fmt.Printf("Retrieval gate: %d queries, top-%d hit rate\n\n", report.Queries, report.TopN)
	fmt.Printf("%-4s %-8s %-8s %s\n", "#", "keyword", "semantic", "query")
	for index, row := range report.Results {
		semantic := "-"
		if !keywordOnly {
			semantic = rankLabel(row.SemanticRank)
		}
		fmt.Printf("%-4d %-8s %-8s %s\n", index+1, rankLabel(row.KeywordRank), semantic, row.Query)
	}
	fmt.Println()
	fmt.Printf("Keyword  hit rate %.0f%%  avg %.1f ms\n", report.KeywordHitRate*100, report.KeywordAvgMillis)
	if keywordOnly {
		fmt.Println("Semantic not measured (-keyword-only).")
		return
	}
	fmt.Printf("Semantic hit rate %.0f%%  avg %.1f ms  (embedding %s)\n",
		report.SemanticHitRate*100, report.SemanticAvgMillis, embeddingModel)
	fmt.Printf("Provider usage: %d prompt tokens, estimated $%.6f\n",
		report.PromptTokens, report.EstimatedUSD)
	if report.GatePassed {
		fmt.Println("GATE: PASS — semantic top-N hit rate beats the keyword baseline.")
	} else {
		fmt.Println("GATE: FAIL — semantic did not beat the keyword baseline; keep search keyword-only.")
	}
}

func rankLabel(rank int) string {
	if rank <= 0 {
		return "miss"
	}
	return "#" + strconv.Itoa(rank)
}

func allStatuses() []string {
	return []string{"proposed", "accepted", "deprecated", "superseded", "rejected"}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "rag-eval: %v\n", err)
	os.Exit(1)
}
