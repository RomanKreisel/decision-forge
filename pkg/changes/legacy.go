package changes

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/etag"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// legacyEntry is the on-disk shape of the retired proposal revert journal
// (.decision-forge/chat/revert-journal/<id>.json). It carries the pre-content
// and the applied ETag but no blocks and no post-content.
type legacyEntry struct {
	ID        string       `json:"id"`
	Kind      string       `json:"kind"`
	Timestamp time.Time    `json:"timestamp"`
	Files     []legacyFile `json:"files"`
}

type legacyFile struct {
	Path         string `json:"path"`
	Target       string `json:"target"`
	Operation    string `json:"operation"`
	TemplateName string `json:"templateName"`
	AdrUUID      string `json:"adrUuid"`
	AppliedETag  string `json:"appliedETag"`
	PreContent   string `json:"preContent"`
	Diff         string `json:"diff"`
	Added        int    `json:"added"`
	Removed      int    `json:"removed"`
}

// MigrateLegacy converts old proposal revert-journal entries into one-record
// chains. The current file is read to reconstruct the post-content and blocks;
// an entry whose file no longer matches its applied ETag is skipped (its undo
// was already invalid). The legacy directory is removed after a successful
// pass. It is safe to call on every startup.
func (s *Store) MigrateLegacy(projectRoot string, targets TargetStore) error {
	if err := fsutil.ValidateStateRoot(projectRoot); err != nil {
		return err
	}
	dir := filepath.Join(projectRoot, StateDir, chatStateDir, "revert-journal")
	entries, err := fsutil.ReadDirWithinRoot(projectRoot, dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read legacy revert journal: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		data, readErr := fsutil.ReadFileWithinRoot(projectRoot, filepath.Join(dir, name))
		if readErr != nil {
			return fmt.Errorf("read legacy journal %s: %w", name, readErr)
		}
		var entry legacyEntry
		if jsonErr := json.Unmarshal(data, &entry); jsonErr != nil {
			// A malformed legacy file cannot be recovered; leave it for cleanup.
			continue
		}
		if entry.ID == "" {
			entry.ID = strings.TrimSuffix(name, filepath.Ext(name))
		}
		group := Group{
			ID:        "legacy-" + entry.ID,
			Summary:   "Legacy applied change",
			Timestamp: entry.Timestamp,
		}
		for i, file := range entry.Files {
			record, ok, recordErr := s.legacyRecord(entry, file, i, targets)
			if recordErr != nil {
				return recordErr
			}
			if !ok {
				continue
			}
			if appendErr := s.AppendRecord(record); appendErr != nil {
				return appendErr
			}
			if appliedErr := s.MarkApplied(record.ID); appliedErr != nil {
				return appliedErr
			}
			group.RecordIDs = append(group.RecordIDs, record.ID)
		}
		if len(group.RecordIDs) > 0 {
			if saveErr := s.SaveGroup(group); saveErr != nil {
				return saveErr
			}
		}
	}

	// The entries have been converted or are unusable; drop the old directory
	// so startup does not process it again.
	if err := fsutil.RemoveAllWithinRoot(projectRoot, dir); err != nil {
		return fmt.Errorf("remove legacy revert journal: %w", err)
	}
	return nil
}

func (s *Store) legacyRecord(entry legacyEntry, file legacyFile, index int, targets TargetStore) (Record, bool, error) {
	if targets == nil {
		return Record{}, false, errors.New("no target store for legacy migration")
	}
	target := file.Target
	if target == "" {
		target = TargetADR
	}
	var (
		post   string
		exists bool
		err    error
	)
	switch target {
	case TargetADR:
		if file.AdrUUID == "" {
			return Record{}, false, nil
		}
		post, _, exists, err = targets.ReadADR(file.AdrUUID)
	case TargetTemplate:
		if file.TemplateName == "" {
			return Record{}, false, nil
		}
		post, _, exists, err = targets.ReadTemplate(file.TemplateName)
	default:
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	if !exists {
		// A create that has already been deleted has no undo left.
		return Record{}, false, nil
	}
	if file.AppliedETag != "" && etag.Compute([]byte(post)) != file.AppliedETag {
		// The file changed after the legacy apply; the old undo is invalid.
		return Record{}, false, nil
	}
	blocks, blockErr := ComputeBlocks(file.Path, file.PreContent, post)
	if blockErr != nil {
		return Record{}, false, blockErr
	}
	diff, added, removed := BuildDiff(file.Path, file.Path, file.PreContent, post)
	if file.Diff != "" {
		// Keep the recorded diff/stats when the reconstructed diff is empty;
		// they are display data, while replay uses the blocks.
		if diff == "" {
			diff = file.Diff
			added, removed = file.Added, file.Removed
		}
	}
	operation := file.Operation
	if operation != OpCreate {
		operation = OpUpdate
	}
	record := Record{
		ID:           "legacy-" + entry.ID + "-" + strconv.Itoa(index),
		ChainID:      ChainID(TargetRef{Target: target, ADRUUID: file.AdrUUID, TemplateName: file.TemplateName, Path: file.Path}),
		GroupID:      "legacy-" + entry.ID,
		Timestamp:    entry.Timestamp,
		Operation:    operation,
		Target:       target,
		Path:         file.Path,
		ADRUUID:      file.AdrUUID,
		TemplateName: file.TemplateName,
		PreContent:   file.PreContent,
		PostContent:  post,
		PreETag:      etag.Compute([]byte(file.PreContent)),
		PostETag:     file.AppliedETag,
		Blocks:       blocks,
		Diff:         diff,
		Added:        added,
		Removed:      removed,
		Applied:      true,
	}
	return record, true, nil
}
