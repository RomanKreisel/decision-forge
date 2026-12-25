package adrstore

import (
	"fmt"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// RepairBrokenReferences rewrites same-directory links and supersededBy values
// that point at a file that no longer exists while its UUID still exists under
// a different filename. It is the repair path after a rename whose reference
// rewrite was interrupted (no operation journal, see the external-writer ADR).
//
// Every changed file is written through the same compare-and-swap path as a
// normal update; a concurrent edit stops the repair instead of overwriting it.
func (r *FSAdrRepository) RepairBrokenReferences() (int, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	entries, _, err := r.loadFullEntriesForOperation()
	if err != nil {
		return 0, err
	}
	byUUID := make(map[string]string, len(entries))
	existing := make(map[string]bool, len(entries))
	for _, entry := range entries {
		filename := filepath.Base(entry.Path)
		existing[filename] = true
		if id := strings.ToLower(entry.Frontmatter.ID); id != "" {
			byUUID[id] = filename
		}
	}

	repaired := 0
	for _, entry := range entries {
		data, err := adrOps.readFileWithinRoot(r.dir, entry.Path)
		if err != nil {
			return repaired, fmt.Errorf("read %s for reference repair: %w", filepath.Base(entry.Path), err)
		}
		parsed, err := adr.ParseBytes(data)
		if err != nil {
			continue
		}

		body := bodylinks.Walk(parsed.Body, func(m bodylinks.LinkMatch) (string, bool) {
			target, ok := repairTarget(m.Destination, existing, byUUID)
			if !ok {
				return m.Destination, false
			}
			return target, true
		})
		changed := body != parsed.Body
		parsed.Body = body

		value := parsed.Frontmatter.SupersededBy
		if value != "" && !strings.Contains(value, "://") {
			if ref, ok := adr.ParseAdrRefValue(value); ok {
				filename := byUUID[strings.ToLower(ref.UUID)]
				if filename != "" && value != filename && !existing[value] {
					parsed.Frontmatter.SupersededBy = filename
					changed = true
				}
			}
		}

		if !changed {
			continue
		}
		content, err := marshalADR(parsed)
		if err != nil {
			return repaired, fmt.Errorf("marshal repaired %s: %w", filepath.Base(entry.Path), err)
		}
		if err := r.replaceChecked(entry.Path, adr.ComputeETag(data), content); err != nil {
			return repaired, fmt.Errorf("write repaired %s: %w", filepath.Base(entry.Path), err)
		}
		r.patchSnapshotEntry(entry.Path, content)
		repaired++
	}
	r.notifyAllContentWrites()
	return repaired, nil
}

// repairTarget maps a relative link whose file is missing to the current
// filename of the same UUID, preserving any fragment.
func repairTarget(destination string, existing map[string]bool, byUUID map[string]string) (string, bool) {
	path, fragment := destination, ""
	if i := strings.IndexByte(destination, '#'); i >= 0 {
		path, fragment = destination[:i], destination[i:]
	}
	if strings.ContainsAny(path, `/\`) || !strings.HasSuffix(strings.ToLower(path), ".md") {
		return "", false
	}
	if existing[path] {
		return "", false
	}
	id := uuidFromFilename(path)
	if id == "" {
		return "", false
	}
	filename := byUUID[id]
	if filename == "" || filename == path {
		return "", false
	}
	return filename + fragment, true
}

// uuidFromFilename extracts the lowercased UUID from an ADR filename of the
// shape <slug>_<uuid>.md.
func uuidFromFilename(filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	_, id, ok := strings.CutLast(base, "_")
	if !ok || id == "" {
		return ""
	}
	id = strings.ToLower(id)
	if !uuidPattern.MatchString(id) {
		return ""
	}
	return id
}
