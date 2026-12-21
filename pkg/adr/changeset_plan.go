package adr

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// PlanChangeSet renders and validates a set of ADR writes without touching the
// disk. It is the single planning path used by the AI change-set tool and the
// revert flow: identity collisions, reference normalization, canonical
// filenames for creates, and the baseline ETags are all resolved here, so the
// resulting plan can be applied atomically through ApplyChangeSet.
func (r *FSAdrRepository) PlanChangeSet(changes []Change) (*ChangeSetPlan, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if len(changes) == 0 {
		return nil, invalidChangeSet("at least one change is required")
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	r.mergeDiagnostics(diagnostics)
	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, err
	}

	byUUID := make(map[string]*FSAdr, len(entries))
	byTitle := make(map[string]*FSAdr, len(entries))
	byFilename := make(map[string]*FSAdr, len(entries))
	for _, entry := range entries {
		byUUID[strings.ToLower(entry.Frontmatter.ID)] = entry
		byTitle[normalizeTitle(entry.Title)] = entry
		byFilename[strings.ToLower(filepath.Base(entry.Path))] = entry
	}

	plannedUUID := make(map[string]bool, len(changes))
	plannedTitle := make(map[string]bool, len(changes))
	createUUIDs := make(map[string]bool, len(changes))

	// First pass: validate structure and identity, and collect creates so a
	// later update/reference in the same set can resolve them.
	type prepared struct {
		change   Change
		current  *FSAdr
		filename string
	}
	preparedChanges := make([]prepared, 0, len(changes))
	for i, change := range changes {
		if change.ADR == nil {
			return nil, invalidChangeSet("change %d has no ADR document", i)
		}
		switch change.Operation {
		case OpCreate:
			a := change.ADR
			id := strings.TrimSpace(a.Frontmatter.ID)
			if id == "" {
				return nil, invalidChangeSet("change %d: create requires an id", i)
			}
			parsed, parseErr := uuid.Parse(id)
			if parseErr != nil || UUIDVersion(parsed) != 4 || !isCanonicalUUIDv4(id) {
				return nil, invalidChangeSet("change %d: id %q is not a canonical lowercase UUID v4", i, id)
			}
			key := strings.ToLower(id)
			if plannedUUID[key] {
				return nil, invalidChangeSet("change %d: id %q is created twice", i, id)
			}
			if _, exists := byUUID[key]; exists {
				return nil, &ErrDuplicateIdentity{Kind: "uuid", Value: id, Paths: []string{filepath.Base(byUUID[key].Path)}}
			}
			titleKey := normalizeTitle(a.Title)
			if titleKey == "" {
				return nil, invalidChangeSet("change %d: create requires a title", i)
			}
			if plannedTitle[titleKey] {
				return nil, &ErrDuplicateIdentity{Kind: "title", Value: a.Title, Paths: []string{CanonicalFilename(a)}}
			}
			if existing, exists := byTitle[titleKey]; exists {
				return nil, &ErrDuplicateIdentity{Kind: "title", Value: a.Title, Paths: []string{filepath.Base(existing.Path)}}
			}
			if kebab := toKebab(a.Title); kebab == "" {
				return nil, invalidChangeSet("change %d: title produces an empty slug", i)
			}
			plannedUUID[key] = true
			plannedTitle[titleKey] = true
			createUUIDs[key] = true
			preparedChanges = append(preparedChanges, prepared{change: change, filename: CanonicalFilename(a)})
		case OpUpdate:
			id := strings.TrimSpace(change.UUID)
			if id == "" {
				id = strings.TrimSpace(change.ADR.Frontmatter.ID)
			}
			if id == "" {
				return nil, invalidChangeSet("change %d: update requires a UUID", i)
			}
			if change.ADR.Frontmatter.ID != "" && !strings.EqualFold(change.ADR.Frontmatter.ID, id) {
				return nil, ErrIDImmutable
			}
			key := strings.ToLower(id)
			if plannedUUID[key] {
				return nil, invalidChangeSet("change %d: id %q is targeted twice", i, id)
			}
			if createUUIDs[key] {
				return nil, invalidChangeSet("change %d: id %q is created and updated in one set", i, id)
			}
			current, ok := byUUID[key]
			if !ok {
				return nil, fmt.Errorf("ADR with UUID %q not found: %w", id, ErrNotFound)
			}
			titleKey := normalizeTitle(change.ADR.Title)
			if titleKey == "" {
				return nil, invalidChangeSet("change %d: update requires a title", i)
			}
			if plannedTitle[titleKey] {
				return nil, &ErrDuplicateIdentity{Kind: "title", Value: change.ADR.Title, Paths: []string{filepath.Base(current.Path)}}
			}
			if existing, exists := byTitle[titleKey]; exists && existing.Path != current.Path {
				return nil, &ErrDuplicateIdentity{Kind: "title", Value: change.ADR.Title, Paths: []string{filepath.Base(existing.Path)}}
			}
			plannedUUID[key] = true
			plannedTitle[titleKey] = true
			change.UUID = id
			preparedChanges = append(preparedChanges, prepared{change: change, current: current, filename: filepath.Base(current.Path)})
		default:
			return nil, invalidChangeSet("change %d: unknown operation %q", i, change.Operation)
		}
	}

	// Build the lookup over the corpus as it will exist after the set, keyed by
	// UUID. Existing ADRs keep their on-disk filename until the fixer runs;
	// creates use their canonical filename. This keeps stored references valid
	// in plain Markdown viewers.
	lookup := SlugLookup{}
	for _, entry := range entries {
		key := strings.ToLower(entry.Frontmatter.ID)
		if plannedUUID[key] && !createUUIDs[key] {
			// replaced below by the planned document
			continue
		}
		lookup[entry.Frontmatter.ID] = slugOfFilename(entry.Path)
	}
	for _, p := range preparedChanges {
		slug := slugOfFilename(filepath.Join(r.dir, p.filename))
		lookup[p.change.ADR.Frontmatter.ID] = slug
	}

	plan := &ChangeSetPlan{}
	for _, p := range preparedChanges {
		a := p.change.ADR
		oldBytes := []byte(nil)
		if p.current != nil {
			oldBytes = p.current.data
			if oldBytes == nil {
				read, _, readErr := readFileStableWithinRoot(r.dir, p.current.Path)
				if readErr != nil {
					return nil, fmt.Errorf("read %s: %w", filepath.Base(p.current.Path), readErr)
				}
				oldBytes = read
				p.current.data = read
				p.current.etag = ComputeETag(read)
			}
			// Preserve comments, key order, scalar styles, BOM, and line
			// endings exactly as a manual edit does.
			a.raw = p.current.raw
		} else {
			a.raw = nil
		}
		if err := r.normalizePlannedReferences(a, lookup); err != nil {
			return nil, err
		}
		newBytes, err := marshalADR(a)
		if err != nil {
			return nil, fmt.Errorf("marshal change for %s: %w", p.filename, err)
		}
		plan.Resulting = append(plan.Resulting, a)
		if p.current != nil && bytes.Equal(oldBytes, newBytes) {
			continue
		}
		file := PlannedFile{
			UUID:        a.Frontmatter.ID,
			Operation:   p.change.Operation,
			Path:        p.filename,
			OldContent:  string(oldBytes),
			NewContent:  string(newBytes),
			AppliedETag: string(ComputeETag(newBytes)),
			ADR:         a,
		}
		if p.current != nil {
			file.BaselineETag = string(ComputeETag(oldBytes))
		}
		plan.Files = append(plan.Files, file)
	}

	if len(plan.Files) == 0 {
		return nil, ErrNoChanges
	}
	return plan, nil
}

// normalizePlannedReferences is normalizeReferences against an explicit
// lookup instead of the current on-disk corpus, so an in-set create resolves.
func (r *FSAdrRepository) normalizePlannedReferences(a *ADR, lookup SlugLookup) error {
	if r.bodyLinkAdapter != nil {
		a.Body = r.bodyLinkAdapter.Relativize(a.Body, lookup)
		var unresolved []string
		for _, dest := range scanBodyAdrRefs(a.Body) {
			unresolved = append(unresolved, dest)
		}
		if len(unresolved) > 0 {
			return fmt.Errorf("%w: %s", ErrUnresolvedBodyLink, strings.Join(unresolved, ", "))
		}
	}
	if strings.TrimSpace(a.Frontmatter.SupersededBy) != "" {
		normalized, ok := RelativizeSupersededBy(a.Frontmatter.SupersededBy, lookup)
		if !ok {
			return fmt.Errorf("%w: %q", ErrUnresolvedSupersededBy, a.Frontmatter.SupersededBy)
		}
		a.Frontmatter.SupersededBy = normalized
	}
	return nil
}

// slugOfFilename returns the title slug portion of "<slug>_<uuid>.md".
func slugOfFilename(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), ".md")
	if slug, _, ok := strings.CutLast(base, "_"); ok {
		return slug
	}
	return base
}

// scanBodyAdrRefs lists adr:// destinations left in a body after relativizing.
func scanBodyAdrRefs(body string) []string {
	var out []string
	bodylinks.Scan(body, func(m bodylinks.LinkMatch) {
		if strings.HasPrefix(strings.ToLower(m.Destination), "adr://") &&
			!strings.HasPrefix(strings.ToLower(m.Destination), "adr://attachment/") {
			out = append(out, m.Destination)
		}
	})
	return out
}
