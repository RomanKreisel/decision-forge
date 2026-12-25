package adrstore

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// findDuplicates returns every ADR whose UUID or normalized title matches the
// given values. selfPath, when non-empty, is excluded (an update keeps its own
// identity).
func findDuplicates(entries []*FSAdr, id, title string, selfPath string) (uuidPaths, titlePaths []string) {
	titleKey := adr.NormalizeTitle(title)
	for _, entry := range entries {
		if selfPath != "" && entry.Path == selfPath {
			continue
		}
		if id != "" && strings.EqualFold(entry.Frontmatter.ID, id) {
			uuidPaths = append(uuidPaths, filepath.Base(entry.Path))
		}
		if titleKey != "" && adr.NormalizeTitle(entry.Title) == titleKey {
			titlePaths = append(titlePaths, filepath.Base(entry.Path))
		}
	}
	return uuidPaths, titlePaths
}

// ambiguousPaths groups the paths of every entry that claims uuid.
func ambiguousPaths(entries []*FSAdr, uuid string) []string {
	var paths []string
	for _, entry := range entries {
		if strings.EqualFold(entry.Frontmatter.ID, uuid) {
			paths = append(paths, entry.Path)
		}
	}
	return paths
}

// EnsureWritableCorpus refuses a corpus whose identity cannot be trusted. A
// stale title slug is allowed because the fixer owns it; a mismatched filename
// UUID, a non-conventional filename, and a duplicate UUID or title are not.
func EnsureWritableCorpus(entries []*FSAdr) error {
	var conflicts []adr.IdentityConflict
	for _, entry := range entries {
		path := filepath.Base(entry.Path)
		findings := adr.FilenameFindings(&entry.ADR, entry.Path)
		for _, f := range findings {
			if f.Code == "filenameTitleMismatch" {
				continue
			}
			conflicts = append(conflicts, adr.IdentityConflict{Path: path, Code: f.Code, Message: f.Message})
		}
	}

	byUUID := map[string][]string{}
	byTitle := map[string][]string{}
	for _, entry := range entries {
		if entry.Frontmatter.ID != "" {
			key := strings.ToLower(entry.Frontmatter.ID)
			byUUID[key] = append(byUUID[key], filepath.Base(entry.Path))
		}
		if key := adr.NormalizeTitle(entry.Title); key != "" {
			byTitle[key] = append(byTitle[key], filepath.Base(entry.Path))
		}
	}
	for id, paths := range byUUID {
		if len(paths) > 1 {
			conflicts = append(conflicts, adr.IdentityConflict{
				Path:    paths[0],
				Code:    "duplicateId",
				Message: fmt.Sprintf("ADR id %q is used by %d files: %s", id, len(paths), strings.Join(paths, ", ")),
			})
		}
	}
	for title, paths := range byTitle {
		if len(paths) > 1 {
			conflicts = append(conflicts, adr.IdentityConflict{
				Path:    paths[0],
				Code:    "duplicateTitle",
				Message: fmt.Sprintf("title %q is used by %d files: %s", title, len(paths), strings.Join(paths, ", ")),
			})
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Path != conflicts[j].Path {
			return conflicts[i].Path < conflicts[j].Path
		}
		return conflicts[i].Code < conflicts[j].Code
	})
	return &adr.ErrIdentityDamaged{Conflicts: conflicts}
}
