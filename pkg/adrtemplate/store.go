package adrtemplate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/etag"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// DefaultTemplateName is the name of the template that init writes into a new
// project configuration.
const DefaultTemplateName = config.DefaultTemplateName

// DefaultTemplatePath is the config-relative path of the template that init
// writes into a new project.
const DefaultTemplatePath = config.DefaultTemplatePath

// ErrTemplateNotFound reports that no template is configured or that the
// configured template file does not exist.
var ErrTemplateNotFound = errors.New("ADR template not found")

// ErrTemplateConflict reports that a write was rejected because the template
// changed since the caller read it.
var ErrTemplateConflict = errors.New("ADR template was modified")

// ErrTemplateAlreadyExists reports that a create write was rejected because
// the template file already exists.
var ErrTemplateAlreadyExists = errors.New("ADR template already exists")

// Template is one configured ADR template and its raw Markdown content.
type Template struct {
	// Name is the configured template name.
	Name string
	// Path is the configured path relative to the ADR directory.
	Path string
	// Content is the raw Markdown of the template, including frontmatter.
	Content []byte
}

// Store reads and writes the primary configured ADR template within an ADR
// directory. The primary template is the first entry in the project's
// templates list; projects normally configure exactly one.
type Store struct {
	adrDir    string
	templates []config.TemplateRef

	obsMu    sync.Mutex
	observer ContentWriteObserver
}

// ContentWrite describes a completed template write.
type ContentWrite struct {
	Name       string
	Path       string
	NewContent string
	Deleted    bool
}

// ContentWriteObserver is notified after a successful template write.
type ContentWriteObserver func(ContentWrite)

// SetContentWriteObserver installs the observer. Nil disables it.
func (s *Store) SetContentWriteObserver(observer ContentWriteObserver) {
	s.obsMu.Lock()
	defer s.obsMu.Unlock()
	s.observer = observer
}

func (s *Store) notifyContentWrite(event ContentWrite) {
	s.obsMu.Lock()
	observer := s.observer
	s.obsMu.Unlock()
	if observer == nil {
		return
	}
	observer(event)
}

// WriteByNameSuppressed is WriteByName for undo writes, which must not notify
// the content-write observer.
func (s *Store) WriteByNameSuppressed(name string, content []byte, ifMatch string) (Template, string, error) {
	return s.writeByName(name, content, ifMatch, false)
}

// templateStoreLocks serializes template check-and-write operations per ADR
// directory inside one process, mirroring the ADR repository lock. External
// writers do not honor it, which is why writes still compare ETags.
var templateStoreLocks sync.Map

func templateStoreLock(adrDir string) *sync.Mutex {
	key, err := filepath.Abs(adrDir)
	if err != nil {
		key = adrDir
	}
	actual, _ := templateStoreLocks.LoadOrStore(key, &sync.Mutex{})
	return actual.(*sync.Mutex)
}

// NewStore returns a Store for the given ADR directory and configured
// templates.
func NewStore(adrDir string, templates []config.TemplateRef) *Store {
	return &Store{adrDir: adrDir, templates: templates}
}

// ETag returns the bare content hash of data. The API layer wraps it in the
// strong quoted form used for ADR resources.
func ETag(data []byte) string {
	return etag.Compute(data)
}

// primaryRef returns the template reference this store operates on.
func (s *Store) primaryRef() (config.TemplateRef, error) {
	if len(s.templates) == 0 {
		return config.TemplateRef{}, ErrTemplateNotFound
	}
	return s.templates[0], nil
}

// refByName returns the configured template with the given name, or the
// primary template when name is empty.
func (s *Store) refByName(name string) (config.TemplateRef, error) {
	if name == "" {
		return s.primaryRef()
	}
	for _, ref := range s.templates {
		if ref.Name == name {
			return ref, nil
		}
	}
	return config.TemplateRef{}, fmt.Errorf("%w: %q", ErrTemplateNotFound, name)
}

// resolve returns the named template reference and its absolute path,
// rejecting paths outside the ADR directory.
func (s *Store) resolve(name string) (config.TemplateRef, string, error) {
	ref, err := s.refByName(name)
	if err != nil {
		return config.TemplateRef{}, "", err
	}

	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return config.TemplateRef{}, "", fmt.Errorf("resolve adr dir: %w", err)
	}
	absPath, err := resolveTemplatePath(absAdrDir, ref)
	if err != nil {
		return config.TemplateRef{}, "", err
	}
	return ref, absPath, nil
}

// resolveTemplatePath resolves one configured template reference to an
// absolute path inside absAdrDir.
func resolveTemplatePath(absAdrDir string, ref config.TemplateRef) (string, error) {
	if err := fsutil.ValidateDirNotLinked(absAdrDir); err != nil {
		return "", fmt.Errorf("template %q path %q: %w", ref.Name, ref.Path, err)
	}
	tPath := filepath.FromSlash(ref.Path)
	if filepath.IsAbs(tPath) {
		return "", fmt.Errorf("template %q path %q is absolute", ref.Name, ref.Path)
	}
	absPath := filepath.Clean(filepath.Join(absAdrDir, tPath))
	if !config.IsWithinRoot(absAdrDir, absPath) {
		return "", fmt.Errorf("template %q path %q resolves outside adr_dir %q", ref.Name, ref.Path, absAdrDir)
	}
	if err := ensureResolvedWithinRoot(absAdrDir, absPath); err != nil {
		return "", fmt.Errorf("template %q path %q: %w", ref.Name, ref.Path, err)
	}
	return absPath, nil
}

// ensureResolvedWithinRoot rejects a target reached through a symlink or
// Windows junction. It shares the corpus-wide path confinement helper so a
// linked parent directory (even one pointing inside root) or a linked final
// template is refused instead of followed.
func ensureResolvedWithinRoot(root, target string) error {
	_, err := fsutil.CheckPathWithinRoot(root, target)
	return err
}

// Read returns the primary template and its content.
func (s *Store) Read() (Template, error) {
	return s.ReadByName("")
}

// ReadByName returns the named template and its content. An empty name selects
// the primary template.
func (s *Store) ReadByName(name string) (Template, error) {
	ref, absPath, err := s.resolve(name)
	if err != nil {
		return Template{}, err
	}
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return Template{}, fmt.Errorf("resolve adr dir: %w", err)
	}
	data, err := fsutil.ReadFileWithinRoot(absAdrDir, absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Template{}, fmt.Errorf("%w: %s", ErrTemplateNotFound, ref.Path)
		}
		return Template{}, fmt.Errorf("read template: %w", err)
	}
	return Template{Name: ref.Name, Path: ref.Path, Content: data}, nil
}

// Write replaces the primary template with content after checking that the
// current content still matches ifMatch. It returns the stored template and its
// new ETag.
func (s *Store) Write(content []byte, ifMatch string) (Template, string, error) {
	return s.WriteByName("", content, ifMatch)
}

// WriteByName replaces the named template with content after checking that the
// current content still matches ifMatch.
func (s *Store) WriteByName(name string, content []byte, ifMatch string) (Template, string, error) {
	return s.writeByName(name, content, ifMatch, true)
}

func (s *Store) writeByName(name string, content []byte, ifMatch string, notify bool) (Template, string, error) {
	lock := templateStoreLock(s.adrDir)
	lock.Lock()
	defer lock.Unlock()

	current, err := s.ReadByName(name)
	if err != nil {
		return Template{}, "", err
	}
	if ifMatch != ETag(current.Content) {
		return Template{}, "", ErrTemplateConflict
	}

	if err := s.writeFile(name, content); err != nil {
		return Template{}, "", err
	}
	ref, _, err := s.resolve(name)
	if err != nil {
		return Template{}, "", err
	}
	if notify {
		s.notifyContentWrite(ContentWrite{Name: ref.Name, Path: ref.Path, NewContent: string(content)})
	}
	return Template{Name: ref.Name, Path: ref.Path, Content: content}, ETag(content), nil
}

// Reset replaces the primary template with the embedded default template and
// returns the stored template and its new ETag.
func (s *Store) Reset() (Template, string, error) {
	return s.ResetByName("")
}

// ResetByName replaces the named template with the embedded default template.
func (s *Store) ResetByName(name string) (Template, string, error) {
	lock := templateStoreLock(s.adrDir)
	lock.Lock()
	defer lock.Unlock()

	if err := s.writeFile(name, Content); err != nil {
		return Template{}, "", err
	}
	ref, _, err := s.resolve(name)
	if err != nil {
		return Template{}, "", err
	}
	s.notifyContentWrite(ContentWrite{Name: ref.Name, Path: ref.Path, NewContent: string(Content)})
	return Template{Name: ref.Name, Path: ref.Path, Content: Content}, ETag(Content), nil
}

// EnsureByName creates the named template with the embedded default content
// when its file does not exist yet. It never overwrites an existing file, so
// registering a template (or re-saving the registry) is safe to repeat.
func (s *Store) EnsureByName(name string) error {
	lock := templateStoreLock(s.adrDir)
	lock.Lock()
	defer lock.Unlock()

	ref, _, err := s.resolve(name)
	if err != nil {
		return err
	}
	return s.ensure(ref)
}

// PathByName resolves the named template's path relative to the ADR
// directory. It is used by tooling that must predict a write path (proposal
// diffs, revert journal) without touching the file.
func (s *Store) PathByName(name string) (string, error) {
	_, absPath, err := s.resolve(name)
	if err != nil {
		return "", err
	}
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return "", fmt.Errorf("resolve adr dir: %w", err)
	}
	rel, err := filepath.Rel(absAdrDir, absPath)
	if err != nil {
		return "", fmt.Errorf("relativize template path: %w", err)
	}
	return filepath.ToSlash(rel), nil
}

// CreateByName creates the named template file with the given content. The
// file must not exist yet; updating an existing template goes through
// WriteByName. It is the write path for template-create proposals.
func (s *Store) CreateByName(name string, content []byte) (Template, string, error) {
	return s.createByName(name, content, true)
}

// CreateByNameSuppressed is CreateByName for undo writes, which must not notify
// the content-write observer.
func (s *Store) CreateByNameSuppressed(name string, content []byte) (Template, string, error) {
	return s.createByName(name, content, false)
}

func (s *Store) createByName(name string, content []byte, notify bool) (Template, string, error) {
	lock := templateStoreLock(s.adrDir)
	lock.Lock()
	defer lock.Unlock()

	if _, err := s.ReadByName(name); err == nil {
		return Template{}, "", fmt.Errorf("%w: %s", ErrTemplateAlreadyExists, name)
	} else if !errors.Is(err, ErrTemplateNotFound) {
		return Template{}, "", err
	}
	if err := s.writeFileExclusive(name, content); err != nil {
		if errors.Is(err, os.ErrExist) {
			return Template{}, "", fmt.Errorf("%w: %s", ErrTemplateAlreadyExists, name)
		}
		return Template{}, "", err
	}
	ref, _, err := s.resolve(name)
	if err != nil {
		return Template{}, "", err
	}
	if notify {
		s.notifyContentWrite(ContentWrite{Name: ref.Name, Path: ref.Path, NewContent: string(content)})
	}
	return Template{Name: ref.Name, Path: ref.Path, Content: content}, ETag(content), nil
}

// DeleteByName removes the named template file after checking that the
// current content still matches ifMatch. It is the inverse of CreateByName and
// is used by the change store for template-create undo.
func (s *Store) DeleteByName(name, ifMatch string) error {
	return s.deleteByName(name, ifMatch, true)
}

// DeleteByNameSuppressed is DeleteByName for undo writes, which must not notify
// the content-write observer.
func (s *Store) DeleteByNameSuppressed(name, ifMatch string) error {
	return s.deleteByName(name, ifMatch, false)
}

func (s *Store) deleteByName(name, ifMatch string, notify bool) error {
	lock := templateStoreLock(s.adrDir)
	lock.Lock()
	defer lock.Unlock()

	current, err := s.ReadByName(name)
	if err != nil {
		return err
	}
	if ifMatch != ETag(current.Content) {
		return ErrTemplateConflict
	}
	ref, absPath, err := s.resolve(name)
	if err != nil {
		return err
	}
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return fmt.Errorf("resolve adr dir: %w", err)
	}
	if err := fsutil.RemoveWithinRoot(absAdrDir, absPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrTemplateNotFound, name)
		}
		return fmt.Errorf("delete template: %w", err)
	}
	if notify {
		s.notifyContentWrite(ContentWrite{Name: ref.Name, Path: ref.Path, Deleted: true})
	}
	return nil
}

// ensure creates one template file with the embedded default content when it
// does not exist yet.
func (s *Store) ensure(ref config.TemplateRef) error {
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return fmt.Errorf("resolve adr dir: %w", err)
	}
	absPath, err := resolveTemplatePath(absAdrDir, ref)
	if err != nil {
		return err
	}
	if info, statErr := fsutil.StatWithinRoot(absAdrDir, absPath); statErr == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("template %q path is not a regular file", ref.Name)
		}
		return nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("stat template %q: %w", ref.Name, statErr)
	}
	if err := fsutil.MkdirAllWithinRoot(absAdrDir, filepath.Dir(absPath), 0o755); err != nil {
		return fmt.Errorf("create template directory: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(absAdrDir, filepath.Dir(absPath)); err != nil {
		return fmt.Errorf("template %q directory: %w", ref.Name, err)
	}
	if err := fsutil.WriteFileExclusiveWithinRoot(absAdrDir, absPath, Content, 0o644); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return fmt.Errorf("write template %q: %w", ref.Name, err)
	}
	return nil
}

func (s *Store) writeFile(name string, content []byte) error {
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return fmt.Errorf("resolve adr dir: %w", err)
	}
	_, absPath, err := s.resolve(name)
	if err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(absAdrDir, filepath.Dir(absPath), 0o755); err != nil {
		return fmt.Errorf("create template directory: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(absAdrDir, filepath.Dir(absPath)); err != nil {
		return fmt.Errorf("template directory: %w", err)
	}
	if _, err := fsutil.CheckPathWithinRoot(absAdrDir, absPath); err != nil {
		return fmt.Errorf("template path: %w", err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(absAdrDir, absPath, content, 0o644); err != nil {
		return fmt.Errorf("write template: %w", err)
	}
	return nil
}

func (s *Store) writeFileExclusive(name string, content []byte) error {
	absAdrDir, err := filepath.Abs(s.adrDir)
	if err != nil {
		return fmt.Errorf("resolve adr dir: %w", err)
	}
	_, absPath, err := s.resolve(name)
	if err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(absAdrDir, filepath.Dir(absPath), 0o755); err != nil {
		return fmt.Errorf("create template directory: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(absAdrDir, filepath.Dir(absPath)); err != nil {
		return fmt.Errorf("template directory: %w", err)
	}
	if _, err := fsutil.CheckPathWithinRoot(absAdrDir, absPath); err != nil {
		return fmt.Errorf("template path: %w", err)
	}
	return fsutil.WriteFileExclusiveWithinRoot(absAdrDir, absPath, content, 0o644)
}
