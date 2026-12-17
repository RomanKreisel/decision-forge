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
	key, err := filepath.Abs(r.dir)
	if err != nil {
		key = r.dir
	}
	actual, _ := projectLocks.LoadOrStore(key, &sync.Mutex{})
	return actual.(*sync.Mutex)
}
