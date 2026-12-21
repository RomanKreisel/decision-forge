package export

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// Sink receives generated files.
type Sink interface {
	WriteFile(name string, data []byte) error
	WriteReader(name string, r io.Reader) error
}

// DirSink writes into a staging directory and swaps it into place on Commit.
type DirSink struct {
	root    string
	staging string
}

// NewDirSink creates a staging directory next to root.
func NewDirSink(root string) (*DirSink, error) {
	root = filepath.Clean(root)
	if root == "." || root == string(filepath.Separator) {
		return nil, fmt.Errorf("%w: invalid output directory", ErrInvalidOption)
	}
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		return nil, fmt.Errorf("create output parent: %w", err)
	}
	suffix, err := randomSuffix()
	if err != nil {
		return nil, err
	}
	staging := root + ".tmp-" + suffix
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	if err := fsutil.ValidateDirNotLinked(staging); err != nil {
		return nil, fmt.Errorf("staging directory: %w", err)
	}
	if err := fsutil.ValidateDirNotLinked(root); err != nil {
		return nil, fmt.Errorf("output directory: %w", err)
	}
	return &DirSink{root: root, staging: staging}, nil
}

// WriteFile writes one file under the staging directory.
func (s *DirSink) WriteFile(name string, data []byte) error {
	path, err := safeJoin(s.staging, name)
	if err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(s.staging, filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", name, err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(s.staging, path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// WriteReader copies a reader into one staged file.
func (s *DirSink) WriteReader(name string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return s.WriteFile(name, data)
}

// Commit swaps the staging directory into root. A previous export must be
// managed (its manifest must account for every existing file).
func (s *DirSink) Commit() error {
	parent := filepath.Dir(s.staging)
	cleanup := func(path string) {
		_ = fsutil.RemoveAllWithinRoot(parent, path)
	}
	if err := fsutil.ValidateDirNotLinked(s.staging); err != nil {
		return err
	}
	if err := validateManagedTarget(s.root); err != nil {
		cleanup(s.staging)
		return err
	}
	backup := s.root + ".old-" + filepath.Base(s.staging)[strings.LastIndex(filepath.Base(s.staging), "-")+1:]
	hadOld := false
	if _, err := fsutil.StatWithinRoot(parent, s.root); err == nil {
		hadOld = true
		if err := fsutil.RenameWithinRoot(parent, s.root, backup); err != nil {
			cleanup(s.staging)
			return fmt.Errorf("move old export aside: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		cleanup(s.staging)
		return fmt.Errorf("inspect output directory: %w", err)
	}
	if err := fsutil.RenameWithinRoot(parent, s.staging, s.root); err != nil {
		if hadOld {
			_ = fsutil.RenameWithinRoot(parent, backup, s.root)
		}
		cleanup(s.staging)
		return fmt.Errorf("install export: %w", err)
	}
	if hadOld {
		cleanup(backup)
	}
	return nil
}

// Abort discards the staging directory.
func (s *DirSink) Abort() {
	_ = fsutil.RemoveAllWithinRoot(filepath.Dir(s.staging), s.staging)
}

// Staging returns the staging directory (for tests).
func (s *DirSink) Staging() string { return s.staging }

func validateManagedTarget(root string) error {
	if err := fsutil.ValidateDirNotLinked(root); err != nil {
		return fmt.Errorf("inspect output directory: %w", err)
	}
	entries, err := fsutil.ReadDirWithinRoot(root, root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect output directory: %w", err)
	}
	if len(entries) == 0 {
		return nil
	}
	data, err := fsutil.ReadFileWithinRoot(root, filepath.Join(root, "export-manifest.json"))
	if err != nil {
		return fmt.Errorf("output directory is not empty and has no export manifest; choose a new directory or empty it yourself")
	}
	var manifest struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("output manifest is unreadable: %w", err)
	}
	allowed := map[string]bool{"export-manifest.json": true}
	for _, f := range manifest.Files {
		allowed[filepath.ToSlash(f.Path)] = true
	}
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, err := fsutil.ReadDirWithinRoot(root, dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			p := filepath.Join(dir, entry.Name())
			info, statErr := fsutil.StatWithinRoot(root, p)
			if statErr != nil {
				return statErr
			}
			if info.IsDir() {
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("output directory contains a non-regular entry %q; refusing to delete it", filepath.ToSlash(p))
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			if !allowed[filepath.ToSlash(rel)] {
				return fmt.Errorf("output directory contains an unknown file %q; refusing to delete it", filepath.ToSlash(rel))
			}
		}
		return nil
	}
	return walk(root)
}

// zipLimitedWriter enforces the archive byte limit on the actual compressed
// output as zip.Writer writes it, so valid archives are not rejected by an
// uncompressed-size estimate and oversized archives cannot grow unbounded.
type zipLimitedWriter struct {
	w         io.Writer
	remaining int64
	limited   bool
}

func (l *zipLimitedWriter) Write(p []byte) (int, error) {
	if l.limited && int64(len(p)) > l.remaining {
		return 0, ErrOutputTooLarge
	}
	n, err := l.w.Write(p)
	if l.limited {
		l.remaining -= int64(n)
	}
	return n, err
}

// ZipSink builds a ZIP in memory.
type ZipSink struct {
	buf    bytes.Buffer
	writer *zip.Writer
	prefix string
	limit  int64
	out    *zipLimitedWriter
	err    error
}

// NewZipSink creates a ZIP sink with the given top-level folder.
func NewZipSink(prefix string, limit int64) *ZipSink {
	z := &ZipSink{prefix: strings.Trim(prefix, "/"), limit: limit}
	z.out = &zipLimitedWriter{w: &z.buf, remaining: limit, limited: limit > 0}
	z.writer = zip.NewWriter(z.out)
	return z
}

// WriteFile adds one file to the ZIP.
func (z *ZipSink) WriteFile(name string, data []byte) error {
	return z.WriteReader(name, bytes.NewReader(data))
}

// WriteReader adds one file to the ZIP.
func (z *ZipSink) WriteReader(name string, r io.Reader) error {
	if z.err != nil {
		return z.err
	}
	name = strings.TrimPrefix(filepath.ToSlash(name), "/")
	if z.prefix != "" {
		name = z.prefix + "/" + name
	}
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
	w, err := z.writer.CreateHeader(header)
	if err != nil {
		if errors.Is(err, ErrOutputTooLarge) {
			err = ErrOutputTooLarge
		}
		z.err = err
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		if errors.Is(err, ErrOutputTooLarge) {
			err = ErrOutputTooLarge
		}
		z.err = err
		return err
	}
	if err := z.writer.Flush(); err != nil {
		if errors.Is(err, ErrOutputTooLarge) {
			err = ErrOutputTooLarge
		}
		z.err = err
		return err
	}
	return nil
}

// Close finalizes the ZIP.
func (z *ZipSink) Close() error {
	if z.err != nil {
		return z.err
	}
	if err := z.writer.Close(); err != nil {
		if errors.Is(err, ErrOutputTooLarge) {
			err = ErrOutputTooLarge
		}
		z.err = err
		return err
	}
	return nil
}

// Bytes returns the finished ZIP.
func (z *ZipSink) Bytes() []byte {
	return z.buf.Bytes()
}

func safeJoin(root, name string) (string, error) {
	name = filepath.FromSlash(strings.TrimPrefix(name, "/"))
	if name == "" || filepath.IsAbs(name) {
		return "", fmt.Errorf("%w: invalid output path %q", ErrInvalidOption, name)
	}
	clean := filepath.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: output path escapes the target: %q", ErrInvalidOption, name)
	}
	return filepath.Join(root, clean), nil
}

func randomSuffix() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
