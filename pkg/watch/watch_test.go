package watch

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatcher_ReportsOneEventPerBurst(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.md")
	if err := os.WriteFile(file, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}

	var events atomic.Int32
	// The debounce window must comfortably exceed the burst plus polling
	// jitter: with a 40ms window a loaded machine can stretch the 25ms write
	// loop (or delay a poll) past the timer and split the burst into two events.
	const debounce = 250 * time.Millisecond
	w := New(Options{
		Dirs:     []string{dir},
		Interval: 20 * time.Millisecond,
		Debounce: debounce,
		OnChange: func() { events.Add(1) },
	})
	w.Start()
	defer w.Stop()

	// A burst of writes inside the debounce window must coalesce.
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(file, []byte{byte('a' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(debounce + 350*time.Millisecond)
	if got := events.Load(); got != 1 {
		t.Fatalf("events = %d, want 1 for a burst", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(debounce + 350*time.Millisecond)
	if got := events.Load(); got != 2 {
		t.Fatalf("events = %d, want 2 after a second change", got)
	}
}

func TestWatcher_IgnoresDerivedDirectories(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, ".embeddings")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}

	var events atomic.Int32
	w := New(Options{
		Dirs:     []string{dir},
		Interval: 20 * time.Millisecond,
		Debounce: 20 * time.Millisecond,
		OnChange: func() { events.Add(1) },
	})
	w.Start()
	defer w.Stop()

	if err := os.WriteFile(filepath.Join(cache, "x.embedding.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if got := events.Load(); got != 0 {
		t.Fatalf("events = %d, want 0 for derived state", got)
	}
}
