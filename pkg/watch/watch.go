// Package watch reports corpus changes to the running server. It uses polling
// instead of an OS watcher: the corpus is small, polling is portable across
// Windows and network drives, and it never misses an event after a dropped OS
// notification. The debounce and coalesce windows keep bursts to one event.
package watch

import (
	"os"
	"path/filepath"
	"sort"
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
	OnChange func(ChangeSet)
}

// ChangeSet lists the corpus paths whose state changed since the previous
// poll, coalesced across one debounce window. Paths are absolute as scanned.
type ChangeSet struct {
	Added   []string
	Changed []string
	Removed []string
}

// Empty reports whether the set carries no path changes.
func (c ChangeSet) Empty() bool {
	return len(c.Added) == 0 && len(c.Changed) == 0 && len(c.Removed) == 0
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
	opts       Options
	mu         sync.Mutex
	dirs       []string
	files      []string
	seen       map[string]fileState
	pendingOps []pendingOp
	stop       chan struct{}
	done       chan struct{}
	timer      *time.Timer
	started    bool
}

type fileState struct {
	size    int64
	modTime time.Time
}

type changeKind int

const (
	addedKind changeKind = iota + 1
	changedKind
	removedKind
)

type pendingOp struct {
	path string
	kind changeKind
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

// Dirs returns a copy of the currently watched directory set.
func (w *Watcher) Dirs() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.dirs...)
}

// SetDirs replaces the watched directories, for example after a config change
// moves adr_dir or adds a template directory. A no-op for the same directory
// set does not rescan. The new set is scanned immediately so changes in the
// old and new directories are both reported.
func (w *Watcher) SetDirs(dirs []string) {
	next := append([]string(nil), dirs...)
	w.mu.Lock()
	if sameDirs(w.opts.Dirs, next) {
		w.mu.Unlock()
		return
	}
	w.opts.Dirs = next
	w.dirs = next
	w.pendingOps = nil
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	started := w.started
	files := append([]string(nil), w.files...)
	w.mu.Unlock()
	if !started {
		return
	}
	seen := scanDirs(next, files)
	w.mu.Lock()
	w.seen = seen
	w.mu.Unlock()
}

func sameDirs(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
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
// callback per burst. The callback receives the coalesced added/changed/removed
// path set.
func (w *Watcher) poll() {
	w.mu.Lock()
	dirs := append([]string(nil), w.dirs...)
	files := append([]string(nil), w.files...)
	w.mu.Unlock()
	current := scanDirs(dirs, files)
	w.mu.Lock()
	defer w.mu.Unlock()
	delta := diffScans(w.seen, current)
	if delta.Empty() {
		return
	}
	w.seen = current
	w.pendingOps = append(w.pendingOps, opsFromChangeSet(delta)...)
	if w.timer != nil {
		w.timer.Stop()
	}
	callback := w.opts.OnChange
	if callback == nil {
		w.pendingOps = nil
		return
	}
	w.timer = time.AfterFunc(w.opts.Debounce, func() {
		w.mu.Lock()
		pending := coalesceOps(w.pendingOps)
		w.pendingOps = nil
		w.timer = nil
		cb := callback
		w.mu.Unlock()
		if cb != nil && !pending.Empty() {
			cb(pending)
		}
	})
}

func opsFromChangeSet(cs ChangeSet) []pendingOp {
	ops := make([]pendingOp, 0, len(cs.Added)+len(cs.Changed)+len(cs.Removed))
	for _, path := range cs.Added {
		ops = append(ops, pendingOp{path: path, kind: addedKind})
	}
	for _, path := range cs.Changed {
		ops = append(ops, pendingOp{path: path, kind: changedKind})
	}
	for _, path := range cs.Removed {
		ops = append(ops, pendingOp{path: path, kind: removedKind})
	}
	return ops
}

func coalesceOps(ops []pendingOp) ChangeSet {
	state := map[string]changeKind{}
	order := make([]string, 0)
	for _, op := range ops {
		prev, existed := state[op.path]
		if !existed {
			order = append(order, op.path)
			state[op.path] = op.kind
			continue
		}
		switch {
		case prev == addedKind && op.kind == removedKind:
			delete(state, op.path)
		case prev == removedKind && op.kind == addedKind:
			state[op.path] = changedKind
		case prev == addedKind:
			state[op.path] = addedKind
		default:
			state[op.path] = op.kind
		}
	}
	var out ChangeSet
	for _, path := range order {
		kind, ok := state[path]
		if !ok {
			continue
		}
		switch kind {
		case addedKind:
			out.Added = append(out.Added, path)
		case changedKind:
			out.Changed = append(out.Changed, path)
		case removedKind:
			out.Removed = append(out.Removed, path)
		}
	}
	sort.Strings(out.Added)
	sort.Strings(out.Changed)
	sort.Strings(out.Removed)
	return out
}

func diffScans(previous, current map[string]fileState) ChangeSet {
	var delta ChangeSet
	for path, state := range current {
		old, ok := previous[path]
		if !ok {
			delta.Added = append(delta.Added, path)
			continue
		}
		if old != state {
			delta.Changed = append(delta.Changed, path)
		}
	}
	for path := range previous {
		if _, ok := current[path]; !ok {
			delta.Removed = append(delta.Removed, path)
		}
	}
	sort.Strings(delta.Added)
	sort.Strings(delta.Changed)
	sort.Strings(delta.Removed)
	return delta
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
			// A symlink is rejected by StatWithinRoot (it must never be
			// followed), but its appearance or removal still has to reach the
			// metadata index so the corpus can report a symlink diagnostic.
			if entry.Type()&os.ModeSymlink != 0 {
				if linkInfo, infoErr := entry.Info(); infoErr == nil {
					visit(path, linkInfo)
				}
			}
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
