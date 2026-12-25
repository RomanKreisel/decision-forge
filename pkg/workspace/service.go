// Package workspace owns the project-scoped write boundary: one service for
// corpus reads and writes and the maintenance scopes for derived local state.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// Scope names are shared by the CLI, the HTTP API, and the settings dialog.
const (
	ScopeCache     = "cache"
	ScopeOrphans   = "orphans"
	ScopeChatState = "chat-state"
)

// Service is the single write path and maintenance surface for one project.
type Service struct {
	projectRoot string
	adrDir      string
	repo        *adrstore.FSAdrRepository
}

// Open wires the repository and the maintenance scopes for a project.
func Open(projectRoot, adrDir string) *Service {
	return &Service{projectRoot: projectRoot, adrDir: adrDir, repo: adrstore.NewFSAdrRepository(adrDir)}
}

// Repo exposes the repository for read-only helpers such as lint.
func (s *Service) Repo() *adrstore.FSAdrRepository { return s.repo }

// ADRDir returns the corpus directory.
func (s *Service) ADRDir() string { return s.adrDir }

// ProjectRoot returns the project root.
func (s *Service) ProjectRoot() string { return s.projectRoot }

// List returns every parseable ADR and the diagnostics of the scan.
func (s *Service) List() ([]*adrstore.FSAdr, []adr.Diagnostic, error) {
	return s.repo.LoadWithDiagnostics()
}

// ScopeStatus is the inventory of one maintenance scope.
type ScopeStatus struct {
	Scope string `json:"scope"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

// MaintenanceStatus is the shared inventory for the CLI and settings UI.
type MaintenanceStatus struct {
	ADRDir      string           `json:"adrDir"`
	Scopes      []ScopeStatus    `json:"scopes"`
	Diagnostics []adr.Diagnostic `json:"diagnostics,omitempty"`
}

// Status reports counts and sizes per scope without changing anything.
func (s *Service) Status() (MaintenanceStatus, error) {
	cacheCount, cacheBytes, err := s.cacheSize()
	if err != nil {
		return MaintenanceStatus{}, err
	}
	orphans, orphanBytes, err := s.orphans()
	if err != nil {
		return MaintenanceStatus{}, err
	}
	chatPaths, chatBytes, err := s.chatStatePaths()
	if err != nil {
		return MaintenanceStatus{}, err
	}
	_, diagnostics, err := s.repo.LoadWithDiagnostics()
	if err != nil {
		return MaintenanceStatus{}, err
	}
	return MaintenanceStatus{
		ADRDir: s.adrDir,
		Scopes: []ScopeStatus{
			{Scope: ScopeCache, Count: cacheCount, Bytes: cacheBytes},
			{Scope: ScopeOrphans, Count: len(orphans), Bytes: orphanBytes},
			{Scope: ScopeChatState, Count: len(chatPaths), Bytes: chatBytes},
		},
		Diagnostics: diagnostics,
	}, nil
}

// CleanupRequest selects scopes. All requires Confirm; DryRun only reports.
type CleanupRequest struct {
	Scopes  []string `json:"scopes"`
	DryRun  bool     `json:"dryRun"`
	Confirm bool     `json:"confirm"`
	// Force settles pending changes as kept before removing chat state,
	// exactly like clearing the conversation.
	Force bool `json:"force"`
}

// ScopeResult is the outcome for one scope.
type ScopeResult struct {
	Scope   string `json:"scope"`
	Deleted int    `json:"deleted"`
	Bytes   int64  `json:"bytes"`
	Settled int    `json:"settled,omitempty"`
}

// CleanupResult is the outcome of a cleanup run.
type CleanupResult struct {
	DryRun  bool          `json:"dryRun"`
	Results []ScopeResult `json:"results"`
}

// ErrConfirmationRequired reports a destructive scope set without Confirm.
var ErrConfirmationRequired = fmt.Errorf("cleanup requires confirmation")

// ErrPendingChanges reports that chat-state cleanup would discard undo records
// without an explicit force.
var ErrPendingChanges = fmt.Errorf("chat state has pending changes")

// Cleanup removes the selected scopes. Without scopes it is an inventory-only
// no-op. It never touches an ADR file, a referenced attachment, or git history.
func (s *Service) Cleanup(req CleanupRequest) (CleanupResult, error) {
	scopes := normalizeScopes(req.Scopes)
	if len(scopes) == 0 {
		return CleanupResult{DryRun: req.DryRun}, nil
	}
	if !req.Confirm && !req.DryRun {
		return CleanupResult{}, ErrConfirmationRequired
	}

	result := CleanupResult{DryRun: req.DryRun}
	for _, scope := range scopes {
		entry, err := s.cleanupScope(scope, req.DryRun, req.Force)
		if err != nil {
			return result, err
		}
		result.Results = append(result.Results, entry)
	}
	return result, nil
}

func normalizeScopes(scopes []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, scope := range scopes {
		scope = strings.ToLower(strings.TrimSpace(scope))
		if scope != ScopeCache && scope != ScopeOrphans && scope != ScopeChatState {
			continue
		}
		if seen[scope] {
			continue
		}
		seen[scope] = true
		out = append(out, scope)
	}
	sort.Strings(out)
	return out
}

func (s *Service) cleanupScope(scope string, dryRun, force bool) (ScopeResult, error) {
	switch scope {
	case ScopeCache:
		count, bytes, err := s.cacheSize()
		if err != nil {
			return ScopeResult{}, err
		}
		if !dryRun {
			if err := s.clearCache(); err != nil {
				return ScopeResult{}, err
			}
		}
		return ScopeResult{Scope: scope, Deleted: count, Bytes: bytes}, nil
	case ScopeOrphans:
		paths, bytes, err := s.orphans()
		if err != nil {
			return ScopeResult{}, err
		}
		if !dryRun {
			attachmentsRoot := filepath.Join(s.adrDir, adr.AttachmentsDirName)
			dirs := map[string]bool{}
			for _, path := range paths {
				if _, resolveErr := fsutil.ResolveFileWithinRoot(s.adrDir, path); errors.Is(resolveErr, os.ErrNotExist) {
					continue
				} else if resolveErr != nil {
					return ScopeResult{}, fmt.Errorf("refuse to remove orphaned attachment: %w", resolveErr)
				}
				if err := fsutil.RemoveWithinRoot(s.adrDir, path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return ScopeResult{}, fmt.Errorf("remove orphaned attachment: %w", err)
				}
				parent := filepath.Dir(path)
				if filepath.Clean(filepath.Dir(parent)) == filepath.Clean(attachmentsRoot) &&
					validAttachmentOwner(strings.ToLower(filepath.Base(parent))) {
					dirs[parent] = true
				}
			}
			for dir := range dirs {
				if filepath.Clean(filepath.Dir(dir)) != filepath.Clean(attachmentsRoot) {
					continue
				}
				_, exists, resolveErr := fsutil.ResolveDirWithinRoot(s.adrDir, dir)
				if resolveErr != nil {
					return ScopeResult{}, fmt.Errorf("refuse to remove orphaned attachment folder: %w", resolveErr)
				}
				if !exists {
					continue
				}
				if err := fsutil.RemoveAllWithinRoot(s.adrDir, dir); err != nil {
					return ScopeResult{}, fmt.Errorf("remove orphaned attachment folder: %w", err)
				}
			}
		}
		return ScopeResult{Scope: scope, Deleted: len(paths), Bytes: bytes}, nil
	case ScopeChatState:
		paths, bytes, err := s.chatStatePaths()
		if err != nil {
			return ScopeResult{}, err
		}
		settled := 0
		if !dryRun {
			if err := s.validateChatState(); err != nil {
				return ScopeResult{}, err
			}
			store := changes.NewStore(s.projectRoot)
			pending, pendingErr := store.PendingCount()
			if pendingErr != nil {
				return ScopeResult{}, pendingErr
			}
			if pending > 0 {
				if !force {
					return ScopeResult{}, fmt.Errorf("%w: %d pending; keep or revert them, or rerun with --force to settle them as kept", ErrPendingChanges, pending)
				}
				if settleErr := store.SettleAll(); settleErr != nil {
					return ScopeResult{}, settleErr
				}
				settled = pending
			}
			if err := fsutil.RemoveAllWithinRoot(s.projectRoot, s.chatStateDir()); err != nil {
				return ScopeResult{}, fmt.Errorf("remove chat state: %w", err)
			}
		}
		return ScopeResult{Scope: scope, Deleted: len(paths), Bytes: bytes, Settled: settled}, nil
	default:
		return ScopeResult{}, fmt.Errorf("unknown cleanup scope %q", scope)
	}
}

// chatStateDir is the transcript and change-store directory. It never contains
// the UI preference file, which lives beside it under .decision-forge.
func (s *Service) chatStateDir() string {
	return filepath.Join(s.projectRoot, ".decision-forge", "chat")
}

// validateChatState validates the .decision-forge state root and the chat
// directory below it, rejecting symlink or junction components.
func (s *Service) validateChatState() error {
	if err := fsutil.ValidateStateRoot(s.projectRoot); err != nil {
		return err
	}
	stateDir := filepath.Join(s.projectRoot, ".decision-forge")
	if _, _, err := fsutil.ResolveDirWithinRoot(stateDir, s.chatStateDir()); err != nil {
		return err
	}
	return nil
}

// chatStatePaths lists every regular file under the chat-state directory
// without following links.
func (s *Service) chatStatePaths() ([]string, int64, error) {
	if err := s.validateChatState(); err != nil {
		return nil, 0, err
	}
	var paths []string
	var bytes int64
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, err := fsutil.ReadDirWithinRoot(s.projectRoot, dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			info, statErr := fsutil.StatWithinRoot(s.projectRoot, path)
			if statErr != nil {
				if errors.Is(statErr, os.ErrNotExist) || errors.Is(statErr, fsutil.ErrUnsafePath) {
					continue
				}
				return statErr
			}
			if info.IsDir() {
				if err := walk(path); err != nil {
					return err
				}
				continue
			}
			if !info.Mode().IsRegular() {
				continue
			}
			paths = append(paths, path)
			bytes += info.Size()
		}
		return nil
	}
	if err := walk(s.chatStateDir()); err != nil {
		return nil, 0, fmt.Errorf("read chat state: %w", err)
	}
	return paths, bytes, nil
}

// validateADRDir verifies that the configured ADR directory is a real
// directory inside the project root without symlink or junction components.
func (s *Service) validateADRDir() error {
	if err := fsutil.ValidateDirNotLinked(s.adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if strings.TrimSpace(s.projectRoot) == "" {
		return nil
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(s.projectRoot, s.adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	return nil
}

// cachePaths lists the derived embedding and summary cache files.
func (s *Service) cachePaths() ([]string, int64, error) {
	if err := s.validateADRDir(); err != nil {
		return nil, 0, err
	}
	var paths []string
	var bytes int64
	for _, sub := range []string{".embeddings", ".summaries"} {
		dir := filepath.Join(s.adrDir, sub)
		if _, exists, err := fsutil.ResolveDirWithinRoot(s.adrDir, dir); err != nil {
			return nil, 0, fmt.Errorf("cache directory %s: %w", sub, err)
		} else if !exists {
			continue
		}
		entries, err := fsutil.ReadDirWithinRoot(s.adrDir, dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, 0, fmt.Errorf("read %s: %w", sub, err)
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			info, lstatErr := fsutil.StatWithinRoot(s.adrDir, path)
			if lstatErr != nil || !info.Mode().IsRegular() {
				continue
			}
			paths = append(paths, path)
			bytes += info.Size()
		}
	}
	return paths, bytes, nil
}

// CacheStatus reports the embedding and summary cache inventory. A long
// running maintenance job uses it to refresh only the cache row after each
// progress step without rescanning the rest of the project.
func (s *Service) CacheStatus() (ScopeStatus, error) {
	count, bytes, err := s.cacheSize()
	if err != nil {
		return ScopeStatus{}, err
	}
	return ScopeStatus{Scope: ScopeCache, Count: count, Bytes: bytes}, nil
}

func (s *Service) cacheSize() (int, int64, error) {
	paths, bytes, err := s.cachePaths()
	if err != nil {
		return 0, 0, err
	}
	return len(paths), bytes, nil
}

func (s *Service) clearCache() error {
	paths, _, err := s.cachePaths()
	if err != nil {
		return err
	}
	for _, path := range paths {
		if _, resolveErr := fsutil.ResolveFileWithinRoot(s.adrDir, path); errors.Is(resolveErr, os.ErrNotExist) {
			continue
		} else if resolveErr != nil {
			return fmt.Errorf("refuse to remove cache file: %w", resolveErr)
		}
		if err := fsutil.RemoveWithinRoot(s.adrDir, path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove cache file: %w", err)
		}
	}
	return nil
}

// orphans returns attachment files whose owning ADR no longer exists. A
// folder under attachments/ whose name is a valid UUID is owned by that ADR;
// flat files directly under attachments/ are legacy orphans.
func (s *Service) orphans() ([]string, int64, error) {
	if err := s.validateADRDir(); err != nil {
		return nil, 0, err
	}
	entries, diagnostics, err := s.repo.LoadWithDiagnostics()
	if err != nil {
		return nil, 0, err
	}
	live := map[string]bool{}
	for _, entry := range entries {
		if id := strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID)); id != "" {
			live[id] = true
		}
		// An ADR whose frontmatter id is missing or mismatched still owns the
		// attachment folder named by its filename UUID.
		if id, ok := adrFilenameUUID(filepath.Base(entry.Path)); ok {
			live[id] = true
		}
	}
	// Unparseable or otherwise skipped files still exist and may own
	// attachments (a transient merge conflict or half-applied external edit).
	// Protect the UUID in the filename so cleanup never deletes their files.
	for _, diagnostic := range diagnostics {
		if id, ok := adrFilenameUUID(filepath.Base(diagnostic.Path)); ok {
			live[id] = true
		}
	}

	dir := filepath.Join(s.adrDir, adr.AttachmentsDirName)
	if _, exists, rootErr := fsutil.ResolveDirWithinRoot(s.adrDir, dir); rootErr != nil {
		return nil, 0, fmt.Errorf("attachments directory: %w", rootErr)
	} else if !exists {
		return nil, 0, nil
	}
	files, err := fsutil.ReadDirWithinRoot(s.adrDir, dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 0, fmt.Errorf("read attachments directory: %w", err)
	}
	var paths []string
	var bytes int64
	for _, entry := range files {
		entryPath := filepath.Join(dir, entry.Name())
		info, lstatErr := fsutil.StatWithinRoot(s.adrDir, entryPath)
		if lstatErr != nil {
			continue
		}
		if info.IsDir() {
			owner := strings.ToLower(entry.Name())
			if !validAttachmentOwner(owner) || live[owner] {
				continue
			}
			sub := entryPath
			if _, exists, ownerErr := fsutil.ResolveDirWithinRoot(s.adrDir, sub); ownerErr != nil || !exists {
				continue
			}
			subEntries, readErr := fsutil.ReadDirWithinRoot(s.adrDir, sub)
			if readErr != nil {
				continue
			}
			for _, file := range subEntries {
				filePath := filepath.Join(sub, file.Name())
				fileInfo, fileErr := fsutil.StatWithinRoot(s.adrDir, filePath)
				if fileErr != nil || !fileInfo.Mode().IsRegular() {
					continue
				}
				paths = append(paths, filePath)
				bytes += fileInfo.Size()
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		paths = append(paths, entryPath)
		bytes += info.Size()
	}
	return paths, bytes, nil
}

// adrFilenameUUID extracts the ADR UUID from a canonical filename, tolerating
// an uppercase/mixed-case .md extension so skipped files still protect their
// attachment folders from orphan cleanup.
func adrFilenameUUID(base string) (string, bool) {
	if ref, ok := adr.ParseAdrFilename(base); ok {
		return strings.ToLower(ref.UUID), true
	}
	ext := filepath.Ext(base)
	if ext != "" && strings.EqualFold(ext, ".md") {
		normalized := strings.TrimSuffix(base, ext) + ".md"
		if ref, ok := adr.ParseAdrFilename(normalized); ok {
			return strings.ToLower(ref.UUID), true
		}
	}
	return "", false
}

// validAttachmentOwner reports whether name is a lowercased UUID v4 shape.
func validAttachmentOwner(name string) bool {
	if len(name) != 36 || strings.Count(name, "-") != 4 {
		return false
	}
	for _, r := range name {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || r == '-' {
			continue
		}
		return false
	}
	return true
}
