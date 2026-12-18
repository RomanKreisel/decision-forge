package adrsummary

import (
	"context"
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
