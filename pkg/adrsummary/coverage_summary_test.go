package adrsummary

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSidecarStatusProgressAndRecalculateCallbacks(t *testing.T) {
	dir := t.TempDir()
	writeTestADR(t, dir, 0, "Alpha Decision", "Body.")
	writeTestADR(t, dir, 1, "Beta Decision", "Body.")
	unconfigured := NewService(dir, "", nil)
	status, err := unconfigured.SidecarStatus()
	if err != nil || status.Configured || status.Total != 2 || status.UpToDate != 0 {
		t.Fatalf("unconfigured status = %+v, err=%v", status, err)
	}

	completer := &fakeCompleter{}
	service := NewService(dir, "model", completer)
	status, err = service.SidecarStatus()
	if err != nil || !status.Configured || status.UpToDate != 0 {
		t.Fatalf("cold status = %+v, err=%v", status, err)
	}
	var progress [][2]int
	summaries, written, err := service.EnrichWithProgress(context.Background(), func(done, total int) {
		progress = append(progress, [2]int{done, total})
	})
	if err != nil || len(summaries) != 2 || written != 2 {
		t.Fatalf("EnrichWithProgress = %v written=%d err=%v", summaries, written, err)
	}
	if len(progress) < 2 || progress[0] != [2]int{0, 2} || progress[len(progress)-1] != [2]int{2, 2} {
		t.Fatalf("progress = %v", progress)
	}
	status, err = service.SidecarStatus()
	if err != nil || status.UpToDate != 2 {
		t.Fatalf("warm status = %+v, err=%v", status, err)
	}

	progress = nil
	recalculated, err := service.RecalculateWithProgress(context.Background(), func(done, total int) {
		progress = append(progress, [2]int{done, total})
	})
	if err != nil || recalculated != 2 {
		t.Fatalf("RecalculateWithProgress = %d, err=%v", recalculated, err)
	}
	if len(progress) < 2 || progress[len(progress)-1] != [2]int{2, 2} {
		t.Fatalf("recalculate progress = %v", progress)
	}
}

func TestEnrichAndRecalculateOneValidationErrors(t *testing.T) {
	dir := t.TempDir()
	path, _, _ := writeTestADR(t, dir, 0, "One Decision", "Body.")
	if _, err := NewService(dir, "", &fakeCompleter{}).Enrich(context.Background()); err == nil {
		t.Fatal("Enrich without model succeeded")
	}
	if _, err := NewService(dir, "model", nil).Enrich(context.Background()); err == nil {
		t.Fatal("Enrich without completer succeeded")
	}
	if _, err := NewService(dir, "", &fakeCompleter{}).RecalculateOne(context.Background(), path); err == nil {
		t.Fatal("RecalculateOne without model succeeded")
	}
	if _, err := NewService(dir, "model", nil).RecalculateOne(context.Background(), path); err == nil {
		t.Fatal("RecalculateOne without completer succeeded")
	}
	service := NewService(dir, "model", &fakeCompleter{})
	if _, err := service.RecalculateOne(context.Background(), filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("RecalculateOne succeeded for a missing file")
	}
	badPath := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(badPath, []byte("not an ADR"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RecalculateOne(context.Background(), badPath); err == nil {
		t.Fatal("RecalculateOne succeeded for malformed content")
	}
	noIDPath := filepath.Join(dir, "noid.md")
	if err := os.WriteFile(noIDPath, []byte("---\nstatus: accepted\ndate: 2026-01-01\n---\n\n# No ID\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RecalculateOne(context.Background(), noIDPath); err == nil {
		t.Fatal("RecalculateOne succeeded for an ADR without id")
	}
	empty := NewService(dir, "model", &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return `{"summaries":[]}`, nil
	}})
	if _, err := empty.RecalculateOne(context.Background(), path); err == nil {
		t.Fatal("RecalculateOne accepted an empty summary response")
	}

	err := &incompleteSummaryBatchError{Requested: 3, Received: 1, Retries: 2}
	if !strings.Contains(err.Error(), "1 of 3") || !strings.Contains(err.Error(), "2 retries") {
		t.Fatalf("incomplete error = %q", err.Error())
	}
}

func TestPreviewCachingAndFailureBranches(t *testing.T) {
	dir := t.TempDir()
	_, id, _ := writeTestADR(t, dir, 0, "Preview Decision", "Body.")
	if _, err := NewService(dir, "", &fakeCompleter{}).Preview(context.Background(), id); err == nil {
		t.Fatal("Preview without model succeeded")
	}
	if _, err := NewService(dir, "model", nil).Preview(context.Background(), id); err == nil {
		t.Fatal("Preview without completer succeeded")
	}

	completer := &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "Short preview.", nil
	}}
	service := NewService(dir, "model", completer)
	preview, err := service.Preview(context.Background(), id)
	if err != nil || preview != "Short preview." {
		t.Fatalf("Preview = %q, err=%v", preview, err)
	}
	calls := completer.calls
	preview, err = service.Preview(context.Background(), id)
	if err != nil || preview != "Short preview." || completer.calls != calls {
		t.Fatalf("cached Preview = %q calls=%d want %d, err=%v", preview, completer.calls, calls, err)
	}
	if _, err := service.Preview(context.Background(), "99999999-9999-4999-8999-999999999999"); !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing Preview error = %v", err)
	}

	empty := NewService(dir, "other-model", &fakeCompleter{respond: func([]summaryInput) (string, error) {
		return "   ", nil
	}})
	if _, err := empty.Preview(context.Background(), id); err == nil || !strings.Contains(err.Error(), "empty ADR preview") {
		t.Fatalf("empty Preview error = %v", err)
	}
	failing := NewService(dir, "third-model", &fakeCompleter{lastError: errors.New("provider down")})
	if _, err := failing.Preview(context.Background(), id); err == nil || !strings.Contains(err.Error(), "generate ADR preview") {
		t.Fatalf("failing Preview error = %v", err)
	}
}
