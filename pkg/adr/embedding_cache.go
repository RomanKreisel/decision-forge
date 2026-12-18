package adr

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	embeddingSidecarDir   = ".embeddings"
	embeddingSidecarInfix = ".embedding."
	summarySidecarDir     = ".summaries"
	summarySidecarInfix   = ".summary."
)

// RemoveEmbeddingCacheSidecars removes only files reserved for embedding
// caches belonging to adrPath. It removes sidecars from the .embeddings
// subdirectory and any legacy sidecars stored next to the ADR. Missing cache
// files are harmless.
func RemoveEmbeddingCacheSidecars(adrPath string) error {
	return removeSidecars(adrPath, embeddingSidecarDir, embeddingSidecarInfix)
}

// RemoveSummaryCacheSidecars removes only files reserved for LLM summary
// caches belonging to adrPath. Missing cache files are harmless.
func RemoveSummaryCacheSidecars(adrPath string) error {
	return removeSidecars(adrPath, summarySidecarDir, summarySidecarInfix)
}

func removeSidecars(adrPath, subdir, infix string) error {
	dir := filepath.Dir(adrPath)
	prefix := filepath.Base(adrPath) + infix
	removeFrom := func(targetDir string) error {
		entries, err := os.ReadDir(targetDir)
		if err != nil {
			// Sidecar cleanup is best-effort: an absent or transiently busy
			// cache directory must never fail an ADR update or delete.
			return nil
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(strings.ToLower(name), ".json") {
				continue
			}
			if err := os.Remove(filepath.Join(targetDir, name)); err != nil && !os.IsNotExist(err) {
				// Sidecars are disposable. A transient lock from a background
				// updater must never fail an ADR update or delete; cleanup can
				// remove the leftover file later.
				continue
			}
		}
		return nil
	}
	if err := removeFrom(filepath.Join(dir, subdir)); err != nil {
		return err
	}
	// Legacy summary sidecars never lived beside the ADR, but keeping the
	// cleanup symmetric makes the helper safe for any future layout.
	if subdir == embeddingSidecarDir {
		return removeFrom(dir)
	}
	return nil
}
