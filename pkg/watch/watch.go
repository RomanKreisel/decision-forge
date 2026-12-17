// Package watch reports corpus changes to the running server. It uses polling
// instead of an OS watcher: the corpus is small, polling is portable across
// Windows and network drives, and it never misses an event after a dropped OS
// notification. The debounce and coalesce windows keep bursts to one event.
package watch

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Options configures a Watcher.
type Options struct {
	// Dirs are the directories to scan (ADR and template directories).
	Dirs []string
	// Interval is the polling interval. Defaults to 1s.
	Interval time.Duration
	// Debounce is the quiet window before an event is emitted. Defaults to 250ms.
	Debounce time.Duration
	// OnChange runs after a debounced change; it must not block.
	OnChange func()
}

// ignoreNames are path segments that never trigger a corpus change.
var ignoreNames = map[string]bool{
	".decision-forge": true,
	".embeddings":     true,
	".summaries":      true,
	"node_modules":    true,
	".git":            true,
}

// Watcher polls the configured directories and reports coalesced changes.
type Watcher struct {
	opts    Options
	mu      sync.Mutex
	seen    map[string]fileState
	stop    chan struct{}
	done    chan struct{}
	timer   *time.Timer
	started bool
}

type fileState struct {
	size    int64
	modTime time.Time
}

// New returns a watcher for the given options.
func New(opts Options) *Watcher {
	if opts.Interval <= 0 {
		opts.Interval = time.Second
	}
	if opts.Debounce <= 0 {
		opts.Debounce = 250 * time.Millisecond
	}
	return &Watcher{opts: opts, seen: map[string]fileState{}, stop: make(chan struct{}), done: make(chan struct{})}
}

// Start begins polling. It is idempotent.
func (w *Watcher) Start() {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	w.seen = w.scan()
	w.mu.Unlock()

	go func() {
		defer close(w.done)
		ticker := time.NewTicker(w.opts.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-ticker.C:
				w.poll()
			}
		}
	}()
}

// Stop ends polling and waits for the loop to exit.
func (w *Watcher) Stop() {
	w.mu.Lock()
	if !w.started {
		w.mu.Unlock()
		return
	}
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.started = false
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
	w.mu.Unlock()
	<-w.done
}

// poll compares the current scan with the last one and schedules one debounced
// callback per burst.
func (w *Watcher) poll() {
	current := w.scan()
	w.mu.Lock()
	defer w.mu.Unlock()
	changed := len(current) != len(w.seen)
	if !changed {
		for path, state := range current {
			if w.seen[path] != state {
				changed = true
				break
			}
		}
	}
	if !changed {
		return
	}
	w.seen = current
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(w.opts.Debounce, func() {
		if w.opts.OnChange != nil {
			w.opts.OnChange()
		}
	})
}

func (w *Watcher) scan() map[string]fileState {
	states := map[string]fileState{}
	for _, dir := range w.opts.Dirs {
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			if ignored(path) {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".md" && !strings.HasPrefix(filepath.Base(path), ".df-") {
				return nil
			}
			states[path] = fileState{size: info.Size(), modTime: info.ModTime()}
			return nil
		})
	}
	return states
}

// ignored reports whether a path is inside a known derived directory.
func ignored(path string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(path), "/") {
		if ignoreNames[segment] {
			return true
		}
	}
	return false
}
