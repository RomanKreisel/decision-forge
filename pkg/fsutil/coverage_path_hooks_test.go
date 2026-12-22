package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsWithinDirAbsAndRelErrors(t *testing.T) {
	boom := errors.New("boom")
	t.Run("root abs", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if IsWithinDir("root", "target") {
			t.Fatal("IsWithinDir = true on root abs error")
		}
	})
	t.Run("target abs", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			calls := 0
			h.abs = func(p string) (string, error) {
				calls++
				if calls == 2 {
					return "", boom
				}
				return p, nil
			}
		})
		if IsWithinDir("root", "target") {
			t.Fatal("IsWithinDir = true on target abs error")
		}
	})
	t.Run("rel error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.rel = func(string, string) (string, error) { return "", boom }
		})
		if IsWithinDir("root", "target") {
			t.Fatal("IsWithinDir = true on rel error")
		}
	})
}

func TestResolveRootDirErrorPaths(t *testing.T) {
	boom := errors.New("boom")
	t.Run("lstat error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.lstat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if _, _, err := resolveRootDir("root"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("resolveRootDir = %v", err)
		}
	})
	t.Run("stat error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.lstat = func(string) (os.FileInfo, error) { return symlinkInfo("root"), nil }
			h.stat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if _, _, err := resolveRootDir("root"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("resolveRootDir = %v", err)
		}
	})
	t.Run("not a directory", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.lstat = func(string) (os.FileInfo, error) { return regularInfo("root", 0), nil }
			h.stat = func(string) (os.FileInfo, error) { return regularInfo("root", 0), nil }
		})
		if _, _, err := resolveRootDir("root"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("resolveRootDir = %v", err)
		}
	})
	t.Run("resolution error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.lstat = func(string) (os.FileInfo, error) { return dirInfo("root"), nil }
			h.stat = func(string) (os.FileInfo, error) { return dirInfo("root"), nil }
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, _, err := resolveRootDir("root"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("resolveRootDir = %v", err)
		}
	})
}

func TestResolvePathInternalEdgeCases(t *testing.T) {
	boom := errors.New("boom")
	t.Run("too deep", func(t *testing.T) {
		if _, err := resolvePathInternal("x", true, 65); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("resolvePathInternal depth = %v", err)
		}
	})
	t.Run("abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, err := resolvePathInternal("x", true, 0); !errors.Is(err, boom) {
			t.Fatalf("resolvePathInternal abs = %v", err)
		}
	})
	t.Run("root without volume", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "/", nil }
		})
		got, err := resolvePathInternal("x", true, 0)
		if err != nil || got != string(filepath.Separator) {
			t.Fatalf("resolvePathInternal root = %q %v", got, err)
		}
	})
	t.Run("lstat error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "/x", nil }
			h.lstat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if _, err := resolvePathInternal("x", false, 0); !errors.Is(err, boom) {
			t.Fatalf("resolvePathInternal lstat = %v", err)
		}
	})
	t.Run("readlink error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "/link", nil }
			h.lstat = func(string) (os.FileInfo, error) { return symlinkInfo("link"), nil }
			h.readlink = func(string) (string, error) { return "", boom }
		})
		if _, err := resolvePathInternal("link", false, 0); !errors.Is(err, boom) {
			t.Fatalf("resolvePathInternal readlink = %v", err)
		}
	})
	t.Run("relative link target", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(p string) (string, error) { return p, nil }
			h.lstat = func(p string) (os.FileInfo, error) {
				base := filepath.Base(p)
				switch base {
				case "link":
					return symlinkInfo("link"), nil
				case "target":
					return nil, os.ErrNotExist
				default:
					return dirInfo(base), nil
				}
			}
			h.readlink = func(string) (string, error) { return "target", nil }
		})
		got, err := resolvePathInternal(filepath.Join("root", "link"), true, 0)
		if err != nil || !strings.HasSuffix(got, "target") {
			t.Fatalf("resolvePathInternal relative link = %q %v", got, err)
		}
	})
}

func TestCheckPathWithinRootHookPaths(t *testing.T) {
	boom := errors.New("boom")
	t.Run("root abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if _, err := CheckPathWithinRoot("root", "target"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("target abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			calls := 0
			h.abs = func(p string) (string, error) {
				calls++
				if calls == 2 {
					return "", boom
				}
				return filepath.Abs(p)
			}
		})
		if _, err := CheckPathWithinRoot("root", "target"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("root info error", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "file.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == root {
					return nil, boom
				}
				return original(p)
			}
		})
		if _, err := CheckPathWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("component inspect error", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "child")
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					return nil, boom
				}
				return original(p)
			}
		})
		if _, err := CheckPathWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("component symlink", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "child")
		withFS(t, func(h *fsHooks) {
			original := h.lstat
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					return symlinkInfo("child"), nil
				}
				return original(p)
			}
		})
		if _, err := CheckPathWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("target resolution error", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "file.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			original := h.abs
			calls := 0
			h.abs = func(p string) (string, error) {
				calls++
				if calls == 4 {
					return "", boom
				}
				return original(p)
			}
		})
		if _, err := CheckPathWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
	t.Run("target escapes root", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "root")
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, "file.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(base, "outside.txt")
		if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		withFS(t, func(h *fsHooks) {
			originalLstat := h.lstat
			calls := 0
			h.lstat = func(p string) (os.FileInfo, error) {
				if p == target {
					calls++
					if calls == 2 {
						return symlinkInfo("file.txt"), nil
					}
					return regularInfo("file.txt", 1), nil
				}
				return originalLstat(p)
			}
			h.readlink = func(p string) (string, error) {
				if p == target {
					return outside, nil
				}
				return os.Readlink(p)
			}
		})
		if _, err := CheckPathWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("CheckPathWithinRoot = %v", err)
		}
	})
}

func TestValidateDirAndResolveDirHookPaths(t *testing.T) {
	boom := errors.New("boom")
	t.Run("validate abs error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.abs = func(string) (string, error) { return "", boom }
		})
		if err := ValidateDirNotLinked("dir"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ValidateDirNotLinked = %v", err)
		}
	})
	t.Run("validate lstat error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.lstat = func(string) (os.FileInfo, error) { return nil, boom }
		})
		if err := ValidateDirNotLinked("dir"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ValidateDirNotLinked = %v", err)
		}
	})
	t.Run("resolve dir lstat error", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "missing")
		withFS(t, func(h *fsHooks) {
			countPath(t, target, func(call int, p string) (os.FileInfo, error) {
				if call == 1 {
					return nil, os.ErrNotExist
				}
				return nil, boom
			})
		})
		if _, _, err := ResolveDirWithinRoot(root, target); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ResolveDirWithinRoot = %v", err)
		}
	})
}
