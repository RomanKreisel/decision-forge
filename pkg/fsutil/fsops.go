package fsutil

import (
	"io"
	"os"
	"path/filepath"
)

// tempFile is the subset of *os.File used to stage atomic writes.
type tempFile interface {
	Name() string
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

// stableFile is the subset of *os.File used by the stable-read retry loop.
type stableFile interface {
	io.Reader
	Stat() (os.FileInfo, error)
	Close() error
}

// fsHooks collects the filesystem operations this package performs so tests
// can exercise failure paths that a real filesystem cannot trigger
// deterministically. Production always uses the os/filepath implementations.
type fsHooks struct {
	abs        func(string) (string, error)
	rel        func(string, string) (string, error)
	lstat      func(string) (os.FileInfo, error)
	stat       func(string) (os.FileInfo, error)
	readFile   func(string) ([]byte, error)
	open       func(string) (*os.File, error)
	openStable func(string) (stableFile, error)
	openFile   func(string, int, os.FileMode) (*os.File, error)
	readDir    func(string) ([]os.DirEntry, error)
	mkdir      func(string, os.FileMode) error
	mkdirAll   func(string, os.FileMode) error
	remove     func(string) error
	readlink   func(string) (string, error)
	createTemp func(string) (tempFile, error)
	rename     func(string, string) error
	link       func(string, string) error
}

func defaultFSHooks() fsHooks {
	return fsHooks{
		abs:        filepath.Abs,
		rel:        filepath.Rel,
		lstat:      os.Lstat,
		stat:       os.Stat,
		readFile:   os.ReadFile,
		open:       os.Open,
		openStable: func(path string) (stableFile, error) { return os.Open(path) },
		openFile:   os.OpenFile,
		readDir:    os.ReadDir,
		mkdir:      os.Mkdir,
		mkdirAll:   os.MkdirAll,
		remove:     os.Remove,
		readlink:   os.Readlink,
		createTemp: func(dir string) (tempFile, error) { return os.CreateTemp(dir, ".df-*.tmp") },
		rename:     os.Rename,
		link:       os.Link,
	}
}

var fs = defaultFSHooks()
