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

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// Options configures a Watcher.
type Options struct {
	// Dirs are the directories to scan (ADR and template directories).
	Dirs []string
	// ExtraFiles are individual files to watch (for example the project
	// configuration files) even when they are outside the scanned directories.
	ExtraFiles []string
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
	dirs    []string
	files   []string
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
	dirs := append([]string(nil), opts.Dirs...)
	files := append([]string(nil), opts.ExtraFiles...)
	opts.Dirs = dirs
	opts.ExtraFiles = files
	return &Watcher{opts: opts, dirs: dirs, files: files, seen: map[string]fileState{}, stop: make(chan struct{}), done: make(chan struct{})}
}

// Start begins polling. It is idempotent.
func (w *Watcher) Start() {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	dirs := append([]string(nil), w.dirs...)
	files := append([]string(nil), w.files...)
	w.mu.Unlock()
	seen := scanDirs(dirs, files)
	w.mu.Lock()
	w.seen = seen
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

// SetDirs replaces the watched directories, for example after a config change
// moves adr_dir or adds a template directory. The new set is scanned
// immediately so changes in the old and new directories are both reported.
func (w *Watcher) SetDirs(dirs []string) {
	next := append([]string(nil), dirs...)
	w.mu.Lock()
	w.opts.Dirs = next
	w.dirs = next
	started := w.started
	w.mu.Unlock()
	if !started {
		return
	}
	w.mu.Lock()
	files := append([]string(nil), w.files...)
	w.mu.Unlock()
	seen := scanDirs(next, files)
	w.mu.Lock()
	w.seen = seen
	w.mu.Unlock()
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
	w.mu.Lock()
	dirs := append([]string(nil), w.dirs...)
	files := append([]string(nil), w.files...)
	w.mu.Unlock()
	current := scanDirs(dirs, files)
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

func scanDirs(dirs, extraFiles []string) map[string]fileState {
	states := map[string]fileState{}
	for _, file := range extraFiles {
		info, err := fsutil.StatWithinRoot(filepath.Dir(file), file)
		if err != nil || info.IsDir() {
			continue
		}
		states[file] = fileState{size: info.Size(), modTime: info.ModTime()}
	}
	for _, dir := range dirs {
		if err := fsutil.ValidateDirNotLinked(dir); err != nil {
			continue
		}
		_ = walkWatchDir(dir, dir, func(path string, info os.FileInfo) {
			if ignored(path) {
				return
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".md" && !strings.HasPrefix(filepath.Base(path), ".df-") && !inAttachmentsDir(path) {
				return
			}
			states[path] = fileState{size: info.Size(), modTime: info.ModTime()}
		})
	}
	return states
}

func walkWatchDir(root, dir string, visit func(string, os.FileInfo)) error {
	entries, err := fsutil.ReadDirWithinRoot(root, dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, statErr := fsutil.StatWithinRoot(root, path)
		if statErr != nil {
			continue
		}
		if info.IsDir() {
			if err := walkWatchDir(root, path, visit); err != nil {
				return err
			}
			continue
		}
		if info.Mode().IsRegular() {
			visit(path, info)
		}
	}
	return nil
}

// inAttachmentsDir reports whether a file lives under an attachments
// directory, where non-Markdown files are corpus content too.
func inAttachmentsDir(path string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.EqualFold(segment, "attachments") {
			return true
		}
	}
	return false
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
