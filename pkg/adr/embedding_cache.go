package adr

import (
	"fmt"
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
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("read ADR directory for %s-cache cleanup: %w", strings.Trim(subdir, "."), err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(strings.ToLower(name), ".json") {
				continue
			}
			if err := os.Remove(filepath.Join(targetDir, name)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove %s cache %s: %w", subdir, name, err)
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
