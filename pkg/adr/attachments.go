// Package adr implements the ADR corpus: parsing, validation, linting, and
// storage. This file owns attachment storage and validation.
package adr

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

const (
	attachmentDirName     = AttachmentsDirName
	attachmentNameMaxLen  = 100
	attachmentNamePattern = `[^a-z0-9._-]+`
)

var (
	// ErrAttachmentTooLarge reports an upload over the configured limit.
	ErrAttachmentTooLarge = errors.New("attachment exceeds the maximum size")
	// ErrAttachmentUnsupported is retained for API compatibility; unknown
	// types are now stored as non-inline downloads.
	ErrAttachmentUnsupported = errors.New("attachment type is not supported")
	// ErrAttachmentNotFound reports a missing attachment or one owned by another ADR.
	ErrAttachmentNotFound = errors.New("attachment not found")
	// ErrAttachmentInvalid reports an invalid filename or ownership reference.
	ErrAttachmentInvalid = errors.New("invalid attachment")
)

var (
	uuidPattern        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	invalidNamePattern = regexp.MustCompile(attachmentNamePattern)
)

// Attachment is one stored file owned by an ADR.
type Attachment struct {
	Owner       string
	Filename    string
	Size        int64
	ContentType string
	Hash        string
	Inline      bool
}

// Ref returns the canonical API reference for the attachment.
func (a Attachment) Ref() string {
	return "adr://attachment/" + strings.ToLower(a.Owner) + "/" + a.Filename
}

// Path returns the on-disk relative path for the attachment.
func (a Attachment) Path() string {
	return "attachments/" + strings.ToLower(a.Owner) + "/" + a.Filename
}

// AttachmentInventory is the on-disk attachment state used by lint and
// cleanup. Owners maps a lowercased ADR UUID to its stored filenames; Legacy
// lists flat files directly under attachments/ from the pre-folder model.
type AttachmentInventory struct {
	Owners map[string]map[string]bool
	Legacy []string
}

// AttachmentStore stores attachments under <adr_dir>/attachments/<adr-uuid>.
type AttachmentStore struct {
	adrDir       string
	dir          string
	maxFileBytes int64
}

// NewAttachmentStore creates a store for the given ADR directory and limit.
func NewAttachmentStore(adrDir string, maxFileBytes int64) *AttachmentStore {
	return &AttachmentStore{adrDir: adrDir, dir: filepath.Join(adrDir, attachmentDirName), maxFileBytes: maxFileBytes}
}

// checkAttachmentsRoot rejects an existing attachments directory that is a
// symlink or Windows junction, that is not a directory, or that escapes the
// ADR directory. A missing directory is allowed so Upload can create it.
func (s *AttachmentStore) checkAttachmentsRoot() error {
	if strings.TrimSpace(s.adrDir) == "" {
		return fmt.Errorf("%w: ADR directory is empty", ErrAttachmentInvalid)
	}
	if err := adrOps.validateDirNotLinked(s.adrDir); err != nil {
		return fmt.Errorf("%w: ADR directory: %v", ErrAttachmentInvalid, err)
	}
	if _, _, err := adrOps.resolveDirWithinRoot(s.adrDir, s.dir); err != nil {
		return fmt.Errorf("%w: attachments directory: %v", ErrAttachmentInvalid, err)
	}
	return nil
}

// ensureOwnerDir creates the owner directory and re-validates the real parent
// chain afterward so a link cannot be substituted before a write.
func (s *AttachmentStore) ensureOwnerDir(adrUUID string) (string, error) {
	dir, err := s.ownerDir(adrUUID)
	if err != nil {
		return "", err
	}
	if err := adrOps.mkdirAllWithinRoot(s.adrDir, dir, 0o755); err != nil {
		return "", fmt.Errorf("create attachments directory: %w", err)
	}
	if err := s.checkAttachmentsRoot(); err != nil {
		return "", err
	}
	if _, exists, err := adrOps.resolveDirWithinRoot(s.dir, dir); err != nil {
		return "", fmt.Errorf("%w: owner directory: %v", ErrAttachmentInvalid, err)
	} else if !exists {
		return "", fmt.Errorf("%w: owner directory was not created", ErrAttachmentInvalid)
	}
	return dir, nil
}

// Dir returns the absolute attachments directory.
func (s *AttachmentStore) Dir() string {
	return s.dir
}

// MaxFileBytes returns the configured per-file limit (0 means unlimited).
func (s *AttachmentStore) MaxFileBytes() int64 { return s.maxFileBytes }

func (s *AttachmentStore) ownerDir(adrUUID string) (string, error) {
	if !uuidPattern.MatchString(adrUUID) {
		return "", fmt.Errorf("%w: invalid ADR UUID", ErrAttachmentInvalid)
	}
	if err := s.checkAttachmentsRoot(); err != nil {
		return "", err
	}
	dir := filepath.Join(s.dir, strings.ToLower(adrUUID))
	if !isWithinDir(s.dir, dir) {
		return "", fmt.Errorf("%w: owner escapes attachments directory", ErrAttachmentInvalid)
	}
	if err := checkRealOwnerDir(s.dir, dir); err != nil {
		return "", err
	}
	return dir, nil
}

// checkRealOwnerDir rejects an existing owner directory that is a symlink or
// junction, or whose real resolved path is outside the attachments root. A
// missing owner directory is allowed so Upload can create it.
func checkRealOwnerDir(root, dir string) error {
	if _, _, err := adrOps.resolveDirWithinRoot(root, dir); err != nil {
		return fmt.Errorf("%w: owner directory: %v", ErrAttachmentInvalid, err)
	}
	return nil
}

// Upload validates and stores one file owned by adrUUID. The returned
// attachment contains the stored filename, size, detected content type, hash,
// and inline flag.
func (s *AttachmentStore) Upload(adrUUID, originalName string, data []byte) (*Attachment, error) {
	if _, err := s.ownerDir(adrUUID); err != nil {
		return nil, err
	}
	if s.maxFileBytes > 0 && int64(len(data)) > s.maxFileBytes {
		return nil, fmt.Errorf("%w: limit is %d bytes", ErrAttachmentTooLarge, s.maxFileBytes)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrAttachmentInvalid)
	}
	contentType, inline := sniffAttachmentType(data)
	base, ext, err := sanitizeAttachmentName(originalName)
	if err != nil {
		return nil, err
	}
	dir, err := s.ensureOwnerDir(adrUUID)
	if err != nil {
		return nil, err
	}
	filename, err := writeUniqueAttachment(s.adrDir, dir, base, ext, data)
	if err != nil {
		return nil, err
	}
	return newAttachment(adrUUID, filename, data, contentType, inline), nil
}

// List returns every attachment owned by adrUUID, sorted by filename.
func (s *AttachmentStore) List(adrUUID string) ([]Attachment, error) {
	dir, err := s.ownerDir(adrUUID)
	if err != nil {
		return nil, err
	}
	entries, err := adrOps.readDirWithinRoot(s.adrDir, dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Attachment{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read attachments directory: %w", err)
	}
	result := make([]Attachment, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		attachment, readErr := readAttachment(s.adrDir, strings.ToLower(adrUUID), dir, entry.Name())
		if readErr != nil {
			continue
		}
		result = append(result, *attachment)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Filename < result[j].Filename })
	return result, nil
}

// Get returns one attachment owned by adrUUID and its bytes.
func (s *AttachmentStore) Get(adrUUID, filename string) (*Attachment, []byte, error) {
	path, err := s.resolve(adrUUID, filename)
	if err != nil {
		return nil, nil, err
	}
	info, err := adrOps.statWithinRoot(s.adrDir, path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrAttachmentNotFound
	}
	if err != nil {
		if errors.Is(err, fsutil.ErrUnsafePath) {
			return nil, nil, fmt.Errorf("%w: symlink or junction in attachment path", ErrAttachmentInvalid)
		}
		return nil, nil, fmt.Errorf("read attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%w: not a regular file", ErrAttachmentInvalid)
	}
	data, err := adrOps.readFileWithinRoot(s.adrDir, path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, ErrAttachmentNotFound
		}
		if errors.Is(err, fsutil.ErrUnsafePath) {
			return nil, nil, fmt.Errorf("%w: symlink or junction in attachment path", ErrAttachmentInvalid)
		}
		return nil, nil, fmt.Errorf("read attachment: %w", err)
	}
	contentType, inline := sniffAttachmentType(data)
	return newAttachment(adrUUID, filename, data, contentType, inline), data, nil
}

// ErrAttachmentConflict reports that an attachment replace used a stale
// If-Match hash. It maps to HTTP 412.
var ErrAttachmentConflict = errors.New("attachment was modified")

// Replace overwrites the bytes of an existing attachment at the same name.
func (s *AttachmentStore) Replace(adrUUID, filename string, data []byte) (*Attachment, error) {
	return s.ReplaceChecked(adrUUID, filename, data, "")
}

// ReplaceChecked replaces an attachment under the shared ADR directory lock.
// When ifMatch is non-empty the current bytes are hashed and compared inside
// the same critical section as the write, so a stale optimistic-lock value
// cannot overwrite a concurrent edit.
func (s *AttachmentStore) ReplaceChecked(adrUUID, filename string, data []byte, ifMatch string) (*Attachment, error) {
	lock := projectLockForDir(s.adrDir)
	lock.Lock()
	defer lock.Unlock()
	path, err := s.resolve(adrUUID, filename)
	if err != nil {
		return nil, err
	}
	if s.maxFileBytes > 0 && int64(len(data)) > s.maxFileBytes {
		return nil, fmt.Errorf("%w: limit is %d bytes", ErrAttachmentTooLarge, s.maxFileBytes)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrAttachmentInvalid)
	}
	info, err := adrOps.statWithinRoot(s.adrDir, path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrAttachmentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrAttachmentInvalid)
	}
	if ifMatch != "" {
		current, readErr := adrOps.readFileWithinRoot(s.adrDir, path)
		if readErr != nil {
			return nil, fmt.Errorf("read attachment: %w", readErr)
		}
		expected := strings.Trim(strings.TrimSpace(ifMatch), `"`)
		if expected != "*" && expected != sha256Hex(current) {
			return nil, fmt.Errorf("%w: if-match hash %q does not match current content", ErrAttachmentConflict, expected)
		}
	}
	contentType, inline := sniffAttachmentType(data)
	if err := adrOps.writeFileAtomicWithinRoot(s.adrDir, path, data, 0o644); err != nil {
		return nil, fmt.Errorf("write attachment: %w", err)
	}
	return newAttachment(adrUUID, filename, data, contentType, inline), nil
}

// Restore writes exact bytes at an existing or new attachment name. It is the
// undo counterpart to Upload/Replace and never allocates a collision suffix.
func (s *AttachmentStore) Restore(adrUUID, filename string, data []byte) (*Attachment, error) {
	lock := projectLockForDir(s.adrDir)
	lock.Lock()
	defer lock.Unlock()
	return s.restoreLocked(adrUUID, filename, data)
}

// RestoreChecked restores exact bytes under the shared attachment lock with an
// optional content-hash precondition. exists reports whether the target is
// expected to exist: true requires the current hash to equal ifMatch; false
// means recreating a deleted attachment and refuses if another writer has
// since created it.
func (s *AttachmentStore) RestoreChecked(adrUUID, filename string, data []byte, ifMatch string, exists bool) (*Attachment, error) {
	lock := projectLockForDir(s.adrDir)
	lock.Lock()
	defer lock.Unlock()
	path, err := s.resolve(adrUUID, filename)
	if err != nil {
		return nil, err
	}
	current, readErr := adrOps.readFileWithinRoot(s.adrDir, path)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return nil, fmt.Errorf("read attachment: %w", readErr)
	}
	currentExists := readErr == nil
	if exists {
		if !currentExists {
			return nil, fmt.Errorf("%w: attachment no longer exists", ErrAttachmentConflict)
		}
		if ifMatch != "" && sha256Hex(current) != strings.Trim(strings.TrimSpace(ifMatch), `"`) {
			return nil, fmt.Errorf("%w: if-match hash does not match current content", ErrAttachmentConflict)
		}
	} else if currentExists {
		return nil, fmt.Errorf("%w: attachment was recreated by another writer", ErrAttachmentConflict)
	}
	return s.restoreLocked(adrUUID, filename, data)
}

func (s *AttachmentStore) restoreLocked(adrUUID, filename string, data []byte) (*Attachment, error) {
	path, err := s.resolve(adrUUID, filename)
	if err != nil {
		return nil, err
	}
	if _, err := s.ensureOwnerDir(adrUUID); err != nil {
		return nil, err
	}
	if info, statErr := adrOps.statWithinRoot(s.adrDir, path); statErr == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrAttachmentInvalid)
	} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		if _, exists, dirErr := adrOps.resolveDirWithinRoot(s.adrDir, filepath.Dir(path)); dirErr != nil || !exists {
			return nil, fmt.Errorf("%w: %v", ErrAttachmentInvalid, statErr)
		}
	}
	contentType, inline := sniffAttachmentType(data)
	if err := adrOps.writeFileAtomicWithinRoot(s.adrDir, path, data, 0o644); err != nil {
		return nil, fmt.Errorf("write attachment: %w", err)
	}
	return newAttachment(adrUUID, filename, data, contentType, inline), nil
}

// Rename changes an attachment's filename within its owner folder. The caller
// is responsible for rewriting body references.
func (s *AttachmentStore) Rename(adrUUID, oldName, newName string) (*Attachment, error) {
	oldPath, err := s.resolve(adrUUID, oldName)
	if err != nil {
		return nil, err
	}
	info, err := adrOps.statWithinRoot(s.adrDir, oldPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrAttachmentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrAttachmentInvalid)
	}
	base, ext, err := sanitizeAttachmentName(newName)
	if err != nil {
		return nil, err
	}
	dir, err := s.ownerDir(adrUUID)
	if err != nil {
		return nil, err
	}
	filename := base + ext
	newPath := filepath.Join(dir, filename)
	if !isWithinDir(dir, newPath) {
		return nil, fmt.Errorf("%w: path escapes owner folder", ErrAttachmentInvalid)
	}
	if _, err := adrOps.checkPathWithinRoot(s.adrDir, newPath); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAttachmentInvalid, err)
	}
	if filename != oldName {
		if _, statErr := adrOps.statWithinRoot(s.adrDir, newPath); statErr == nil {
			return nil, fmt.Errorf("%w: target name already exists", ErrAttachmentInvalid)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %v", ErrAttachmentInvalid, statErr)
		}
	}
	if err := adrOps.renameWithinRoot(s.adrDir, oldPath, newPath); err != nil {
		return nil, fmt.Errorf("rename attachment: %w", err)
	}
	data, err := adrOps.readFileWithinRoot(s.adrDir, newPath)
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}
	contentType, inline := sniffAttachmentType(data)
	return newAttachment(adrUUID, filename, data, contentType, inline), nil
}

// Delete removes one attachment from its owner folder.
func (s *AttachmentStore) Delete(adrUUID, filename string) error {
	return s.DeleteChecked(adrUUID, filename, "")
}

// DeleteChecked removes one attachment under the shared attachment lock and
// refuses on a content-hash mismatch when ifMatch is provided.
func (s *AttachmentStore) DeleteChecked(adrUUID, filename, ifMatch string) error {
	lock := projectLockForDir(s.adrDir)
	lock.Lock()
	defer lock.Unlock()
	path, err := s.resolve(adrUUID, filename)
	if err != nil {
		return err
	}
	info, err := adrOps.statWithinRoot(s.adrDir, path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrAttachmentNotFound
	}
	if err != nil {
		return fmt.Errorf("read attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: not a regular file", ErrAttachmentInvalid)
	}
	if ifMatch != "" {
		current, readErr := adrOps.readFileWithinRoot(s.adrDir, path)
		if readErr != nil {
			return fmt.Errorf("read attachment: %w", readErr)
		}
		if sha256Hex(current) != strings.Trim(strings.TrimSpace(ifMatch), `"`) {
			return fmt.Errorf("%w: if-match hash does not match current content", ErrAttachmentConflict)
		}
	}
	if err := adrOps.removeWithinRoot(s.adrDir, path); err != nil {
		return fmt.Errorf("remove attachment: %w", err)
	}
	return nil
}

// DeleteAll removes an ADR's whole attachment folder. A missing folder is not
// an error.
func (s *AttachmentStore) DeleteAll(adrUUID string) error {
	dir, err := s.ownerDir(adrUUID)
	if err != nil {
		return err
	}
	_, exists, err := adrOps.resolveDirWithinRoot(s.dir, dir)
	if err != nil {
		return fmt.Errorf("%w: owner directory: %v", ErrAttachmentInvalid, err)
	}
	if !exists {
		return nil
	}
	if err := adrOps.removeAllWithinRoot(s.adrDir, dir); err != nil {
		return fmt.Errorf("remove attachment folder: %w", err)
	}
	return nil
}

// Inventory returns the current on-disk attachment state.
func (s *AttachmentStore) Inventory() (AttachmentInventory, error) {
	inventory := AttachmentInventory{Owners: map[string]map[string]bool{}}
	if err := s.checkAttachmentsRoot(); err != nil {
		return inventory, err
	}
	entries, err := adrOps.readDirWithinRoot(s.dir, s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return inventory, nil
	}
	if err != nil {
		return inventory, fmt.Errorf("read attachments directory: %w", err)
	}
	for _, entry := range entries {
		entryPath := filepath.Join(s.dir, entry.Name())
		info, lstatErr := adrOps.statWithinRoot(s.dir, entryPath)
		if lstatErr != nil {
			continue
		}
		if info.IsDir() {
			owner := strings.ToLower(entry.Name())
			if !uuidPattern.MatchString(owner) {
				continue
			}
			if err := checkRealOwnerDir(s.dir, entryPath); err != nil {
				continue
			}
			files, readErr := adrOps.readDirWithinRoot(s.dir, entryPath)
			if readErr != nil {
				continue
			}
			names := map[string]bool{}
			for _, file := range files {
				filePath := filepath.Join(entryPath, file.Name())
				fileInfo, fileErr := adrOps.statWithinRoot(s.dir, filePath)
				if fileErr != nil || !fileInfo.Mode().IsRegular() {
					continue
				}
				names[file.Name()] = true
			}
			inventory.Owners[owner] = names
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		inventory.Legacy = append(inventory.Legacy, entry.Name())
	}
	sort.Strings(inventory.Legacy)
	return inventory, nil
}

func (s *AttachmentStore) resolve(adrUUID, filename string) (string, error) {
	dir, err := s.ownerDir(adrUUID)
	if err != nil {
		return "", err
	}
	if filename == "" || filename == "." || filename == ".." ||
		filepath.Base(filename) != filename || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") {
		return "", fmt.Errorf("%w: invalid attachment name", ErrAttachmentInvalid)
	}
	path := filepath.Join(dir, filename)
	if !isWithinDir(dir, path) {
		return "", fmt.Errorf("%w: path escapes owner folder", ErrAttachmentInvalid)
	}
	return path, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newAttachment(owner, filename string, data []byte, contentType string, inline bool) *Attachment {
	return &Attachment{
		Owner:       strings.ToLower(owner),
		Filename:    filename,
		Size:        int64(len(data)),
		ContentType: contentType,
		Hash:        sha256Hex(data),
		Inline:      inline,
	}
}

func readAttachment(root, owner, dir, filename string) (*Attachment, error) {
	path := filepath.Join(dir, filename)
	info, err := adrOps.statWithinRoot(root, path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrAttachmentNotFound
	}
	data, err := adrOps.readFileWithinRoot(root, path)
	if err != nil {
		return nil, err
	}
	contentType, inline := sniffAttachmentType(data)
	return newAttachment(owner, filename, data, contentType, inline), nil
}

func writeUniqueAttachment(root, dir, base, ext string, data []byte) (string, error) {
	for attempt := 1; attempt <= 1000; attempt++ {
		name := base
		if attempt > 1 {
			name = fmt.Sprintf("%s-%d", base, attempt)
		}
		if len(name) > attachmentNameMaxLen {
			name = name[:attachmentNameMaxLen]
		}
		filename := name + ext
		path := filepath.Join(dir, filename)
		file, err := adrOps.openFileWithinRoot(root, path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("create attachment: %w", err)
		}
		if _, writeErr := adrOps.attachmentFileWrite(file, data); writeErr != nil {
			_ = adrOps.attachmentFileClose(file)
			_ = adrOps.removeWithinRoot(root, path)
			return "", fmt.Errorf("write attachment: %w", writeErr)
		}
		if closeErr := adrOps.attachmentFileClose(file); closeErr != nil {
			_ = adrOps.removeWithinRoot(root, path)
			return "", fmt.Errorf("write attachment: %w", closeErr)
		}
		return filename, nil
	}
	return "", fmt.Errorf("could not allocate a unique attachment name")
}

func sanitizeAttachmentName(original string) (string, string, error) {
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(original, "\\", "/")))
	ext := strings.ToLower(filepath.Ext(name))
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.ToLower(base)
	base = invalidNamePattern.ReplaceAllString(base, "-")
	base = strings.Trim(base, ".-_")
	if base == "" {
		return "", "", fmt.Errorf("%w: missing name", ErrAttachmentInvalid)
	}
	if len(base) > attachmentNameMaxLen {
		base = base[:attachmentNameMaxLen]
	}
	if ext == "." {
		ext = ""
	}
	if len(ext) > 16 {
		return "", "", fmt.Errorf("%w: unsupported extension", ErrAttachmentInvalid)
	}
	return base, ext, nil
}

func sniffAttachmentType(data []byte) (string, bool) {
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp", true
	}
	contentType := http.DetectContentType(data)
	if strings.HasPrefix(contentType, "image/") {
		switch contentType {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			return contentType, true
		}
	}
	if contentType == "" || contentType == "application/octet-stream" {
		return "application/octet-stream", false
	}
	return contentType, false
}

func isWithinDir(root, target string) bool {
	absRoot, err := adrOps.absPath(root)
	if err != nil {
		return false
	}
	absTarget, err := adrOps.absPath(target)
	if err != nil {
		return false
	}
	return absTarget == absRoot || strings.HasPrefix(absTarget, absRoot+string(filepath.Separator))
}
