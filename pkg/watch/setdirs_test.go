package watch

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatcher_SetDirsWatchesNewDirectory(t *testing.T) {
	oldDir := t.TempDir()
	newDir := t.TempDir()

	var events atomic.Int32
	w := New(Options{
		Dirs:     []string{oldDir},
		Interval: 15 * time.Millisecond,
		Debounce: 20 * time.Millisecond,
		OnChange: func(ChangeSet) { events.Add(1) },
	})
	w.Start()
	defer w.Stop()

	w.SetDirs([]string{newDir})
	if err := os.WriteFile(filepath.Join(newDir, "new-adr.md"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for events.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if events.Load() == 0 {
		t.Fatal("expected a change event after SetDirs watched the new directory")
	}

	before := events.Load()
	if err := os.WriteFile(filepath.Join(oldDir, "old-adr.md"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if got := events.Load(); got != before {
		t.Fatalf("old directory still triggered an event after SetDirs (events %d -> %d)", before, got)
	}
}
