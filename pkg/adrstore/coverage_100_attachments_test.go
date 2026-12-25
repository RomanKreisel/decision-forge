package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

type covFileInfo struct {
	name string
	mode os.FileMode
}

func (i covFileInfo) Name() string       { return i.name }
func (i covFileInfo) Size() int64        { return 0 }
func (i covFileInfo) Mode() os.FileMode  { return i.mode }
func (i covFileInfo) ModTime() time.Time { return time.Time{} }
func (i covFileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i covFileInfo) Sys() any           { return nil }

func covUploadedStore(t *testing.T) (*AttachmentStore, string, *adrdom.Attachment) {
	t.Helper()
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 1024*1024)
	att, err := store.Upload(testOwner, "note.txt", []byte("one"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	return store, dir, att
}

func TestCoverage100AttachmentHelpersAndSanitize(t *testing.T) {
	store := NewAttachmentStore("root", 42)
	if !strings.HasSuffix(store.Dir(), "attachments") || store.MaxFileBytes() != 42 {
		t.Fatalf("store metadata Dir=%q Max=%d", store.Dir(), store.MaxFileBytes())
	}
	if _, _, err := sanitizeAttachmentName("!!!"); err == nil || !strings.Contains(err.Error(), "missing name") {
		t.Fatalf("sanitize missing name = %v", err)
	}
	base, ext, err := sanitizeAttachmentName(strings.Repeat("A", 120) + ".PNG")
	if err != nil || len(base) != attachmentNameMaxLen || ext != ".png" {
		t.Fatalf("sanitize long = %q %q %v", base, ext, err)
	}
	base, ext, err = sanitizeAttachmentName("file.")
	if err != nil || base != "file" || ext != "" {
		t.Fatalf("sanitize trailing dot = %q %q %v", base, ext, err)
	}
	if _, _, err := sanitizeAttachmentName("file.abcdefghijklmnopq"); err == nil || !strings.Contains(err.Error(), "unsupported extension") {
		t.Fatalf("sanitize long extension = %v", err)
	}
	webp := append([]byte("RIFF"), 0, 0, 0, 0)
	webp = append(webp, []byte("WEBPdata")...)
	if contentType, inline := sniffAttachmentType(webp); contentType != "image/webp" || !inline {
		t.Fatalf("sniff webp = %q %v", contentType, inline)
	}

	dir := t.TempDir()
	if _, err := readAttachment(dir, testOwner, dir, "missing.png"); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("readAttachment missing = %v", err)
	}
	file := filepath.Join(dir, "file.png")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	withCovHooks(t, func(h *adrHooks) {
		h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
	})
	if _, err := readAttachment(dir, testOwner, dir, "file.png"); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("readAttachment read error = %v", err)
	}

	// isWithinDir absPath error paths.
	withCovHooks(t, func(h *adrHooks) {
		h.absPath = func(string) (string, error) { return "", errors.New("abs failed") }
	})
	if isWithinDir("a", "b") {
		t.Fatal("isWithinDir accepted root abs error")
	}
	withCovHooks(t, func(h *adrHooks) {
		origAbs := h.absPath
		calls := 0
		h.absPath = func(path string) (string, error) {
			calls++
			if calls == 2 {
				return "", errors.New("abs failed")
			}
			return origAbs(path)
		}
	})
	if isWithinDir("a", "b") {
		t.Fatal("isWithinDir accepted target abs error")
	}
}

func TestCoverage100AttachmentRootAndOwnerDirErrors(t *testing.T) {
	t.Run("empty adr dir", func(t *testing.T) {
		store := NewAttachmentStore("   ", 0)
		if _, err := store.Inventory(); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Inventory empty root = %v", err)
		}
	})

	t.Run("validate root error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.validateDirNotLinked = func(string) error { return errors.New("linked") }
		})
		if _, err := store.Inventory(); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Inventory validate error = %v", err)
		}
	})

	t.Run("resolve root error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.resolveDirWithinRoot = func(string, string) (string, bool, error) {
				return "", false, errors.New("resolve failed")
			}
		})
		if _, err := store.Inventory(); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Inventory resolve error = %v", err)
		}
	})

	t.Run("ensureOwnerDir ownerDir error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.ensureOwnerDir("bad-uuid"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ensureOwnerDir owner error = %v", err)
		}
	})

	t.Run("ensureOwnerDir mkdir error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.mkdirAllWithinRoot = func(string, string, os.FileMode) error { return errors.New("mkdir failed") }
		})
		if _, err := store.ensureOwnerDir(testOwner); err == nil || !strings.Contains(err.Error(), "mkdir failed") {
			t.Fatalf("ensureOwnerDir mkdir error = %v", err)
		}
	})

	t.Run("ensureOwnerDir check root after mkdir", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			origValidate := h.validateDirNotLinked
			calls := 0
			h.validateDirNotLinked = func(dir string) error {
				calls++
				if calls == 2 {
					return errors.New("root became linked")
				}
				return origValidate(dir)
			}
		})
		if _, err := store.ensureOwnerDir(testOwner); err == nil || !strings.Contains(err.Error(), "root became linked") {
			t.Fatalf("ensureOwnerDir recheck error = %v", err)
		}
	})

	t.Run("ensureOwnerDir final resolve error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			origResolve := h.resolveDirWithinRoot
			calls := 0
			h.resolveDirWithinRoot = func(root, target string) (string, bool, error) {
				calls++
				if calls == 4 {
					return "", false, errors.New("owner resolve failed")
				}
				return origResolve(root, target)
			}
		})
		if _, err := store.ensureOwnerDir(testOwner); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ensureOwnerDir final resolve error = %v", err)
		}
	})

	t.Run("ensureOwnerDir not created", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			origResolve := h.resolveDirWithinRoot
			calls := 0
			h.resolveDirWithinRoot = func(root, target string) (string, bool, error) {
				calls++
				if calls == 4 {
					return "", false, nil
				}
				return origResolve(root, target)
			}
		})
		if _, err := store.ensureOwnerDir(testOwner); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ensureOwnerDir not created = %v", err)
		}
	})

	t.Run("ownerDir invalid uuid and escape", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.ownerDir("not-a-uuid"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ownerDir invalid uuid = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.absPath = func(string) (string, error) { return "", errors.New("abs failed") }
		})
		if _, err := store.ownerDir(testOwner); err == nil || !strings.Contains(err.Error(), "escapes attachments directory") {
			t.Fatalf("ownerDir escape = %v", err)
		}
	})
}

func TestCoverage100AttachmentUploadListGetErrors(t *testing.T) {
	t.Run("upload sanitize error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.Upload(testOwner, "!!!", []byte("data")); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Upload sanitize error = %v", err)
		}
	})

	t.Run("upload ensure owner error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.mkdirAllWithinRoot = func(string, string, os.FileMode) error { return errors.New("mkdir failed") }
		})
		if _, err := store.Upload(testOwner, "a.txt", []byte("data")); err == nil || !strings.Contains(err.Error(), "mkdir failed") {
			t.Fatalf("Upload ensure error = %v", err)
		}
	})

	t.Run("upload writeUnique error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.openFileWithinRoot = func(string, string, int, os.FileMode) (*os.File, error) {
				return nil, errors.New("open failed")
			}
		})
		if _, err := store.Upload(testOwner, "a.txt", []byte("data")); err == nil || !strings.Contains(err.Error(), "open failed") {
			t.Fatalf("Upload writeUnique error = %v", err)
		}
	})

	t.Run("list owner invalid", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.List("not-a-uuid"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("List invalid owner = %v", err)
		}
	})

	t.Run("list readDir error", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) { return nil, errors.New("readdir failed") }
		})
		if _, err := store.List(testOwner); err == nil || !strings.Contains(err.Error(), "readdir failed") {
			t.Fatalf("List readDir error = %v", err)
		}
	})

	t.Run("list skips dir and readAttachment error", func(t *testing.T) {
		store, dir, _ := covUploadedStore(t)
		ownerDir := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner)
		if err := os.Mkdir(filepath.Join(ownerDir, "subdir"), 0o755); err != nil {
			t.Fatal(err)
		}
		list, err := store.List(testOwner)
		if err != nil || len(list) != 1 || list[0].Filename != "note.txt" {
			t.Fatalf("List skipping dir = %+v, %v", list, err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		list, err = store.List(testOwner)
		if err != nil || len(list) != 0 {
			t.Fatalf("List readAttachment error = %+v, %v", list, err)
		}
	})

	t.Run("get stat errors and nonregular", func(t *testing.T) {
		store, dir, _ := covUploadedStore(t)
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) {
				return nil, errors.Join(fsutil.ErrUnsafePath, errors.New("unsafe"))
			}
		})
		if _, _, err := store.Get(testOwner, "note.txt"); err == nil || !strings.Contains(err.Error(), "symlink or junction") {
			t.Fatalf("Get stat unsafe = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		if _, _, err := store.Get(testOwner, "note.txt"); err == nil || !strings.Contains(err.Error(), "stat failed") {
			t.Fatalf("Get stat error = %v", err)
		}
		adrOps = defaultADRHooks()
		folder := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner, "folder.png")
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := store.Get(testOwner, "folder.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Get nonregular = %v", err)
		}
	})

	t.Run("get read errors", func(t *testing.T) {
		store, _, _ := covUploadedStore(t)
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, os.ErrNotExist }
		})
		if _, _, err := store.Get(testOwner, "note.txt"); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
			t.Fatalf("Get read notexist = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, fsutil.ErrUnsafePath }
		})
		if _, _, err := store.Get(testOwner, "note.txt"); err == nil || !strings.Contains(err.Error(), "symlink or junction") {
			t.Fatalf("Get read unsafe = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, _, err := store.Get(testOwner, "note.txt"); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("Get read error = %v", err)
		}
	})
}

func TestCoverage100AttachmentReplaceRestoreErrors(t *testing.T) {
	t.Run("replace checked resolve limit empty", func(t *testing.T) {
		store, dir, uploaded := covUploadedStore(t)
		if _, err := store.ReplaceChecked("bad", uploaded.Filename, []byte("x"), ""); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ReplaceChecked resolve error = %v", err)
		}
		small := NewAttachmentStore(dir, 1)
		if _, err := small.Replace(testOwner, uploaded.Filename, []byte("big")); !errors.Is(err, adrdom.ErrAttachmentTooLarge) {
			t.Fatalf("ReplaceChecked too large = %v", err)
		}
		if _, err := store.ReplaceChecked(testOwner, uploaded.Filename, nil, ""); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("ReplaceChecked empty = %v", err)
		}
	})

	t.Run("replace checked stat generic and nonregular", func(t *testing.T) {
		store, dir, uploaded := covUploadedStore(t)
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		if _, err := store.Replace(testOwner, uploaded.Filename, []byte("x")); err == nil || !strings.Contains(err.Error(), "stat failed") {
			t.Fatalf("Replace stat error = %v", err)
		}
		adrOps = defaultADRHooks()
		folder := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner, "folder.png")
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Replace(testOwner, "folder.png", []byte("x")); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Replace nonregular = %v", err)
		}
	})

	t.Run("replace checked read and write errors", func(t *testing.T) {
		store, _, uploaded := covUploadedStore(t)
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := store.ReplaceChecked(testOwner, uploaded.Filename, []byte("x"), "hash"); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("ReplaceChecked read error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := store.Replace(testOwner, uploaded.Filename, []byte("x")); err == nil || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("ReplaceChecked write error = %v", err)
		}
	})

	t.Run("restore success", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		att, err := store.Restore(testOwner, "restored.txt", []byte("data"))
		if err != nil || att.Filename != "restored.txt" {
			t.Fatalf("Restore = %+v, %v", att, err)
		}
	})

	t.Run("restore checked resolve and read errors", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.RestoreChecked("bad", "x.txt", []byte("d"), "", false); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("RestoreChecked resolve error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := store.RestoreChecked(testOwner, "x.txt", []byte("d"), "", false); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("RestoreChecked read error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, os.ErrNotExist }
		})
		if _, err := store.RestoreChecked(testOwner, "x.txt", []byte("d"), "", true); !errors.Is(err, adrdom.ErrAttachmentConflict) {
			t.Fatalf("RestoreChecked missing existing = %v", err)
		}
	})

	t.Run("restoreLocked resolve and ensure errors", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		if _, err := store.restoreLocked("bad", "x.txt", []byte("d")); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("restoreLocked resolve error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.mkdirAllWithinRoot = func(string, string, os.FileMode) error { return errors.New("mkdir failed") }
		})
		if _, err := store.Restore(testOwner, "x.txt", []byte("d")); err == nil || !strings.Contains(err.Error(), "mkdir failed") {
			t.Fatalf("restoreLocked ensure error = %v", err)
		}
	})

	t.Run("restoreLocked nonregular stat errors and write error", func(t *testing.T) {
		store, dir, _ := covUploadedStore(t)
		ownerDir := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner)
		if err := os.Mkdir(filepath.Join(ownerDir, "folder.png"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Restore(testOwner, "folder.png", []byte("d")); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("restoreLocked nonregular = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
			h.resolveDirWithinRoot = func(root, target string) (string, bool, error) {
				if root == dir && target == ownerDir {
					return "", false, errors.New("dir resolve failed")
				}
				return fsutil.ResolveDirWithinRoot(root, target)
			}
		})
		if _, err := store.Restore(testOwner, "new.txt", []byte("d")); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("restoreLocked stat dir error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := store.Restore(testOwner, "write-fail.txt", []byte("d")); err == nil || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("restoreLocked write error = %v", err)
		}
	})
}

func TestCoverage100AttachmentRenameDeleteInventoryErrors(t *testing.T) {
	t.Run("rename errors", func(t *testing.T) {
		store, dir, uploaded := covUploadedStore(t)
		if _, err := store.Rename("bad", uploaded.Filename, "new.txt"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Rename resolve error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "stat failed") {
			t.Fatalf("Rename stat error = %v", err)
		}
		adrOps = defaultADRHooks()
		ownerDir := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner)
		if err := os.Mkdir(filepath.Join(ownerDir, "old.png"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Rename(testOwner, "old.png", "new.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Rename nonregular old = %v", err)
		}
		if _, err := store.Rename(testOwner, uploaded.Filename, "!!!"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Rename sanitize error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			origValidate := h.validateDirNotLinked
			calls := 0
			h.validateDirNotLinked = func(d string) error {
				calls++
				if calls == 2 {
					return errors.New("root failed")
				}
				return origValidate(d)
			}
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "root failed") {
			t.Fatalf("Rename ownerDir error = %v", err)
		}
	})

	t.Run("rename path escape check target stat rename read errors", func(t *testing.T) {
		store, _, uploaded := covUploadedStore(t)
		withCovHooks(t, func(h *adrHooks) {
			origAbs := h.absPath
			calls := 0
			h.absPath = func(path string) (string, error) {
				calls++
				if calls == 7 {
					return "", errors.New("abs failed")
				}
				return origAbs(path)
			}
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "path escapes owner folder") {
			t.Fatalf("Rename path escape = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.checkPathWithinRoot = func(string, string) (string, error) { return "", errors.New("check failed") }
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "check failed") {
			t.Fatalf("Rename check path error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			origStat := h.statWithinRoot
			newPath := filepath.Join(store.dir, testOwner, "new.txt")
			h.statWithinRoot = func(root, path string) (os.FileInfo, error) {
				if path == newPath {
					return nil, errors.New("target stat failed")
				}
				return origStat(root, path)
			}
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Rename target stat error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.renameWithinRoot = func(string, string, string) error { return errors.New("rename failed") }
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "rename failed") {
			t.Fatalf("Rename rename error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := store.Rename(testOwner, uploaded.Filename, "new.txt"); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("Rename read new error = %v", err)
		}
	})

	t.Run("delete errors", func(t *testing.T) {
		store, dir, uploaded := covUploadedStore(t)
		if err := store.Delete("bad", uploaded.Filename); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Delete resolve error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		if err := store.Delete(testOwner, uploaded.Filename); err == nil || !strings.Contains(err.Error(), "stat failed") {
			t.Fatalf("Delete stat error = %v", err)
		}
		adrOps = defaultADRHooks()
		ownerDir := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner)
		if err := os.Mkdir(filepath.Join(ownerDir, "folder.png"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := store.Delete(testOwner, "folder.png"); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("Delete nonregular = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if err := store.DeleteChecked(testOwner, uploaded.Filename, "hash"); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("DeleteChecked read error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.removeWithinRoot = func(string, string) error { return errors.New("remove failed") }
		})
		if err := store.Delete(testOwner, uploaded.Filename); err == nil || !strings.Contains(err.Error(), "remove failed") {
			t.Fatalf("Delete remove error = %v", err)
		}
	})

	t.Run("delete all errors", func(t *testing.T) {
		store, dir, _ := covUploadedStore(t)
		ownerDir := filepath.Join(dir, adrdom.AttachmentsDirName, testOwner)
		withCovHooks(t, func(h *adrHooks) {
			origResolve := h.resolveDirWithinRoot
			matches := 0
			h.resolveDirWithinRoot = func(root, target string) (string, bool, error) {
				if root == store.dir && target == ownerDir {
					matches++
					if matches == 2 {
						return "", false, errors.New("owner resolve failed")
					}
				}
				return origResolve(root, target)
			}
		})
		if err := store.DeleteAll(testOwner); !errors.Is(err, adrdom.ErrAttachmentInvalid) {
			t.Fatalf("DeleteAll resolve error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.removeAllWithinRoot = func(string, string) error { return errors.New("remove all failed") }
		})
		if err := store.DeleteAll(testOwner); err == nil || !strings.Contains(err.Error(), "remove all failed") {
			t.Fatalf("DeleteAll remove error = %v", err)
		}
	})

	t.Run("inventory errors and skips", func(t *testing.T) {
		fresh := NewAttachmentStore(t.TempDir(), 0)
		inv, err := fresh.Inventory()
		if err != nil || len(inv.Owners) != 0 {
			t.Fatalf("Inventory missing root = %+v, %v", inv, err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) { return nil, errors.New("readdir failed") }
		})
		if _, err := fresh.Inventory(); err == nil || !strings.Contains(err.Error(), "readdir failed") {
			t.Fatalf("Inventory readDir error = %v", err)
		}
		adrOps = defaultADRHooks()

		dir := t.TempDir()
		store := NewAttachmentStore(dir, 0)
		attDir := filepath.Join(dir, adrdom.AttachmentsDirName)
		if err := os.MkdirAll(filepath.Join(attDir, "not-a-uuid"), 0o755); err != nil {
			t.Fatal(err)
		}
		ownerDir := filepath.Join(attDir, testOwner)
		if err := os.MkdirAll(filepath.Join(ownerDir, "subdir"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ownerDir, "file.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		legacyFile := filepath.Join(attDir, "legacy.bin")
		if err := os.WriteFile(legacyFile, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		inv, err = store.Inventory()
		if err != nil || !inv.Owners[testOwner]["file.txt"] || len(inv.Legacy) != 1 {
			t.Fatalf("Inventory real = %+v, %v", inv, err)
		}

		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		inv, err = store.Inventory()
		if err != nil || len(inv.Legacy) != 0 || len(inv.Owners) != 0 {
			t.Fatalf("Inventory stat error skip = %+v, %v", inv, err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.resolveDirWithinRoot = func(root, target string) (string, bool, error) {
				if root == attDir && target == ownerDir {
					return "", false, errors.New("owner link")
				}
				return fsutil.ResolveDirWithinRoot(root, target)
			}
		})
		inv, err = store.Inventory()
		if err != nil {
			t.Fatalf("Inventory owner dir error = %v", err)
		}
		if _, ok := inv.Owners[testOwner]; ok {
			t.Fatalf("Inventory accepted rejected owner dir: %+v", inv)
		}
		withCovHooks(t, func(h *adrHooks) {
			origReadDir := h.readDirWithinRoot
			h.readDirWithinRoot = func(root, dirPath string) ([]os.DirEntry, error) {
				if dirPath != root {
					return nil, errors.New("owner readDir failed")
				}
				return origReadDir(root, dirPath)
			}
		})
		inv, err = store.Inventory()
		if err != nil {
			t.Fatalf("Inventory owner readDir error = %v", err)
		}
		if _, ok := inv.Owners[testOwner]; ok {
			t.Fatalf("Inventory included owner with failed readDir: %+v", inv)
		}
		withCovHooks(t, func(h *adrHooks) {
			origStat := h.statWithinRoot
			h.statWithinRoot = func(root, path string) (os.FileInfo, error) {
				if filepath.Base(path) == "legacy.bin" {
					return covFileInfo{name: "legacy.bin", mode: os.ModeNamedPipe}, nil
				}
				return origStat(root, path)
			}
		})
		inv, err = store.Inventory()
		if err != nil || len(inv.Legacy) != 0 {
			t.Fatalf("Inventory nonregular legacy skip = %+v, %v", inv, err)
		}
	})
}

func TestCoverage100WriteUniqueAttachmentBranches(t *testing.T) {
	t.Run("truncate on collision suffix", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "owner")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		base := strings.Repeat("a", 99)
		ext := ".txt"
		if err := os.WriteFile(filepath.Join(dir, base+ext), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		name, err := writeUniqueAttachment(root, dir, base, ext, []byte("new"))
		if err != nil {
			t.Fatalf("writeUniqueAttachment = %v", err)
		}
		if name != base+"-"+ext {
			t.Fatalf("truncated collision name = %q", name)
		}
	})

	t.Run("exhausted names", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "owner")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		base := strings.Repeat("b", attachmentNameMaxLen)
		ext := ".txt"
		if err := os.WriteFile(filepath.Join(dir, base+ext), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := writeUniqueAttachment(root, dir, base, ext, []byte("new")); err == nil || !strings.Contains(err.Error(), "unique attachment name") {
			t.Fatalf("writeUniqueAttachment exhausted = %v", err)
		}
	})

	t.Run("create write close errors", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "owner")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.openFileWithinRoot = func(string, string, int, os.FileMode) (*os.File, error) {
				return nil, errors.New("open failed")
			}
		})
		if _, err := writeUniqueAttachment(root, dir, "a", ".txt", []byte("x")); err == nil || !strings.Contains(err.Error(), "open failed") {
			t.Fatalf("writeUniqueAttachment create error = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.attachmentFileWrite = func(*os.File, []byte) (int, error) { return 0, errors.New("write failed") }
		})
		if _, err := writeUniqueAttachment(root, dir, "b", ".txt", []byte("x")); err == nil || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("writeUniqueAttachment write error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "b.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("write error did not remove partial file: %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			origClose := h.attachmentFileClose
			h.attachmentFileClose = func(f *os.File) error {
				_ = origClose(f)
				return errors.New("close failed")
			}
		})
		if _, err := writeUniqueAttachment(root, dir, "c", ".txt", []byte("x")); err == nil || !strings.Contains(err.Error(), "close failed") {
			t.Fatalf("writeUniqueAttachment close error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "c.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("close error did not remove partial file: %v", err)
		}
	})

	t.Run("resolve path escape", func(t *testing.T) {
		store := NewAttachmentStore(t.TempDir(), 0)
		withCovHooks(t, func(h *adrHooks) {
			origAbs := h.absPath
			calls := 0
			h.absPath = func(path string) (string, error) {
				calls++
				if calls == 4 {
					return "", errors.New("abs failed")
				}
				return origAbs(path)
			}
		})
		if _, err := store.resolve(testOwner, "file.txt"); err == nil || !strings.Contains(err.Error(), "path escapes owner folder") {
			t.Fatalf("resolve path escape = %v", err)
		}
	})
}
