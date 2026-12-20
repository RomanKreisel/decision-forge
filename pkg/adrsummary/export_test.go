package adrsummary

import (
	"context"
	"fmt"
	"os"
	"testing"
)

func TestCachedAndGenerateIDsOnlyTouchRequestedADRs(t *testing.T) {
	dir := t.TempDir()
	_, firstID, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite.")
	_, secondID, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go.")
	completer := &fakeCompleter{}
	service := NewService(dir, "test/model", completer)

	cached, missing, err := service.Cached([]string{firstID})
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 0 || len(missing) != 1 || missing[0] != firstID {
		t.Fatalf("cached=%v missing=%v", cached, missing)
	}
	generated, err := service.GenerateIDs(context.Background(), []string{firstID}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 1 || generated[firstID].Summary == "" {
		t.Fatalf("generated=%v", generated)
	}
	if len(completer.inputs) != 1 || len(completer.inputs[0]) != 1 || completer.inputs[0][0].ID != firstID {
		t.Fatalf("generated outside the request: %#v", completer.inputs)
	}
	cached, missing, err = service.Cached([]string{firstID, secondID})
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 1 || len(missing) != 1 || missing[0] != secondID {
		t.Fatalf("after cache: cached=%v missing=%v", cached, missing)
	}
}

func TestResolveForExportPolicies(t *testing.T) {
	dir := t.TempDir()
	_, id, _ := writeTestADR(t, dir, 0, "Only Decision", "Use Go.")
	_, err := NewService(dir, "test/model", nil).ResolveForExport(context.Background(), []string{id}, ExportRequire, true)
	if err == nil {
		t.Fatal("require without a provider must fail")
	}
	resolution, err := NewService(dir, "test/model", nil).ResolveForExport(context.Background(), []string{id}, ExportAuto, true)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Used || len(resolution.Summaries) != 0 {
		t.Fatalf("auto fallback = %#v", resolution)
	}
	off, err := NewService(dir, "test/model", &fakeCompleter{}).ResolveForExport(context.Background(), []string{id}, ExportOff, true)
	if err != nil || off.Used {
		t.Fatalf("off = %#v err=%v", off, err)
	}
}

func TestGenerateIDsRetriesPartialBatch(t *testing.T) {
	dir := t.TempDir()
	_, firstID, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite.")
	_, secondID, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go.")
	attempt := 0
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		attempt++
		if attempt == 1 {
			return defaultSummaryResponse(inputs[:1]), nil
		}
		return defaultSummaryResponse(inputs), nil
	}}
	service := NewService(dir, "test/model", completer)

	generated, err := service.GenerateIDs(context.Background(), []string{firstID, secondID}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 2 || generated[firstID].Summary == "" || generated[secondID].Summary == "" {
		t.Fatalf("generated=%v", generated)
	}
	if completer.calls != 2 {
		t.Fatalf("calls = %d, want initial plus one retry", completer.calls)
	}
}

func TestGenerateIDsFallsBackToSingleADRsAfterBatchRetries(t *testing.T) {
	dir := t.TempDir()
	_, firstID, _ := writeTestADR(t, dir, 0, "First Decision", "Use SQLite.")
	_, secondID, _ := writeTestADR(t, dir, 1, "Second Decision", "Use Go.")
	singleCalls := 0
	completer := &fakeCompleter{respond: func(inputs []summaryInput) (string, error) {
		if len(inputs) > 1 {
			return defaultSummaryResponse(inputs[:1]), nil
		}
		singleCalls++
		if singleCalls <= maxSummaryRetries {
			return `{"summaries":[]}`, nil
		}
		return defaultSummaryResponse(inputs), nil
	}}
	service := NewService(dir, "test/model", completer)

	generated, err := service.GenerateIDs(context.Background(), []string{firstID, secondID}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 2 || generated[firstID].Summary == "" || generated[secondID].Summary == "" {
		t.Fatalf("generated=%v", generated)
	}
	if completer.calls != maxSummaryRetries+2 {
		t.Fatalf("calls = %d, want batch retries plus one single-ADR call", completer.calls)
	}
}

func TestGenerateIDsWithoutCacheLeavesNoSidecars(t *testing.T) {
	dir := t.TempDir()
	_, id, _ := writeTestADR(t, dir, 0, "Only Decision", "Use Go.")
	service := NewService(dir, "test/model", &fakeCompleter{})
	if _, err := service.GenerateIDs(context.Background(), []string{id}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir + "/" + DirName); !os.IsNotExist(err) {
		t.Fatalf("summary sidecar directory was created: %v", err)
	}
}

func TestEnrichLimitedCapsGenerationButReturnsCachedSummaries(t *testing.T) {
	dir := t.TempDir()
	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		_, id, _ := writeTestADR(t, dir, i, fmt.Sprintf("Decision %d", i), "Body.")
		ids = append(ids, id)
	}
	completer := &fakeCompleter{}
	service := NewService(dir, "test/model", completer)

	summaries, err := service.EnrichLimited(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 2 {
		t.Fatalf("generated summaries = %d, want capped at 2", len(summaries))
	}
	requested := 0
	for _, batch := range completer.inputs {
		requested += len(batch)
	}
	if requested != 2 {
		t.Fatalf("provider received %d documents, want at most 2", requested)
	}
	if completer.calls != 1 {
		t.Fatalf("provider calls = %d, want one bounded batch", completer.calls)
	}
	for _, id := range ids[:2] {
		if summaries[id].Summary == "" {
			t.Errorf("missing generated summary for %s", id)
		}
	}

	// The next call reuses the cached sidecars and generates the next bounded
	// batch; all cached summaries are returned alongside the generated ones.
	completer.calls = 0
	all, err := service.EnrichLimited(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 || completer.calls != 1 {
		t.Fatalf("second call summaries=%d calls=%d, want four cached/generated with one call", len(all), completer.calls)
	}
	completer.calls = 0
	final, err := service.EnrichLimited(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(final) != 5 || completer.calls != 1 {
		t.Fatalf("third call summaries=%d calls=%d, want all five with one call", len(final), completer.calls)
	}
	completer.calls = 0
	cachedOnly, err := service.EnrichLimited(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(cachedOnly) != 5 || completer.calls != 0 {
		t.Fatalf("cached call summaries=%d calls=%d, want all five with no provider call", len(cachedOnly), completer.calls)
	}
}
