package changes

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// TargetStore reads and writes the files a chain points at. The repository and
// template store implement the ETag guards; undo never overwrites an external
// edit.
type TargetStore interface {
	ReadADR(uuid string) (content, etag string, exists bool, err error)
	// RestoreADR writes recorded undo bytes. exists replaces the current file
	// with a CAS guard; !exists recreates a deleted file at its recorded path.
	// Unlike a forward write it does not re-normalize references or enforce the
	// corpus-wide title rule; callers validate the resulting set.
	RestoreADR(uuid, path, content, ifMatch string, exists bool) (etag string, err error)
	WriteADR(uuid, content, ifMatch string) (etag string, err error)
	DeleteADR(uuid, ifMatch string) error

	ReadTemplate(name string) (content, etag string, exists bool, err error)
	WriteTemplate(name, content, ifMatch string, create bool) (etag string, err error)
	DeleteTemplate(name, ifMatch string) error

	// ReadAttachment returns the base64 bytes and hash of an attachment.
	ReadAttachment(path string) (content, etag string, exists bool, err error)
	// RestoreAttachment writes exact base64 bytes at a path, creating it when
	// needed and never allocating a collision suffix.
	RestoreAttachment(path, content, ifMatch string, exists bool) (etag string, err error)
	DeleteAttachment(path, ifMatch string) error

	// ValidateRestores checks each undo write in isolation and returns one
	// error per op (nil when the single restore would leave a valid corpus).
	ValidateRestores(ops []RestoreOp) []error
	// ValidateRestoreSet checks a batch as one final corpus.
	ValidateRestoreSet(ops []RestoreOp) error
	// RestoreWarnings reports non-fatal consequences of an individual undo
	// write, such as a restored supersededBy pointer whose target is still
	// missing.
	RestoreWarnings(ops []RestoreOp) []string
}

// RestoreOp is one undo write. Delete means undoing a create removes the file;
// otherwise Content is the exact content to restore.
type RestoreOp struct {
	Target       string
	ADRUUID      string
	TemplateName string
	Path         string
	Content      string
	Delete       bool
}

// RestoreOpForChain projects a pending chain onto its whole-record undo write.
func RestoreOpForChain(chain *Chain, record *Record) RestoreOp {
	return RestoreOpForContent(chain, record, chain.AcceptedContent)
}

// RestoreOpForContent projects a pending chain onto the undo write that would
// land content (a block revert can target less than the accepted baseline).
func RestoreOpForContent(chain *Chain, record *Record, content string) RestoreOp {
	return RestoreOp{
		Target:       chain.Target,
		ADRUUID:      chain.ADRUUID,
		TemplateName: chain.TemplateName,
		Path:         chain.Path,
		Content:      content,
		Delete:       chain.isCreateOrigin(record) && content == "",
	}
}

// RepositoryTargets adapts the ADR repository and template store.
type RepositoryTargets struct {
	repo      *adrstore.FSAdrRepository
	templates *adrtemplate.Store
}

// NewRepositoryTargets wires the production target store.
func NewRepositoryTargets(repo *adrstore.FSAdrRepository, templates *adrtemplate.Store) *RepositoryTargets {
	return &RepositoryTargets{repo: repo, templates: templates}
}

// ReadADR returns the current bytes and ETag of one ADR.
func (t *RepositoryTargets) ReadADR(uuid string) (string, string, bool, error) {
	path, err := t.repo.FilePath(uuid)
	if err != nil {
		if errors.Is(err, adr.ErrNotFound) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	data, err := fsutil.ReadFileWithinRoot(t.repo.Dir(), path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return string(data), string(adr.ComputeETag(data)), true, nil
}

// RestoreADR writes recorded undo bytes: a CAS-guarded replace for an existing
// file or an exclusive recreate at the recorded path for a deleted one.
func (t *RepositoryTargets) RestoreADR(uuid, path, content, ifMatch string, exists bool) (string, error) {
	et := adr.ETag("")
	var restoreErr error
	writeErr := t.repo.WithContentWritesSuppressed(func() error {
		if exists {
			et, restoreErr = t.repo.Restore(uuid, []byte(content), adr.ETag(ifMatch))
		} else {
			et, restoreErr = t.repo.Recreate(uuid, path, []byte(content))
		}
		return restoreErr
	})
	if writeErr != nil {
		if _, ok := writeErr.(*adr.ConflictError); ok {
			return "", ErrConflict
		}
		return "", writeErr
	}
	return string(et), nil
}

// ValidateRestores checks each undo write against the current corpus in
// isolation. It loads the corpus once and returns one error per op so the list
// endpoint can explain why an individual record is blocked.
func (t *RepositoryTargets) ValidateRestores(ops []RestoreOp) []error {
	out := make([]error, len(ops))
	base, _, err := t.repo.LoadWithDiagnostics()
	if err != nil {
		for i := range out {
			out[i] = err
		}
		return out
	}
	for i := range ops {
		if ops[i].Target != TargetADR {
			continue
		}
		out[i] = t.validateRestoreCorpus(base, []RestoreOp{ops[i]})
	}
	return out
}

// ValidateRestoreSet checks a batch of undo writes as one final corpus. A
// duplicate title or UUID in the final state is a hard conflict; dangling
// references are allowed because the journal restores recorded bytes and lint
// reports them (the same contract as undoing a create).
func (t *RepositoryTargets) ValidateRestoreSet(ops []RestoreOp) error {
	adrOps := make([]RestoreOp, 0, len(ops))
	for _, op := range ops {
		if op.Target == TargetADR {
			adrOps = append(adrOps, op)
		}
	}
	if len(adrOps) == 0 {
		return nil
	}
	base, _, err := t.repo.LoadWithDiagnostics()
	if err != nil {
		return err
	}
	return t.validateRestoreCorpus(base, adrOps)
}

// validateRestoreCorpus applies ops to a copy of base and checks the resulting
// identity. It never mutates the loaded entries.
func (t *RepositoryTargets) validateRestoreCorpus(base []*adrstore.FSAdr, ops []RestoreOp) error {
	sim, err := t.applyRestoreOps(base, ops)
	if err != nil {
		return err
	}
	if err := adrstore.EnsureWritableCorpus(sim); err != nil {
		return &BlockedError{Reason: err.Error()}
	}
	return nil
}

// RestoreWarnings reports a restored supersededBy pointer whose target is still
// missing. The write is allowed (the paired delete may be reverted next), but
// lint reports the dangling reference until then.
func (t *RepositoryTargets) RestoreWarnings(ops []RestoreOp) []string {
	out := make([]string, len(ops))
	base, _, err := t.repo.LoadWithDiagnostics()
	if err != nil {
		return out
	}
	for i := range ops {
		if ops[i].Target != TargetADR || ops[i].Delete {
			continue
		}
		sim, err := t.applyRestoreOps(base, []RestoreOp{ops[i]})
		if err != nil {
			continue
		}
		parsed, err := adr.ParseBytes([]byte(ops[i].Content))
		if err != nil {
			continue
		}
		ref, ok := adr.ParseAdrRefValue(parsed.Frontmatter.SupersededBy)
		if !ok {
			continue
		}
		found := false
		for _, entry := range sim {
			if strings.EqualFold(entry.Frontmatter.ID, ref.UUID) {
				found = true
				break
			}
		}
		if !found {
			out[i] = fmt.Sprintf("restoring this update points supersededBy at %s, which is not in the corpus; restore that ADR too", ref.Filename())
		}
	}
	return out
}

// attachmentStore resolves an attachment path against the repository root.
func (t *RepositoryTargets) attachmentStore(path string) (adr.AttachmentRef, *adrstore.AttachmentStore, error) {
	ref, ok := adr.ParseAttachmentRef(path)
	if !ok {
		return adr.AttachmentRef{}, nil, fmt.Errorf("invalid attachment path %q", path)
	}
	return ref, adrstore.NewAttachmentStore(t.repo.Dir(), 0), nil
}

// ReadAttachment returns the base64 bytes and hash of one attachment.
func (t *RepositoryTargets) ReadAttachment(path string) (string, string, bool, error) {
	ref, store, err := t.attachmentStore(path)
	if err != nil {
		return "", "", false, err
	}
	attachment, data, err := store.Get(ref.Owner, ref.Name)
	if errors.Is(err, adr.ErrAttachmentNotFound) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return base64.StdEncoding.EncodeToString(data), attachment.Hash, true, nil
}

// RestoreAttachment writes exact base64 bytes at a path under the attachment
// store's content-hash guard and shared lock.
func (t *RepositoryTargets) RestoreAttachment(path, content, ifMatch string, exists bool) (string, error) {
	ref, store, err := t.attachmentStore(path)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return "", fmt.Errorf("decode attachment restore: %w", err)
	}
	attachment, err := store.RestoreChecked(ref.Owner, ref.Name, data, ifMatch, exists)
	if errors.Is(err, adr.ErrAttachmentConflict) {
		return "", ErrConflict
	}
	if err != nil {
		return "", err
	}
	return attachment.Hash, nil
}

// DeleteAttachment removes one attachment under the attachment store's
// content-hash guard and shared lock.
func (t *RepositoryTargets) DeleteAttachment(path, ifMatch string) error {
	ref, store, err := t.attachmentStore(path)
	if err != nil {
		return err
	}
	err = store.DeleteChecked(ref.Owner, ref.Name, ifMatch)
	if errors.Is(err, adr.ErrAttachmentNotFound) {
		return nil
	}
	if errors.Is(err, adr.ErrAttachmentConflict) {
		return ErrConflict
	}
	return err
}

// applyRestoreOps applies ops to a copy of base without mutating the loaded
// entries and returns the simulated corpus.
func (t *RepositoryTargets) applyRestoreOps(base []*adrstore.FSAdr, ops []RestoreOp) ([]*adrstore.FSAdr, error) {
	sim := append([]*adrstore.FSAdr(nil), base...)
	for _, op := range ops {
		index := -1
		for i, entry := range sim {
			if strings.EqualFold(entry.Frontmatter.ID, op.ADRUUID) {
				index = i
				break
			}
		}
		if op.Delete {
			if index >= 0 {
				sim = append(sim[:index], sim[index+1:]...)
			}
			continue
		}
		parsed, err := adr.ParseBytes([]byte(op.Content))
		if err != nil {
			return nil, fmt.Errorf("parse recorded ADR %s: %w", op.ADRUUID, err)
		}
		if !strings.EqualFold(parsed.Frontmatter.ID, op.ADRUUID) {
			return nil, fmt.Errorf("restore ADR %s: content belongs to %s", op.ADRUUID, parsed.Frontmatter.ID)
		}
		path, err := t.repo.RestorePath(op.Path, parsed)
		if err != nil {
			return nil, err
		}
		if index >= 0 {
			sim[index] = &adrstore.FSAdr{ADR: *parsed, Path: sim[index].Path}
			continue
		}
		for _, entry := range sim {
			if filepath.Clean(entry.Path) == filepath.Clean(path) {
				return nil, &BlockedError{Reason: fmt.Sprintf("restore ADR %s: %s is occupied by %s", op.ADRUUID, filepath.Base(path), entry.Frontmatter.ID)}
			}
		}
		sim = append(sim, &adrstore.FSAdr{ADR: *parsed, Path: path})
	}
	return sim, nil
}

// WriteADR writes one ADR with a CAS guard.
func (t *RepositoryTargets) WriteADR(uuid, content, ifMatch string) (string, error) {
	parsed, err := adr.ParseBytes([]byte(content))
	if err != nil {
		return "", fmt.Errorf("parse ADR for undo: %w", err)
	}
	newETag := ""
	writeErr := t.repo.WithContentWritesSuppressed(func() error {
		_, et, err := t.repo.Update(uuid, parsed, adr.ETag(ifMatch))
		newETag = string(et)
		return err
	})
	if writeErr != nil {
		if _, ok := writeErr.(*adr.ConflictError); ok {
			return "", ErrConflict
		}
		return "", writeErr
	}
	return newETag, nil
}

// DeleteADR deletes one ADR with a CAS guard.
func (t *RepositoryTargets) DeleteADR(uuid, ifMatch string) error {
	err := t.repo.WithContentWritesSuppressed(func() error {
		return t.repo.Delete(uuid, adr.ETag(ifMatch))
	})
	if err != nil {
		if _, ok := err.(*adr.ConflictError); ok {
			return ErrConflict
		}
		return err
	}
	return nil
}

// ReadTemplate returns the current bytes and ETag of one template.
func (t *RepositoryTargets) ReadTemplate(name string) (string, string, bool, error) {
	if t.templates == nil {
		return "", "", false, adrtemplate.ErrTemplateNotFound
	}
	tpl, err := t.templates.ReadByName(name)
	if err != nil {
		if errors.Is(err, adrtemplate.ErrTemplateNotFound) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return string(tpl.Content), adrtemplate.ETag(tpl.Content), true, nil
}

// WriteTemplate writes one template with a CAS guard, creating it when needed.
func (t *RepositoryTargets) WriteTemplate(name, content, ifMatch string, create bool) (string, error) {
	if t.templates == nil {
		return "", adrtemplate.ErrTemplateNotFound
	}
	var (
		tpl adrtemplate.Template
		et  string
		err error
	)
	writeErr := t.templates.WithContentWritesSuppressed(func() error {
		if create {
			tpl, et, err = t.templates.CreateByName(name, []byte(content))
		} else {
			tpl, et, err = t.templates.WriteByName(name, []byte(content), ifMatch)
		}
		return err
	})
	_ = tpl
	if writeErr != nil {
		if errors.Is(writeErr, adrtemplate.ErrTemplateConflict) {
			return "", ErrConflict
		}
		return "", writeErr
	}
	return et, nil
}

// DeleteTemplate deletes one template with a CAS guard.
func (t *RepositoryTargets) DeleteTemplate(name, ifMatch string) error {
	if t.templates == nil {
		return adrtemplate.ErrTemplateNotFound
	}
	deleteErr := t.templates.WithContentWritesSuppressed(func() error {
		return t.templates.DeleteByName(name, ifMatch)
	})
	if deleteErr != nil {
		if errors.Is(deleteErr, adrtemplate.ErrTemplateConflict) {
			return ErrConflict
		}
		return deleteErr
	}
	return nil
}
