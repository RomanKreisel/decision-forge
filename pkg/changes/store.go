package changes

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// marshalIndent renders v as indented JSON with a trailing newline, preserving
// the on-disk format this store has always written. The v2 package has no
// MarshalIndent equivalent, so the jsontext encoder supplies the formatting.
func marshalIndent(v any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := jsontext.NewEncoder(&buf, jsontext.WithIndent("  "))
	if err := json.MarshalEncode(encoder, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Sentinel errors surfaced through the API with distinct status codes.
var (
	ErrNotFound       = errors.New("change not found")
	ErrNoChanges      = errors.New("change would not alter any content")
	ErrStale          = errors.New("undo is no longer available for this file")
	ErrBlocked        = errors.New("change is blocked by a later overlapping change")
	ErrKeptAfter      = errors.New("a later change was kept")
	ErrTooManyPending = errors.New("too many pending changes; keep or revert existing changes first")
	ErrConflict       = errors.New("file changed since the change was recorded")
)

// Store persists chains and groups as JSON under .decision-forge/chat/changes.
type Store struct {
	root     string
	baseRoot string
	mu       sync.Mutex
}

// NewStore returns the store for a project root.
func NewStore(projectRoot string) *Store {
	return &Store{root: Dir(projectRoot), baseRoot: projectRoot}
}

// NewStoreAt returns a store rooted at an explicit changes directory.
func NewStoreAt(dir string) *Store { return &Store{root: dir, baseRoot: dir} }

func (s *Store) readFile(path string) ([]byte, error) {
	return fsutil.ReadFileWithinRoot(s.baseRoot, path)
}

func (s *Store) readDir(dir string) ([]os.DirEntry, error) {
	return fsutil.ReadDirWithinRoot(s.baseRoot, dir)
}

func (s *Store) writeAtomic(path string, data []byte, perm os.FileMode) error {
	return fsutil.WriteFileAtomicWithinRoot(s.baseRoot, path, data, perm)
}

func (s *Store) mkdirAll(dir string, perm os.FileMode) error {
	return fsutil.MkdirAllWithinRoot(s.baseRoot, dir, perm)
}

func (s *Store) remove(path string) error {
	return fsutil.RemoveWithinRoot(s.baseRoot, path)
}

// Dir returns the changes directory for a project root.
func Dir(projectRoot string) string {
	return filepath.Join(projectRoot, StateDir, chatStateDir, changesDir)
}

// ChainID derives the stable chain key for a target.
func ChainID(ref TargetRef) string {
	switch ref.Target {
	case TargetADR:
		if ref.ADRUUID != "" {
			return "adr-" + strings.ToLower(ref.ADRUUID)
		}
	case TargetTemplate:
		if ref.TemplateName != "" {
			return "tpl-" + hash8(ref.TemplateName)
		}
	case TargetAttachment:
		if ref.Path != "" {
			return "att-" + hash8(ref.Path)
		}
	}
	if ref.Path != "" {
		return "path-" + hash8(ref.Path)
	}
	return "chain-" + hash8(ref.Target+ref.ADRUUID+ref.TemplateName)
}

func hash8(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

func (s *Store) chainPath(id string) string {
	return filepath.Join(s.root, id+".json")
}

// revisionPath is a sidecar outside the changes directory so clearing the
// store does not reset the revision backwards.
func (s *Store) revisionPath() string {
	return filepath.Join(filepath.Dir(s.root), "revision")
}

// Revision returns the monotonic store revision. A second tab compares it to
// decide whether to refetch the change list.
func (s *Store) Revision() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revisionLocked()
}

func (s *Store) revisionLocked() (int64, error) {
	data, err := s.readFile(s.revisionPath())
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read change revision: %w", err)
	}
	var revision int64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &revision); err != nil {
		return 0, nil
	}
	return revision, nil
}

// bumpRevisionLocked advances the revision after any store mutation. Callers
// hold s.mu.
func (s *Store) bumpRevisionLocked() {
	previous, _ := s.revisionLocked()
	next := time.Now().UnixNano()
	if next <= previous {
		next = previous + 1
	}
	_ = s.writeAtomic(s.revisionPath(), []byte(fmt.Sprintf("%d\n", next)), 0o644)
}

func (s *Store) groupPath(id string) string {
	return filepath.Join(s.root, groupsSubdir, id+".json")
}

// ListChains returns every chain, newest first.
func (s *Store) ListChains() ([]Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listChains()
}

func (s *Store) listChains() ([]Chain, error) {
	entries, err := s.readDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read change store: %w", err)
	}
	out := make([]Chain, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		chain, err := s.readChain(filepath.Join(s.root, entry.Name()))
		if err != nil {
			return nil, err
		}
		if chain.Migrated {
			if err := s.saveChain(chain); err != nil {
				return nil, err
			}
		}
		out = append(out, *chain)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// GetChain reads one chain by ID.
func (s *Store) GetChain(id string) (*Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getChain(id)
}

func (s *Store) getChain(id string) (*Chain, error) {
	chain, err := s.readChain(s.chainPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if chain.Migrated {
		if err := s.saveChain(chain); err != nil {
			return nil, err
		}
	}
	return chain, nil
}

func (s *Store) readChain(path string) (*Chain, error) {
	data, err := s.readFile(path)
	if err != nil {
		return nil, err
	}
	var chain Chain
	if err := json.Unmarshal(data, &chain); err != nil {
		return nil, fmt.Errorf("parse change chain %s: %w", filepath.Base(path), err)
	}
	migrateChain(&chain)
	return &chain, nil
}

// SaveChain writes one chain atomically.
func (s *Store) SaveChain(chain *Chain) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveChain(chain)
}

func (s *Store) saveChain(chain *Chain) error {
	if chain == nil || chain.ID == "" {
		return errors.New("chain has no id")
	}
	chain.UpdatedAt = time.Now().UTC()
	data, err := marshalIndent(chain)
	if err != nil {
		return fmt.Errorf("marshal change chain: %w", err)
	}
	if err := s.mkdirAll(s.root, 0o755); err != nil {
		return fmt.Errorf("create change store: %w", err)
	}
	if err := s.writeAtomic(s.chainPath(chain.ID), data, 0o644); err != nil {
		return fmt.Errorf("write change chain: %w", err)
	}
	s.bumpRevisionLocked()
	return nil
}

// FindChain returns the chain for a target, or nil when none exists.
func (s *Store) FindChain(ref TargetRef) (*Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chain, err := s.getChain(ChainID(ref))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return chain, err
}

// AppendResult reports retention work done while accepting a write.
type AppendResult struct {
	// AutoKept counts the oldest pending changes marked kept to make room.
	AutoKept int
}

// AppendRecord writes a record ahead of the file write and enforces the
// pending cap without discarding an undecided change.
func (s *Store) AppendRecord(record Record) error {
	_, err := s.AppendRecordWithPolicy(record, false)
	return err
}

// AppendRecordWithPolicy is AppendRecord with the retention policy. When
// autoKeep is true and the store is at its count/byte/pending cap, the oldest
// pending changes are kept and compacted until the new write fits. When false,
// a full store refuses the write with ErrTooManyPending.
func (s *Store) AppendRecordWithPolicy(record Record, autoKeep bool) (AppendResult, error) {
	result := AppendResult{}
	for {
		if err := s.Prune(time.Now().UTC()); err != nil {
			return result, err
		}
		s.mu.Lock()
		pending, total, bytes, oldest, err := s.capacityLocked()
		s.mu.Unlock()
		if err != nil {
			return result, err
		}
		if pending < PendingLimit && total <= MaxRecords && bytes <= MaxBytes {
			break
		}
		if !autoKeep || oldest == "" {
			return result, ErrTooManyPending
		}
		if _, err := s.Keep(oldest); err != nil {
			return result, err
		}
		result.AutoKept++
		if result.AutoKept > PendingLimit*2 {
			// Defensive: Keep must reduce pending or make a chain prunable.
			return result, ErrTooManyPending
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	chain, err := s.getChain(record.ChainID)
	if errors.Is(err, ErrNotFound) {
		chain = &Chain{
			ID:              record.ChainID,
			Target:          record.Target,
			ADRUUID:         record.ADRUUID,
			TemplateName:    record.TemplateName,
			Path:            record.Path,
			OriginOperation: record.Operation,
			BaseContent:     record.PreContent,
			AcceptedContent: record.PreContent,
			LayoutVersion:   ChangeSetLayoutVersion,
			CurrentETag:     record.PreETag,
			UpdatedAt:       time.Now().UTC(),
		}
	} else if err != nil {
		return result, err
	}
	if chain.Stale {
		return result, ErrStale
	}
	if chain.PendingRecord != nil {
		// A write-ahead record that was never confirmed means a crash or a
		// concurrent writer; reconcile before accepting another write.
		return result, ErrConflict
	}
	if chain.OriginOperation == "" && len(chain.Records) > 0 {
		chain.OriginOperation = chain.Records[0].Operation
	}
	accepted := chain.AcceptedContent
	if accepted == "" && len(chain.Records) == 0 && record.PreContent != "" && record.Operation != OpCreate && !chain.isCreateOrigin(&record) {
		accepted = record.PreContent
	}
	if record.Operation == OpDelete && chain.isCreateOrigin(&record) && accepted == "" && record.PreContent != "" {
		// A delete right after a pending create would cancel out to an empty
		// block diff and lose the delete's undo. Keep the created content as
		// the accepted baseline so reverting the delete recreates the file.
		accepted = record.PreContent
	}
	blocks, blockErr := ComputeBlocks(record.Path, accepted, record.PostContent)
	if blockErr != nil {
		return result, blockErr
	}
	record.PreContent = accepted
	record.Blocks = blocks
	record.Diff, record.Added, record.Removed = BuildDiff(record.Path, record.Path, accepted, record.PostContent)
	record.Applied = false
	chain.AcceptedContent = accepted
	chain.BaseContent = accepted
	chain.LayoutVersion = ChangeSetLayoutVersion
	chain.PendingRecord = &record
	chain.CurrentETag = record.PostETag
	if chain.Path == "" {
		chain.Path = record.Path
	}
	if err := s.saveChain(chain); err != nil {
		return result, err
	}
	if err := s.pruneLocked(time.Now().UTC()); err != nil {
		return result, err
	}
	return result, nil
}

// capacityLocked reports pending change sets, total change sets, stored bytes,
// and the oldest pending record ID (used by auto-keep).
func (s *Store) capacityLocked() (pending, total int, bytes int64, oldest string, err error) {
	chains, err := s.listChains()
	if err != nil {
		return 0, 0, 0, "", err
	}
	var oldestTime time.Time
	for i := range chains {
		chain := &chains[i]
		record := chain.aggregateRecord()
		if record == nil {
			continue
		}
		total++
		bytes += int64(len(chain.AcceptedContent) + len(record.PostContent))
		if len(record.Blocks) == 0 {
			continue
		}
		pending++
		if chain.Stale || !record.Applied {
			continue
		}
		if oldest == "" || record.Timestamp.Before(oldestTime) {
			oldest = record.ID
			oldestTime = record.Timestamp
		}
	}
	return pending, total, bytes, oldest, nil
}

// SaveRecord replaces the aggregate record in its chain.
func (s *Store) SaveRecord(record *Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chain, err := s.getChain(record.ChainID)
	if err != nil {
		return err
	}
	if chain.PendingRecord != nil && chain.PendingRecord.ID == record.ID {
		chain.PendingRecord = record
		return s.saveChain(chain)
	}
	if len(chain.Records) == 1 && chain.Records[0].ID == record.ID {
		chain.Records[0] = *record
		return s.saveChain(chain)
	}
	return ErrNotFound
}

// MarkApplied promotes the write-ahead record into the aggregate record after
// its file write landed.
func (s *Store) MarkApplied(recordID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chains, err := s.listChains()
	if err != nil {
		return err
	}
	for i := range chains {
		chain := &chains[i]
		if chain.PendingRecord != nil && chain.PendingRecord.ID == recordID {
			record := *chain.PendingRecord
			record.Applied = true
			chain.PendingRecord = nil
			if chain.OriginOperation == "" {
				chain.OriginOperation = record.Operation
			}
			if len(record.Blocks) == 0 {
				// The write left no undecided differences: nothing to review.
				return s.deleteChainLocked(chain.ID)
			}
			chain.Records = []Record{record}
			chain.UpdatedAt = time.Now().UTC()
			return s.saveChain(chain)
		}
		// Reconciliation may already have promoted the write-ahead record. A
		// second confirmation is a no-op, not a missing change.
		for j := range chain.Records {
			if chain.Records[j].ID == recordID && chain.Records[j].Applied {
				return nil
			}
		}
	}
	return ErrNotFound
}

// DeleteRecord drops an unapplied write-ahead record. It restores the previous
// aggregate record instead of discarding it.
func (s *Store) DeleteRecord(recordID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chains, err := s.listChains()
	if err != nil {
		return err
	}
	for i := range chains {
		chain := &chains[i]
		if chain.PendingRecord != nil && chain.PendingRecord.ID == recordID {
			chain.PendingRecord = nil
			if len(chain.Records) == 0 {
				return s.deleteChainLocked(chain.ID)
			}
			return s.saveChain(chain)
		}
		for j := range chain.Records {
			if chain.Records[j].ID != recordID {
				continue
			}
			chain.Records = append(chain.Records[:j], chain.Records[j+1:]...)
			if len(chain.Records) == 0 {
				return s.deleteChainLocked(chain.ID)
			}
			return s.saveChain(chain)
		}
	}
	return ErrNotFound
}

// FindRecord returns a record and its chain.
func (s *Store) FindRecord(recordID string) (*Record, *Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chain, index, err := s.findRecordLocked(recordID)
	if err != nil {
		return nil, nil, err
	}
	record := chain.Records[index]
	return &record, chain, nil
}

func (s *Store) findRecordLocked(recordID string) (*Chain, int, error) {
	chains, err := s.listChains()
	if err != nil {
		return nil, 0, err
	}
	for i := range chains {
		for j := range chains[i].Records {
			if chains[i].Records[j].ID == recordID {
				return &chains[i], j, nil
			}
		}
	}
	return nil, 0, ErrNotFound
}

// SaveGroup writes one group atomically.
func (s *Store) SaveGroup(group Group) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveGroup(group)
}

func (s *Store) saveGroup(group Group) error {
	if group.ID == "" {
		return errors.New("group has no id")
	}
	data, err := marshalIndent(group)
	if err != nil {
		return fmt.Errorf("marshal change group: %w", err)
	}
	if err := s.mkdirAll(filepath.Join(s.root, groupsSubdir), 0o755); err != nil {
		return fmt.Errorf("create group store: %w", err)
	}
	if err := s.writeAtomic(s.groupPath(group.ID), data, 0o644); err != nil {
		return fmt.Errorf("write change group: %w", err)
	}
	s.bumpRevisionLocked()
	return nil
}

// ListGroups returns every group, newest first.
func (s *Store) ListGroups() ([]Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listGroupsLocked()
}

func (s *Store) listGroupsLocked() ([]Group, error) {
	dir := filepath.Join(s.root, groupsSubdir)
	entries, err := s.readDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read group store: %w", err)
	}
	out := make([]Group, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		data, err := s.readFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var group Group
		if err := json.Unmarshal(data, &group); err != nil {
			return nil, fmt.Errorf("parse change group %s: %w", entry.Name(), err)
		}
		out = append(out, group)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp.After(out[j].Timestamp) })
	return out, nil
}

// GetGroup reads one group by ID.
func (s *Store) GetGroup(id string) (*Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.readFile(s.groupPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var group Group
	if err := json.Unmarshal(data, &group); err != nil {
		return nil, fmt.Errorf("parse change group: %w", err)
	}
	return &group, nil
}

// DeleteChain removes one chain.
func (s *Store) DeleteChain(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteChainLocked(id)
}

func (s *Store) deleteChainLocked(id string) error {
	err := s.remove(s.chainPath(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete change chain: %w", err)
	}
	s.bumpRevisionLocked()
	return nil
}

// DeleteGroup removes one group and any record that references it.
func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.remove(s.groupPath(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete change group: %w", err)
	}
	s.bumpRevisionLocked()
	return nil
}

// SettleAll deletes every chain and group without writing any file. Applied
// content stays; undo is discarded.
func (s *Store) SettleAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settleAllLocked()
}

func (s *Store) settleAllLocked() error {
	if err := fsutil.RemoveAllWithinRoot(s.baseRoot, s.root); err != nil {
		return fmt.Errorf("clear change store: %w", err)
	}
	s.bumpRevisionLocked()
	return nil
}

// PendingCount counts records with any undecided block.
func (s *Store) PendingCount() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pendingCountLocked()
}

func (s *Store) pendingCountLocked() (int, error) {
	chains, err := s.listChains()
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range chains {
		if chains[i].PendingRecord != nil {
			count++
			continue
		}
		if record := chains[i].aggregateRecord(); record != nil && len(record.Blocks) > 0 && !chains[i].Stale {
			count++
		}
	}
	return count, nil
}

// Prune drops empty or fully decided change sets and ages out stale ones.
// A change set with undecided blocks is never pruned (D22); retention of the
// pending set is handled by auto-keep in AppendRecordWithPolicy.
func (s *Store) Prune(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pruneLocked(now)
}

func (s *Store) pruneLocked(now time.Time) error {
	chains, err := s.listChains()
	if err != nil {
		return err
	}
	for i := range chains {
		chain := &chains[i]
		if chain.PendingRecord != nil {
			// A write is in flight; reconcile decides its fate.
			continue
		}
		record := chain.aggregateRecord()
		if record == nil || len(record.Blocks) == 0 {
			if err := s.deleteChainLocked(chain.ID); err != nil {
				return err
			}
			continue
		}
		if chain.Stale && now.Sub(chain.UpdatedAt) > MaxAge {
			if err := s.deleteChainLocked(chain.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func chainGroupIDs(chain *Chain) map[string]bool {
	out := map[string]bool{}
	for i := range chain.Records {
		if chain.Records[i].GroupID != "" {
			out[chain.Records[i].GroupID] = true
		}
	}
	return out
}

func sharesGroup(other, chain *Chain, groupIDs map[string]bool) bool {
	if len(groupIDs) == 0 {
		return other.ID == chain.ID
	}
	for i := range other.Records {
		if groupIDs[other.Records[i].GroupID] {
			return true
		}
	}
	return false
}

// groupHasPending reports whether any record in the same group as chain is
// still undecided, in any chain.
func groupHasPending(chains []Chain, chain *Chain) bool {
	groupIDs := chainGroupIDs(chain)
	if len(groupIDs) == 0 {
		return false
	}
	for i := range chains {
		for j := range chains[i].Records {
			record := &chains[i].Records[j]
			if record.GroupID != "" && groupIDs[record.GroupID] && record.Pending() {
				return true
			}
		}
	}
	return false
}

func chainHasPending(chain *Chain) bool {
	for i := range chain.Records {
		if chain.Records[i].Pending() {
			return true
		}
	}
	return false
}

// EnsureIgnoreRule appends the chat-state and local settings ignore rules to the
// project's .gitignore, idempotently. It also covers the UI-state and AI-settings
// files, which are local to one developer.
func EnsureIgnoreRule(projectRoot string) error {
	if strings.TrimSpace(projectRoot) == "" {
		return errors.New("project root is empty")
	}
	if err := fsutil.ValidateStateRoot(projectRoot); err != nil {
		return err
	}
	path := filepath.Join(projectRoot, ".gitignore")
	data, err := fsutil.ReadFileWithinRoot(projectRoot, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read project .gitignore: %w", err)
	}
	rules := []string{IgnorePattern, ".decision-forge/ui-state.yml", ".decision-forge/ai-settings.yml"}
	content := string(data)
	for _, rule := range rules {
		found := false
		for _, line := range strings.Split(content, "\n") {
			if strings.TrimSpace(line) == rule {
				found = true
				break
			}
		}
		if found {
			continue
		}
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += rule + "\n"
	}
	if err := fsutil.WriteFileAtomicWithinRoot(projectRoot, path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write project .gitignore: %w", err)
	}
	return nil
}
