package adr

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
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
	removeFrom := func(targetDir, root string) error {
		entries, err := fsutil.ReadDirWithinRoot(root, targetDir)
		if err != nil {
			// Sidecar cleanup is best-effort: an absent or transiently busy
			// cache directory must never fail an ADR update or delete. A linked
			// cache directory is refused rather than traversed.
			return nil
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(strings.ToLower(name), ".json") {
				continue
			}
			if _, err := fsutil.ResolveFileWithinRoot(root, filepath.Join(targetDir, name)); err != nil {
				continue
			}
			if err := fsutil.RemoveWithinRoot(root, filepath.Join(targetDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				// Sidecars are disposable. A transient lock from a background
				// updater must never fail an ADR update or delete; cleanup can
				// remove the leftover file later.
				continue
			}
		}
		return nil
	}
	cacheDir := filepath.Join(dir, subdir)
	if err := removeFrom(cacheDir, dir); err != nil {
		return err
	}
	// Legacy summary sidecars never lived beside the ADR, but keeping the
	// cleanup symmetric makes the helper safe for any future layout.
	if subdir == embeddingSidecarDir {
		return removeFrom(dir, dir)
	}
	return nil
}
