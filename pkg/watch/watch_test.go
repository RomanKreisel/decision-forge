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
		OnChange: func(ChangeSet) { events.Add(1) },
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
		OnChange: func(ChangeSet) { events.Add(1) },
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

func TestWatcher_ReportsChangeSetAndCoalesces(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "a.md")
	if err := os.WriteFile(existing, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	events := make(chan ChangeSet, 4)
	w := New(Options{
		Dirs:     []string{dir},
		Interval: 10 * time.Millisecond,
		Debounce: 80 * time.Millisecond,
		OnChange: func(cs ChangeSet) { events <- cs },
	})
	w.Start()
	defer w.Stop()

	added := filepath.Join(dir, "b.md")
	if err := os.WriteFile(added, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case cs := <-events:
		if len(cs.Added) != 1 || filepath.Base(cs.Added[0]) != "b.md" {
			t.Fatalf("added = %v, want b.md", cs.Added)
		}
		if len(cs.Changed) != 1 || filepath.Base(cs.Changed[0]) != "a.md" {
			t.Fatalf("changed = %v, want a.md", cs.Changed)
		}
		if len(cs.Removed) != 0 {
			t.Fatalf("removed = %v, want none", cs.Removed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ChangeSet")
	}

	if err := os.Remove(existing); err != nil {
		t.Fatal(err)
	}
	select {
	case cs := <-events:
		if len(cs.Removed) != 1 || filepath.Base(cs.Removed[0]) != "a.md" {
			t.Fatalf("removed = %v, want a.md", cs.Removed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for removal ChangeSet")
	}
}

func TestWatcher_SetDirsNoOpKeepsState(t *testing.T) {
	dir := t.TempDir()
	events := 0
	w := New(Options{
		Dirs:     []string{dir},
		Interval: 10 * time.Millisecond,
		Debounce: 20 * time.Millisecond,
		OnChange: func(ChangeSet) { events++ },
	})
	w.Start()
	defer w.Stop()
	w.SetDirs([]string{dir})
	if got := w.Dirs(); len(got) != 1 || got[0] != dir {
		t.Fatalf("Dirs() = %v, want [%s]", got, dir)
	}
}

func TestWatcher_ReportsSymlinkAdditionWithoutFollowing(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	events := make(chan ChangeSet, 4)
	w := New(Options{
		Dirs:     []string{dir},
		Interval: 10 * time.Millisecond,
		Debounce: 20 * time.Millisecond,
		OnChange: func(cs ChangeSet) { events <- cs },
	})
	w.Start()
	defer w.Stop()
	linkPath := filepath.Join(dir, "linked.md")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		if os.PathSeparator == '\\' {
			t.Skipf("symlink creation is unavailable: %v", err)
		}
		t.Fatal(err)
	}
	select {
	case cs := <-events:
		if len(cs.Added) != 1 || filepath.Base(cs.Added[0]) != "linked.md" {
			t.Fatalf("symlink addition = %+v, want linked.md added", cs)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for symlink addition")
	}
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	select {
	case cs := <-events:
		if len(cs.Removed) != 1 || filepath.Base(cs.Removed[0]) != "linked.md" {
			t.Fatalf("symlink removal = %+v, want linked.md removed", cs)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for symlink removal")
	}
}
