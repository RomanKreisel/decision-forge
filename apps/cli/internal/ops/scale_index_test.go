package ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/aisearch"
)

// scaleEmbedder returns a deterministic query vector orthogonal-ish to every
// document vector so a search returns exactly minResults hits and performs
// only top-K body reads.
type scaleEmbedder struct {
	dim int
}

func (e *scaleEmbedder) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	out := make([][]float64, len(inputs))
	for i, input := range inputs {
		vec := make([]float64, e.dim)
		if input == "scale query" {
			vec[0] = 1
		} else {
			vec[0] = 0.1
			if e.dim > 1 {
				vec[1] = math.Sqrt(1 - 0.01)
			}
		}
		out[i] = vec
	}
	return out, nil
}

type scaleCompleter struct{}

func (scaleCompleter) CompleteChat(_ context.Context, _ string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	for _, message := range messages {
		if message.Role != provider.RoleUser {
			continue
		}
		var payload struct {
			Candidates []struct {
				ID string `json:"id"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal([]byte(message.Content), &payload); err != nil {
			continue
		}
		hits := make([]map[string]string, 0, len(payload.Candidates))
		for _, candidate := range payload.Candidates {
			hits = append(hits, map[string]string{"id": candidate.ID, "rating": string(aisearch.RatingHigh)})
		}
		encoded, _ := json.Marshal(map[string]any{"hits": hits})
		return string(encoded), provider.Usage{}, nil
	}
	return `{"hits":[]}`, provider.Usage{}, nil
}

type scaleIndexResult struct {
	Size           int     `json:"size"`
	ColdCorpusMS   float64 `json:"coldCorpusIndexMs"`
	ColdVectorMS   float64 `json:"coldVectorLoadMs"`
	ColdSidecars   int     `json:"coldSidecarReads"`
	WarmTotalMS    float64 `json:"warmTotalMs"`
	WarmLocalMS    float64 `json:"warmLocalOverheadMs"`
	WarmCorpusMS   float64 `json:"warmCorpusIndexMs"`
	WarmVectorMS   float64 `json:"warmVectorLoadMs"`
	WarmCosineMS   float64 `json:"warmCosineMs"`
	WarmBodyMS     float64 `json:"warmBodyReadMs"`
	WarmRerankMS   float64 `json:"warmRerankAnswerMs"`
	WarmSidecars   int     `json:"warmSidecarReads"`
	WarmEmbedded   int     `json:"warmEmbeddedDocs"`
	WarmBodyReads  int     `json:"warmBodyReads"`
	WarmProviderMS float64 `json:"warmProviderMs"`
}

// TestScaleSemanticIndex is the opt-in semantic-search scale harness. It
// creates real ADR files and disposable embedding sidecars, then reports cold
// and warm phase breakdowns. Run with:
//
//	DF_SCALE_SIZES=10,100,1000,10000 go test ./apps/cli/internal/ops -run '^TestScaleSemanticIndex$' -v -timeout 0
//
// Optional: DF_SCALE_VECTOR_DIM (default 1536), DF_SCALE_BODY_BYTES (default
// 4096), DF_SCALE_MODEL (default scale/embedding-model), DF_SCALE_REPORT.
func TestScaleSemanticIndex(t *testing.T) {
	sizesEnv := strings.TrimSpace(os.Getenv("DF_SCALE_SIZES"))
	if sizesEnv == "" {
		t.Skip("set DF_SCALE_SIZES=10,100,1000,10000 to run the semantic index scale harness")
	}
	dim := envInt(t, "DF_SCALE_VECTOR_DIM", 1536)
	bodyBytes := envInt(t, "DF_SCALE_BODY_BYTES", 4096)
	model := strings.TrimSpace(os.Getenv("DF_SCALE_MODEL"))
	if model == "" {
		model = "scale/embedding-model"
	}
	sizes, err := parseScaleSizes(sizesEnv)
	if err != nil {
		t.Fatalf("DF_SCALE_SIZES: %v", err)
	}
	embedder := &scaleEmbedder{dim: dim}
	completer := scaleCompleter{}
	var report []scaleIndexResult
	for _, size := range sizes {
		dir := t.TempDir()
		setupStart := time.Now()
		writeScaleCorpus(t, dir, size, bodyBytes, model, dim)
		t.Logf("ADRs=%d sidecars prepared in %.2fs (dim=%d bodyBytes=%d)", size, time.Since(setupStart).Seconds(), dim, bodyBytes)

		// Cold: brand-new repository metadata index and vector index.
		repo := adrstore.NewFSAdrRepository(dir)
		coldService := configuredRagService(dir, model, embedder, repo, nil)
		coldStart := time.Now()
		coldResult, coldBreakdown, err := coldService.SearchWithBreakdown(context.Background(), "scale query", []string{"accepted"})
		coldWall := time.Since(coldStart)
		if err != nil {
			t.Fatalf("cold search for %d ADRs: %v", size, err)
		}
		if coldBreakdown.SidecarReads != size {
			t.Fatalf("cold sidecar reads = %d, want %d", coldBreakdown.SidecarReads, size)
		}
		if len(coldResult.Hits) != 10 {
			t.Fatalf("cold hits = %d, want 10", len(coldResult.Hits))
		}

		// Warm: same long-lived repository snapshot and vector index.
		warmStart := time.Now()
		warmResult, warmBreakdown, err := coldService.SearchWithBreakdown(context.Background(), "scale query", []string{"accepted"})
		warmWall := time.Since(warmStart)
		if err != nil {
			t.Fatalf("warm search for %d ADRs: %v", size, err)
		}
		if warmBreakdown.SidecarReads != 0 {
			t.Fatalf("warm sidecar reads = %d, want 0", warmBreakdown.SidecarReads)
		}
		if warmBreakdown.EmbeddedDocs != 0 {
			t.Fatalf("warm embedded docs = %d, want 0", warmBreakdown.EmbeddedDocs)
		}
		if warmBreakdown.BodyReadCount != len(warmResult.Hits) || warmBreakdown.BodyReadCount > 10 {
			t.Fatalf("warm body reads = %d for %d hits, want top-K only", warmBreakdown.BodyReadCount, len(warmResult.Hits))
		}
		if len(warmResult.Hits) != len(coldResult.Hits) || warmResult.Hits[0].ID != coldResult.Hits[0].ID {
			t.Fatalf("warm hits differ from cold hits")
		}

		rerankStart := time.Now()
		organized := aisearch.New(completer, "search-model", "rerank prompt", "").OrganizeWithOptions(
			context.Background(), "scale query", warmResult, nil, aisearch.Options{})
		rerankDuration := time.Since(rerankStart)
		if len(organized.Hits) != len(warmResult.Hits) {
			t.Fatalf("rerank hits = %d, want %d", len(organized.Hits), len(warmResult.Hits))
		}

		warmLocal := warmWall - warmBreakdown.ProviderEmbed - rerankDuration
		entry := scaleIndexResult{
			Size:           size,
			ColdCorpusMS:   msFloat(coldBreakdown.CorpusIndex),
			ColdVectorMS:   msFloat(coldBreakdown.VectorLoad),
			ColdSidecars:   coldBreakdown.SidecarReads,
			WarmTotalMS:    msFloat(warmWall),
			WarmLocalMS:    msFloat(warmLocal),
			WarmCorpusMS:   msFloat(warmBreakdown.CorpusIndex),
			WarmVectorMS:   msFloat(warmBreakdown.VectorLoad),
			WarmCosineMS:   msFloat(warmBreakdown.Cosine),
			WarmBodyMS:     msFloat(warmBreakdown.BodyReads),
			WarmRerankMS:   msFloat(rerankDuration),
			WarmSidecars:   warmBreakdown.SidecarReads,
			WarmEmbedded:   warmBreakdown.EmbeddedDocs,
			WarmBodyReads:  warmBreakdown.BodyReadCount,
			WarmProviderMS: msFloat(warmBreakdown.ProviderEmbed),
		}
		report = append(report, entry)
		t.Logf("ADRs=%d cold=(wall=%.2fms corpus=%.2fms vectors=%.2fms sidecars=%d) warm=(wall=%.2fms local=%.2fms corpus=%.2fms vectors=%.2fms cosine=%.2fms bodies=%.2fms [%d] rerank=%.2fms sidecars=%d embeddedDocs=%d)",
			size, msFloat(coldWall), entry.ColdCorpusMS, entry.ColdVectorMS, entry.ColdSidecars,
			entry.WarmTotalMS, entry.WarmLocalMS, entry.WarmCorpusMS, entry.WarmVectorMS,
			entry.WarmCosineMS, entry.WarmBodyMS, entry.WarmBodyReads, entry.WarmRerankMS,
			entry.WarmSidecars, entry.WarmEmbedded)
		if size <= 10000 && warmLocal > 2*time.Second {
			t.Errorf("warm %d local overhead = %v, want < 2s", size, warmLocal)
		}
	}
	if reportPath := strings.TrimSpace(os.Getenv("DF_SCALE_REPORT")); reportPath != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatalf("marshal scale report: %v", err)
		}
		if err := os.WriteFile(reportPath, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write scale report: %v", err)
		}
		t.Logf("wrote scale report to %s", reportPath)
	}
}

func writeScaleCorpus(t *testing.T, dir string, size, bodyBytes int, model string, dim int) {
	t.Helper()
	pad := strings.Repeat("x", max(bodyBytes, 1))
	embedDir := filepath.Join(dir, ".embeddings")
	if err := os.MkdirAll(embedDir, 0o755); err != nil {
		t.Fatalf("create .embeddings: %v", err)
	}
	modelBytes := sha256.Sum256([]byte(model))
	modelHash := hex.EncodeToString(modelBytes[:4])
	var slugBuilder strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(model) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slugBuilder.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			slugBuilder.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(slugBuilder.String(), "-")
	if slug == "" {
		slug = "model"
	}
	docVec := make([]float64, dim)
	docVec[0] = 0.1
	if dim > 1 {
		docVec[1] = math.Sqrt(1 - 0.01)
	}
	generatedAt := time.Now().UTC()
	for i := 0; i < size; i++ {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		title := fmt.Sprintf("Scale Decision %05d", i)
		filename := fmt.Sprintf("scale-decision-%05d_%s.md", i, id)
		content := fmt.Sprintf("---\nid: %q\nstatus: accepted\ndate: 2026-01-01\nnotes: \"\"\nlabels:\n  - Data\n  - Performance\n---\n\n# %s\n\n## Context\n\n%s\n", id, title, pad)
		body := []byte(content)
		if err := os.WriteFile(filepath.Join(dir, filename), body, 0o644); err != nil {
			t.Fatalf("write scale ADR %d: %v", i, err)
		}
		digest := sha256.Sum256(body)
		sidecar := map[string]any{
			"schemaVersion": 1,
			"model":         model,
			"sha256":        hex.EncodeToString(digest[:]),
			"generatedAt":   generatedAt,
			"vector":        docVec,
		}
		data, err := json.Marshal(sidecar)
		if err != nil {
			t.Fatalf("marshal scale sidecar %d: %v", i, err)
		}
		sidecarName := filename + ".embedding." + slug + "-" + modelHash + ".json"
		if err := os.WriteFile(filepath.Join(embedDir, sidecarName), data, 0o644); err != nil {
			t.Fatalf("write scale sidecar %d: %v", i, err)
		}
	}
}

func parseScaleSizes(value string) ([]int, error) {
	parts := strings.Split(value, ",")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid size %q", part)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no sizes")
	}
	return out, nil
}

func envInt(t *testing.T, name string, fallback int) int {
	t.Helper()
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		t.Fatalf("%s=%q must be a positive integer", name, value)
	}
	return n
}

func msFloat(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
