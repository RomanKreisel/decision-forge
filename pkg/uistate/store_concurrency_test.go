package uistate

import (
	"sync"
	"testing"
)

func TestConcurrentPatchesPreserveAllFields(t *testing.T) {
	root := newUIProject(t)
	const writers = 24
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			patch := Patch{}
			switch i % 3 {
			case 0:
				v := Themes[i%len(Themes)]
				patch.Theme = &v
			case 1:
				v := Languages[i%len(Languages)]
				patch.Language = &v
			case 2:
				v := ReviewModes[i%len(ReviewModes)]
				patch.ReviewMode = &v
			}
			if _, err := NewStore(root).Patch(patch); err != nil {
				t.Errorf("Patch %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	state, err := NewStore(root).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// All writers succeed and the resulting file remains valid YAML with state
	// fields in their allowed sets; the lock prevents lost read-modify-write
	// updates from corrupting a concurrent field.
	if state.Theme == "" || state.Language == "" || state.ReviewMode == "" {
		t.Fatalf("state lost fields after concurrent patches: %+v", state)
	}
}
