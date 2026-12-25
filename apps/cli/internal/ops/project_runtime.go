package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/watch"
	"github.com/romankreisel/decision-forge/pkg/workspace"
)

// setWatcherDirs connects the corpus watcher so config saves can move its
// watched directory set without restarting the local server.
func (h *APIHandler) setWatcherDirs(updater interface{ SetDirs([]string) }) {
	h.runtimeMu.Lock()
	defer h.runtimeMu.Unlock()
	h.watcherDirsUpdater = updater
}

// configFilesFingerprint hashes config.yml and the personal settings file in
// the OS user config directory. Reading the bytes is deliberate: size/mtime are
// hints and editors or Git can preserve timestamps or write same-size content.
// The fingerprint is only a cache key; config.Load remains the authoritative
// parse and validation.
func configFilesFingerprint(projectRoot string) (string, error) {
	sum := sha256.New()
	configData, err := fsutil.ReadFileWithinRoot(projectRoot, config.ConfigPath(projectRoot))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		sum.Write([]byte("config.yml"))
		sum.Write([]byte{0, 1, 0})
	} else {
		sum.Write([]byte("config.yml"))
		sum.Write([]byte{0})
		sum.Write(configData)
		sum.Write([]byte{0})
	}
	aiData, err := config.ReadAISettingsFile(projectRoot)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, config.ErrMissingProjectID) {
			return "", err
		}
		sum.Write([]byte("ai-settings.yml"))
		sum.Write([]byte{0, 1, 0})
	} else {
		sum.Write([]byte("ai-settings.yml"))
		sum.Write([]byte{0})
		sum.Write(aiData)
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// loadConfig returns the parsed project configuration, reusing the cached value
// while the on-disk configuration bytes are unchanged. API saves and manual
// edits therefore take effect on the next call.
func (h *APIHandler) loadConfig() (*config.Config, error) {
	if h.projectRoot == "" {
		return nil, errors.New("project config not wired")
	}
	if h.stateRootErr != nil {
		return nil, h.stateRootErr
	}
	h.runtimeMu.Lock()
	defer h.runtimeMu.Unlock()
	fp, err := configFilesFingerprint(h.projectRoot)
	if err != nil {
		return nil, fmt.Errorf("fingerprint config: %w", err)
	}
	if h.runtime.config != nil && h.runtime.fingerprint == fp {
		return h.runtime.config, nil
	}
	cfg, err := config.Load(h.projectRoot)
	if err != nil {
		return nil, err
	}
	// config.Load can create or migrate files; refresh the fingerprint against
	// the final on-disk state so the next call hits the cache.
	if after, fpErr := configFilesFingerprint(h.projectRoot); fpErr == nil {
		fp = after
	}
	h.runtime.config = cfg
	h.runtime.fingerprint = fp
	// A config change can move the ADR directory or templates.
	h.runtime.service = nil
	h.runtime.observerInstalled = false
	h.runtime.templates = nil
	h.runtime.templatesKey = ""
	return cfg, nil
}

// invalidateRuntime drops cached config-derived wiring, forcing the next access
// to re-read the configuration and rebuild the repository/template stores.
func (h *APIHandler) invalidateRuntime() {
	h.runtimeMu.Lock()
	h.runtime = projectRuntime{}
	h.runtimeMu.Unlock()
}

// applyCorpusChanges updates the repository's cached metadata index for the
// paths a watcher notification reported, instead of clearing the whole view.
// Paths outside the ADR directory (for example template or config files) only
// trigger the runtime/template refresh handled by the caller.
func (h *APIHandler) applyCorpusChanges(changes watch.ChangeSet) {
	h.runtimeMu.Lock()
	svc := h.runtime.service
	h.runtimeMu.Unlock()
	if svc == nil {
		return
	}
	adrDir := filepath.Clean(svc.ADRDir())
	filter := func(paths []string) []string {
		out := make([]string, 0, len(paths))
		for _, p := range paths {
			clean := filepath.Clean(p)
			if filepath.Dir(clean) != adrDir {
				continue
			}
			out = append(out, clean)
		}
		return out
	}
	added, changed, removed := filter(changes.Added), filter(changes.Changed), filter(changes.Removed)
	if len(added)+len(changed)+len(removed) == 0 {
		return
	}
	_ = svc.Repo().ApplyChanges(added, changed, removed)
	affected := append(append([]string(nil), changed...), removed...)
	if len(affected) > 0 {
		h.invalidateVectorPaths(adrDir, affected...)
	}
}

// ragVectorIndex returns the long-lived vector index for one resolved ADR
// directory and embedding model. The map is keyed by both so switching the
// embedding model keeps old indexes disposable and forces a fresh model load.
func (h *APIHandler) ragVectorIndex(adrDir, model string) *rag.VectorIndex {
	key := adrDir + "\x00" + model
	h.runtimeMu.Lock()
	defer h.runtimeMu.Unlock()
	if h.runtime.ragIndexes == nil {
		h.runtime.ragIndexes = map[string]*rag.VectorIndex{}
	}
	if index, ok := h.runtime.ragIndexes[key]; ok {
		return index
	}
	index := rag.NewVectorIndex(adrDir, model)
	h.runtime.ragIndexes[key] = index
	return index
}

// invalidateVectorPaths removes only the affected entries from shared vector
// indexes after a watcher notification or app write; the next search lazily
// revalidates those paths while keeping every other resident vector.
func (h *APIHandler) invalidateVectorPaths(adrDir string, paths ...string) {
	h.runtimeMu.Lock()
	indexes := make([]*rag.VectorIndex, 0, len(h.runtime.ragIndexes))
	for key, index := range h.runtime.ragIndexes {
		if strings.HasPrefix(key, adrDir+"\x00") {
			indexes = append(indexes, index)
		}
	}
	h.runtimeMu.Unlock()
	for _, index := range indexes {
		index.InvalidatePaths(paths...)
	}
}

// invalidateCorpusView asks the current repository to discard any cached corpus
// snapshot after a watcher notification or external-change hint.
func (h *APIHandler) invalidateCorpusView() {
	h.runtimeMu.Lock()
	svc := h.runtime.service
	h.runtimeMu.Unlock()
	if svc != nil {
		svc.Repo().Invalidate()
	}
}

// setWatcherDirsIfChanged calls SetDirs only when the watched directory set
// actually differs. Watchers without a Dirs accessor are updated directly.
func setWatcherDirsIfChanged(updater interface{ SetDirs([]string) }, dirs []string) {
	if updater == nil {
		return
	}
	if current, ok := updater.(interface{ Dirs() []string }); ok {
		if slicesEqual(current.Dirs(), dirs) {
			return
		}
	}
	updater.SetDirs(dirs)
}

func slicesEqual(left, right []string) bool {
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

// applyRuntimeConfigChange rebuilds config-derived wiring after a successful
// config save: invalidates chat wiring, updates the watcher directory set and
// clears the runtime cache while priming it with the saved configuration.
func (h *APIHandler) applyRuntimeConfigChange(cfg *config.Config) {
	h.runtimeMu.Lock()
	updater := h.watcherDirsUpdater
	h.runtimeMu.Unlock()
	if updater != nil {
		setWatcherDirsIfChanged(updater, watchDirs(h.projectRoot, cfg.AdrDirAbs(h.projectRoot), cfg))
	}
	h.chatMu.Lock()
	h.chat = nil
	h.chatConfigKey = ""
	h.chatMu.Unlock()
	h.invalidateRuntime()
	if h.projectRoot != "" {
		if fp, err := configFilesFingerprint(h.projectRoot); err == nil {
			h.runtimeMu.Lock()
			h.runtime.config = cfg
			h.runtime.fingerprint = fp
			h.runtimeMu.Unlock()
		}
	}
}

// projectServiceForConfig caches workspace.Service per ADR directory.
func (h *APIHandler) projectServiceForConfig(cfg *config.Config) (*workspace.Service, error) {
	adrDir := cfg.AdrDirAbs(h.projectRoot)
	h.runtimeMu.Lock()
	defer h.runtimeMu.Unlock()
	if h.runtime.service == nil || h.runtime.service.ADRDir() != adrDir {
		h.runtime.service = workspace.Open(h.projectRoot, adrDir)
		h.runtime.observerInstalled = false
	}
	return h.runtime.service, nil
}

// projectTemplatesForConfig returns the cached template store for cfg.
func (h *APIHandler) projectTemplatesForConfig(cfg *config.Config) *adrtemplate.Store {
	adrDir := cfg.AdrDirAbs(h.projectRoot)
	key := adrDir + "\x00"
	for _, ref := range cfg.Templates {
		key += ref.Name + "\x00" + ref.Path + "\x00"
	}
	h.runtimeMu.Lock()
	if h.runtime.templates != nil && h.runtime.templatesKey == key {
		store := h.runtime.templates
		h.runtimeMu.Unlock()
		return store
	}
	h.runtimeMu.Unlock()
	store := adrtemplate.NewStore(adrDir, cfg.Templates)
	changesStore := h.changeStore()
	store.SetContentWriteObserver(func(event adrtemplate.ContentWrite) {
		_ = changesStore.RebaseAfterWrite(changes.TargetRef{
			Target: changes.TargetTemplate, TemplateName: event.Name, Path: event.Path,
		}, event.NewContent, !event.Deleted)
	})
	h.runtimeMu.Lock()
	h.runtime.templates = store
	h.runtime.templatesKey = key
	h.runtimeMu.Unlock()
	return store
}

// installRepoObserver wires the shared repository once per runtime service.
func (h *APIHandler) installRepoObserver(repo *adrstore.FSAdrRepository) {
	h.runtimeMu.Lock()
	need := !h.runtime.observerInstalled
	if need {
		h.runtime.observerInstalled = true
	}
	h.runtimeMu.Unlock()
	if !need {
		return
	}
	store := h.changeStore()
	repo.SetContentWriteObserver(func(event adrstore.ContentWrite) {
		_ = store.RebaseAfterWrite(changes.TargetRef{
			Target: changes.TargetADR, ADRUUID: event.UUID, Path: event.Path,
		}, event.NewContent, !event.Deleted)
	})
}
