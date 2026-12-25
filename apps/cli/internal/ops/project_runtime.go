package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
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

// applyRuntimeConfigChange rebuilds config-derived wiring after a successful
// config save: invalidates chat wiring, updates the watcher directory set and
// clears the runtime cache while priming it with the saved configuration.
func (h *APIHandler) applyRuntimeConfigChange(cfg *config.Config) {
	h.runtimeMu.Lock()
	updater := h.watcherDirsUpdater
	h.runtimeMu.Unlock()
	if updater != nil {
		updater.SetDirs(watchDirs(h.projectRoot, cfg.AdrDirAbs(h.projectRoot), cfg))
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
