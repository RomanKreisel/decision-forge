package adr

import (
	"path/filepath"
	"sync"
)

// projectLocks serializes check-and-replace per ADR directory inside one
// process. It is an optimization and a test aid, never the cross-process
// guarantee: external writers do not honor it, which is why every write still
// re-reads and compares content.
var projectLocks sync.Map

func (r *FSAdrRepository) projectLock() *sync.Mutex {
	return projectLockForDir(r.dir)
}

// projectLockForDir returns the shared in-process lock for one ADR directory.
// Attachments and the ADR repository use the same key so edits to an owner ADR
// and its attachment folder serialize within the process. It is an
// optimization; cross-process safety still comes from content comparisons.
func projectLockForDir(dir string) *sync.Mutex {
	key, err := filepath.Abs(dir)
	if err != nil {
		key = dir
	}
	if resolved, evalErr := filepath.EvalSymlinks(key); evalErr == nil {
		key = resolved
	}
	actual, _ := projectLocks.LoadOrStore(key, &sync.Mutex{})
	return actual.(*sync.Mutex)
}
