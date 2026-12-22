package fsutil

import (
	"errors"
	iofs "io/fs"
	"os"
	"strings"
	"testing"
	"time"
)

// withFS temporarily replaces the filesystem hooks for one test. Tests that
// use it run sequentially so they never race with the package's parallel
// tests, which only resume after all sequential tests finish.
func withFS(t *testing.T, mutate func(*fsHooks)) {
	t.Helper()
	original := fs
	mutate(&fs)
	t.Cleanup(func() { fs = original })
}

type fakeInfo struct {
	name string
	size int64
	mode os.FileMode
	mod  time.Time
}

func (i fakeInfo) Name() string       { return i.name }
func (i fakeInfo) Size() int64        { return i.size }
func (i fakeInfo) Mode() os.FileMode  { return i.mode }
func (i fakeInfo) ModTime() time.Time { return i.mod }
func (i fakeInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fakeInfo) Sys() any           { return nil }

func regularInfo(name string, size int64) os.FileInfo {
	return fakeInfo{name: name, size: size, mode: 0o644}
}

func dirInfo(name string) os.FileInfo {
	return fakeInfo{name: name, mode: os.ModeDir | 0o755}
}

func symlinkInfo(name string) os.FileInfo {
	return fakeInfo{name: name, mode: os.ModeSymlink | 0o777}
}

type fakeDirEntry struct {
	name    string
	dir     bool
	mode    iofs.FileMode
	info    os.FileInfo
	infoErr error
}

func (e fakeDirEntry) Name() string               { return e.name }
func (e fakeDirEntry) IsDir() bool                { return e.dir }
func (e fakeDirEntry) Type() iofs.FileMode        { return e.mode.Type() }
func (e fakeDirEntry) Info() (os.FileInfo, error) { return e.info, e.infoErr }

// countPath wraps lstat and overrides calls for one exact path, keyed by a
// one-based invocation counter.
func countPath(t *testing.T, target string, fn func(call int, path string) (os.FileInfo, error)) {
	t.Helper()
	original := fs.lstat
	calls := 0
	fs.lstat = func(path string) (os.FileInfo, error) {
		if path == target {
			calls++
			return fn(calls, path)
		}
		return original(path)
	}
}

func TestHidePathRejectsInvalidPath(t *testing.T) {
	// NUL is rejected by the Windows UTF-16 conversion; on other platforms
	// HidePath is already a no-op. Either way it must not panic.
	HidePath("bad\x00path")
}

func TestResolveRootAndRelatedErrors(t *testing.T) {
	boom := errors.New("boom")
	root := t.TempDir()

	t.Run("resolve root abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, err := ResolveRoot("x"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveRoot = %v", err)
		}
	})
	t.Run("resolve root not a directory", func(t *testing.T) {
		file := root + string(filepathSeparator()) + "plain.txt"
		if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveRoot(file); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveRoot(file) = %v", err)
		}
	})
	t.Run("resolve linked dir abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, err := ResolveLinkedDir("x"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveLinkedDir = %v", err)
		}
	})
	t.Run("resolve linked dir stat error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.stat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if _, err := ResolveLinkedDir(root); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveLinkedDir = %v", err)
		}
	})
	t.Run("resolve state root abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, err := ResolveStateRoot("x"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveStateRoot = %v", err)
		}
	})
	t.Run("resolve state root linked config rejected", func(t *testing.T) {
		base := t.TempDir()
		state := base + string(filepathSeparator()) + StateDirName
		if err := os.MkdirAll(state, 0o755); err != nil {
			t.Fatal(err)
		}
		config := state + string(filepathSeparator()) + "config.yml"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			h.lstat = func(path string) (os.FileInfo, error) {
				if path == config {
					return symlinkInfo("config.yml"), nil
				}
				return original(path)
			}
		})
		if _, err := ResolveStateRoot(base); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveStateRoot linked config = %v", err)
		}
	})
}

func filepathSeparator() string { return string(os.PathSeparator) }

func TestReadFileLimitAndOpenErrors(t *testing.T) {
	root := t.TempDir()
	path := root + string(filepathSeparator()) + "data.txt"
	if err := os.WriteFile(path, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")

	t.Run("second lstat fails", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			seen := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == path {
					seen++
					if seen == 4 {
						return nil, boom
					}
				}
				return original(p)
			}
		})
		if _, err := ReadFileLimitWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileLimitWithinRoot = %v", err)
		}
	})
	t.Run("open fails", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.open = func(string) (*os.File, error) { return nil, boom }
		})
		if _, err := ReadFileLimitWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileLimitWithinRoot = %v", err)
		}
		if _, err := OpenWithinRoot(root, path); !errors.Is(err, boom) {
			t.Fatalf("OpenWithinRoot = %v", err)
		}
	})
	t.Run("read from non-regular stream fails", func(t *testing.T) {
		dirFile, err := os.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = dirFile.Close() })
		withFS(t, func(h *fsHooks) {
			h.open = func(string) (*os.File, error) { return dirFile, nil }
		})
		if _, err := ReadFileLimitWithinRoot(root, path, 100); err == nil {
			t.Fatal("expected a read error from a directory handle")
		}
	})
	t.Run("file grew after stat", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == path {
					return regularInfo("data.txt", 0), nil
				}
				return original(p)
			}
		})
		if _, err := ReadFileLimitWithinRoot(root, path, 5); !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("ReadFileLimitWithinRoot over limit = %v", err)
		}
	})
	t.Run("limited success", func(t *testing.T) {
		data, err := ReadFileLimitWithinRoot(root, path, 100)
		if err != nil || string(data) != "0123456789" {
			t.Fatalf("ReadFileLimitWithinRoot = %q %v", data, err)
		}
	})
	t.Run("open file error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.openFile = func(string, int, os.FileMode) (*os.File, error) { return nil, boom }
		})
		if _, err := OpenFileWithinRoot(root, path, os.O_RDONLY, 0); !errors.Is(err, boom) {
			t.Fatalf("OpenFileWithinRoot = %v", err)
		}
		missing := root + string(filepathSeparator()) + "missing.txt"
		if _, err := OpenFileWithinRoot(root, missing, os.O_RDONLY, 0); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("OpenFileWithinRoot missing = %v", err)
		}
	})
	t.Run("read dir missing", func(t *testing.T) {
		missing := root + string(filepathSeparator()) + "missing-dir"
		if _, err := ReadDirWithinRoot(root, missing); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ReadDirWithinRoot missing = %v", err)
		}
	})
}

func TestMkdirAllWithinRootErrorPaths(t *testing.T) {
	boom := errors.New("boom")

	t.Run("resolve root fails after check", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "newdir"
		withFS(t, func(h *fsHooks) {
			original := h.stat
			calls := 0
			h.stat = func(p string) (os.FileInfo, error) {
				if p == root {
					calls++
					if calls == 2 {
						return nil, boom
					}
				}
				return original(p)
			}
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("resolved outside root", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "sub"
		withFS(t, func(h *fsHooks) {
			original := h.rel
			calls := 0
			h.rel = func(base, t string) (string, error) {
				calls++
				if calls == 2 {
					return "", boom
				}
				return original(base, t)
			}
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("missing root mkdir fails", func(t *testing.T) {
		base := t.TempDir()
		root := base + string(filepathSeparator()) + "missing-root"
		withFS(t, func(h *fsHooks) {
			h.mkdirAll = func(string, os.FileMode) error { return boom }
		})
		if err := MkdirAllWithinRoot(root, root+string(filepathSeparator())+"x", 0o755); !errors.Is(err, boom) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("missing root lstat after mkdir fails", func(t *testing.T) {
		base := t.TempDir()
		root := base + string(filepathSeparator()) + "missing-root"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == root {
					calls++
					if calls == 4 {
						return nil, boom
					}
				}
				return original(p)
			}
			h.mkdirAll = func(string, os.FileMode) error { return nil }
		})
		if err := MkdirAllWithinRoot(root, root+string(filepathSeparator())+"x", 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("missing root is not a directory after mkdir", func(t *testing.T) {
		base := t.TempDir()
		root := base + string(filepathSeparator()) + "missing-root"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == root {
					calls++
					if calls == 4 {
						return regularInfo("missing-root", 0), nil
					}
				}
				return original(p)
			}
			h.mkdirAll = func(string, os.FileMode) error { return nil }
		})
		if err := MkdirAllWithinRoot(root, root+string(filepathSeparator())+"x", 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("existing root lstat inspect error", func(t *testing.T) {
		root := t.TempDir()
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == root {
					calls++
					if calls == 5 {
						return nil, boom
					}
				}
				return original(p)
			}
		})
		if err := MkdirAllWithinRoot(root, root+string(filepathSeparator())+"x", 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("existing root not a directory", func(t *testing.T) {
		root := t.TempDir()
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == root {
					calls++
					if calls == 5 {
						return regularInfo("root", 0), nil
					}
				}
				return original(p)
			}
		})
		if err := MkdirAllWithinRoot(root, root+string(filepathSeparator())+"x", 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("root itself returns nil", func(t *testing.T) {
		root := t.TempDir()
		if err := MkdirAllWithinRoot(root, root, 0o755); err != nil {
			t.Fatalf("MkdirAllWithinRoot(root, root) = %v", err)
		}
	})
	t.Run("relative outside check fails", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "newdir"
		withFS(t, func(h *fsHooks) {
			original := h.rel
			calls := 0
			h.rel = func(base, t string) (string, error) {
				calls++
				if calls == 3 {
					return "", boom
				}
				return original(base, t)
			}
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("create child fails", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "child"
		withFS(t, func(h *fsHooks) {
			h.mkdir = func(string, os.FileMode) error { return boom }
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, boom) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("lstat after create child fails", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "child"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					calls++
					switch calls {
					case 1, 2:
						return nil, os.ErrNotExist
					case 3:
						return nil, boom
					}
				}
				return original(p)
			}
			h.mkdir = func(string, os.FileMode) error { return nil }
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("lstat child fails before create", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "child"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					calls++
					if calls == 1 {
						return nil, os.ErrNotExist
					}
					return nil, boom
				}
				return original(p)
			}
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
	t.Run("child is not a directory", func(t *testing.T) {
		root := t.TempDir()
		target := root + string(filepathSeparator()) + "child"
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					calls++
					if calls == 1 {
						return nil, os.ErrNotExist
					}
					return regularInfo("child", 0), nil
				}
				return original(p)
			}
		})
		if err := MkdirAllWithinRoot(root, target, 0o755); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("MkdirAllWithinRoot = %v", err)
		}
	})
}

func TestRemoveWithinRootAndTreeErrorPaths(t *testing.T) {
	boom := errors.New("boom")

	t.Run("remove lstat error", func(t *testing.T) {
		root := t.TempDir()
		path := root + string(filepathSeparator()) + "file.txt"
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if call == 3 {
					return nil, boom
				}
				return os.Lstat(p)
			})
		})
		if err := RemoveWithinRoot(root, path); !errors.Is(err, boom) {
			t.Fatalf("RemoveWithinRoot = %v", err)
		}
	})
	t.Run("remove sees symlink after validation", func(t *testing.T) {
		root := t.TempDir()
		path := root + string(filepathSeparator()) + "file.txt"
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if call == 3 {
					return symlinkInfo("file.txt"), nil
				}
				return os.Lstat(p)
			})
		})
		if err := RemoveWithinRoot(root, path); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("RemoveWithinRoot = %v", err)
		}
	})
	t.Run("remove tree read dir error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) { return nil, boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree entry vanished", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "gone"}}, nil
			}
		})
		if err := removeTree(dir); err != nil {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree lstat error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "bad"}}, nil
			}
			h.lstat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree symlink success", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "link"}}, nil
			}
			h.lstat = func(string) (os.FileInfo, error) { return symlinkInfo("link"), nil }
			h.remove = func(p string) error {
				if strings.HasSuffix(p, "link") {
					return nil
				}
				return os.Remove(p)
			}
		})
		if err := removeTree(dir); err != nil {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree symlink removal error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "link"}}, nil
			}
			h.lstat = func(string) (os.FileInfo, error) { return symlinkInfo("link"), nil }
			h.remove = func(string) error { return boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree nested directories", func(t *testing.T) {
		dir := t.TempDir()
		sub := dir + string(filepathSeparator()) + "sub"
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sub+string(filepathSeparator())+"file.txt", []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := removeTree(dir); err != nil {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree directory recursion error", func(t *testing.T) {
		dir := t.TempDir()
		sub := dir + string(filepathSeparator()) + "sub"
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			original := h.remove
			h.remove = func(p string) error {
				if p == sub {
					return boom
				}
				return original(p)
			}
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree non-regular entry error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "junction"}}, nil
			}
			h.lstat = func(string) (os.FileInfo, error) {
				return fakeInfo{name: "junction", mode: os.ModeNamedPipe | 0o600}, nil
			}
			h.remove = func(string) error { return boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree regular entry error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: "file"}}, nil
			}
			h.lstat = func(string) (os.FileInfo, error) { return regularInfo("file", 0), nil }
			h.remove = func(string) error { return boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("remove tree directory removal error", func(t *testing.T) {
		dir := t.TempDir()
		withFS(t, func(h *fsHooks) {
			h.remove = func(string) error { return boom }
		})
		if err := removeTree(dir); !errors.Is(err, boom) {
			t.Fatalf("removeTree = %v", err)
		}
	})
	t.Run("rename old path invalid", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		if err := RenameWithinRoot(root, outside+string(filepathSeparator())+"a", root+string(filepathSeparator())+"b"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("RenameWithinRoot = %v", err)
		}
	})
}

func TestReadFileStableRetryPaths(t *testing.T) {
	boom := errors.New("boom")

	newStableSetup := func(t *testing.T) (string, string) {
		t.Helper()
		root := t.TempDir()
		path := root + string(filepathSeparator()) + "data.txt"
		if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
		return root, path
	}

	t.Run("lstat before read fails", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if call == 4 {
					return nil, boom
				}
				return os.Lstat(p)
			})
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("before info not regular", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if call == 4 {
					return dirInfo("data.txt"), nil
				}
				return os.Lstat(p)
			})
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, ErrFileNotRegular) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("open keeps failing", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			h.openStable = func(string) (stableFile, error) { return nil, boom }
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("stat on open file fails", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			h.openStable = func(string) (stableFile, error) {
				return &fakeStableFile{statErr: boom, closeErr: nil}, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("file identity changes", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			h.openStable = func(string) (stableFile, error) {
				return &fakeStableFile{info: regularInfo("other", 5)}, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); err == nil || !strings.Contains(err.Error(), "changed") {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("open file grows before stat", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			original := h.openStable
			calls := 0
			h.openStable = func(p string) (stableFile, error) {
				f, err := original(p)
				if err != nil {
					return nil, err
				}
				calls++
				if calls == 1 {
					extra, openErr := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
					if openErr != nil {
						_ = f.Close()
						return nil, openErr
					}
					_, writeErr := extra.Write([]byte(" more data"))
					_ = extra.Close()
					if writeErr != nil {
						_ = f.Close()
						return nil, writeErr
					}
				}
				return f, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 7); !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("read fails", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			h.openStable = func(p string) (stableFile, error) {
				real, err := os.Open(p)
				if err != nil {
					return nil, err
				}
				info, err := real.Stat()
				if err != nil {
					_ = real.Close()
					return nil, err
				}
				return &fakeStableFile{file: real, info: info, readErr: boom}, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("close fails", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			h.openStable = func(p string) (stableFile, error) {
				real, err := os.Open(p)
				if err != nil {
					return nil, err
				}
				info, err := real.Stat()
				if err != nil {
					_ = real.Close()
					return nil, err
				}
				return &fakeStableFile{file: real, info: info, closeErr: boom}, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, boom) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("read exceeds limit", func(t *testing.T) {
		root := t.TempDir()
		path := root + string(filepathSeparator()) + "tiny.txt"
		if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			h.openStable = func(p string) (stableFile, error) {
				real, err := os.Open(p)
				if err != nil {
					return nil, err
				}
				info, err := real.Stat()
				if err != nil {
					_ = real.Close()
					return nil, err
				}
				return &fakeStableFile{file: real, info: info, data: []byte("toolong")}, nil
			}
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 3); !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("lstat after read fails once then retries", func(t *testing.T) {
		root, path := newStableSetup(t)
		errored := false
		withFS(t, func(h *fsHooks) {
			flag := false
			original := h.openStable
			h.openStable = func(p string) (stableFile, error) {
				if !errored {
					flag = true
				}
				return original(p)
			}
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if flag {
					flag = false
					errored = true
					return nil, boom
				}
				return os.Lstat(p)
			})
		})
		data, _, err := ReadFileStableWithinRoot(root, path, 100)
		if err != nil || string(data) != "hello" || !errored {
			t.Fatalf("ReadFileStableWithinRoot = %q %v errored=%v", data, err, errored)
		}
	})
	t.Run("after info not regular", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			flag := false
			original := h.openStable
			h.openStable = func(p string) (stableFile, error) {
				flag = true
				return original(p)
			}
			countPath(t, path, func(call int, p string) (os.FileInfo, error) {
				if flag {
					return dirInfo("data.txt"), nil
				}
				return os.Lstat(p)
			})
		})
		if _, _, err := ReadFileStableWithinRoot(root, path, 100); !errors.Is(err, ErrFileNotRegular) {
			t.Fatalf("ReadFileStableWithinRoot = %v", err)
		}
	})
	t.Run("file changes during read retries", func(t *testing.T) {
		root, path := newStableSetup(t)
		withFS(t, func(h *fsHooks) {
			original := h.openStable
			calls := 0
			h.openStable = func(p string) (stableFile, error) {
				calls++
				if calls == 1 {
					extra, openErr := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
					if openErr != nil {
						return nil, openErr
					}
					_, writeErr := extra.Write([]byte("!"))
					_ = extra.Close()
					if writeErr != nil {
						return nil, writeErr
					}
				}
				return original(p)
			}
		})
		data, _, err := ReadFileStableWithinRoot(root, path, 100)
		if err != nil || string(data) != "hello!" {
			t.Fatalf("ReadFileStableWithinRoot = %q %v", data, err)
		}
	})
}

type fakeStableFile struct {
	file     *os.File
	info     os.FileInfo
	statErr  error
	readErr  error
	closeErr error
	data     []byte
}

func (f *fakeStableFile) Read(p []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	if f.data != nil {
		return copy(p, f.data), nil
	}
	if f.file == nil {
		return 0, errors.New("no file")
	}
	return f.file.Read(p)
}

func (f *fakeStableFile) Stat() (os.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	if f.info != nil {
		return f.info, nil
	}
	if f.file == nil {
		return nil, errors.New("no file")
	}
	return f.file.Stat()
}

func (f *fakeStableFile) Close() error {
	if f.file != nil {
		_ = f.file.Close()
	}
	return f.closeErr
}
