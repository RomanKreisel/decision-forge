package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func linkFileForOpsTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
}

func TestWithinRootHelpersRejectDirectoryLinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside, filepath.Join(root, "inside")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "good.txt"), []byte("good"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside", "inner.txt"), []byte("inner"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForPathTest(t, outside, filepath.Join(root, "linked"))
	linkDirectoryForPathTest(t, filepath.Join(root, "inside"), filepath.Join(root, "inside-link"))

	checks := []struct {
		name string
		fn   func() error
	}{
		{"read through outside link", func() error {
			_, err := ReadFileWithinRoot(root, filepath.Join(root, "linked", "secret.txt"))
			return err
		}},
		{"read limit through outside link", func() error {
			_, err := ReadFileLimitWithinRoot(root, filepath.Join(root, "linked", "secret.txt"), 1024)
			return err
		}},
		{"open through outside link", func() error {
			file, err := OpenWithinRoot(root, filepath.Join(root, "linked", "secret.txt"))
			if err == nil {
				_ = file.Close()
			}
			return err
		}},
		{"open create through outside link", func() error {
			file, err := OpenFileWithinRoot(root, filepath.Join(root, "linked", "new.txt"), os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				_ = file.Close()
			}
			return err
		}},
		{"atomic write through outside link", func() error {
			return WriteFileAtomicWithinRoot(root, filepath.Join(root, "linked", "atomic.txt"), []byte("x"), 0o644)
		}},
		{"exclusive write through outside link", func() error {
			return WriteFileExclusiveWithinRoot(root, filepath.Join(root, "linked", "exclusive.txt"), []byte("x"), 0o644)
		}},
		{"read dir through in-root link", func() error {
			_, err := ReadDirWithinRoot(root, filepath.Join(root, "inside-link"))
			return err
		}},
		{"read through in-root link", func() error {
			_, err := ReadFileWithinRoot(root, filepath.Join(root, "inside-link", "inner.txt"))
			return err
		}},
		{"mkdir through outside link", func() error {
			return MkdirAllWithinRoot(root, filepath.Join(root, "linked", "newdir"), 0o755)
		}},
		{"remove through outside link", func() error {
			return RemoveWithinRoot(root, filepath.Join(root, "linked", "secret.txt"))
		}},
		{"remove all linked target", func() error {
			return RemoveAllWithinRoot(root, filepath.Join(root, "linked"))
		}},
		{"stat through in-root link", func() error {
			_, err := StatWithinRoot(root, filepath.Join(root, "inside-link"))
			return err
		}},
		{"rename through outside link", func() error {
			return RenameWithinRoot(root, filepath.Join(root, "good.txt"), filepath.Join(root, "linked", "moved.txt"))
		}},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			err := check.fn()
			if !errors.Is(err, ErrUnsafePath) {
				t.Fatalf("err = %v, want ErrUnsafePath", err)
			}
		})
	}
	if data, err := os.ReadFile(filepath.Join(outside, "secret.txt")); err != nil || string(data) != "outside" {
		t.Fatalf("outside secret changed: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("create through link touched outside file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "good.txt")); err != nil {
		t.Fatalf("rename through link moved the source: %v", err)
	}
}

func TestWithinRootHelpersRejectFileLinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside.txt")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "linked.txt")
	linkFileForOpsTest(t, outside, link)

	checks := []struct {
		name string
		fn   func() error
	}{
		{"read", func() error {
			_, err := ReadFileWithinRoot(root, link)
			return err
		}},
		{"open", func() error {
			file, err := OpenWithinRoot(root, link)
			if err == nil {
				_ = file.Close()
			}
			return err
		}},
		{"write atomic", func() error {
			return WriteFileAtomicWithinRoot(root, link, []byte("replace"), 0o644)
		}},
		{"write exclusive", func() error {
			return WriteFileExclusiveWithinRoot(root, link, []byte("replace"), 0o644)
		}},
		{"stat", func() error {
			_, err := StatWithinRoot(root, link)
			return err
		}},
		{"remove", func() error {
			return RemoveWithinRoot(root, link)
		}},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if err := check.fn(); !errors.Is(err, ErrUnsafePath) {
				t.Fatalf("err = %v, want ErrUnsafePath", err)
			}
		})
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "secret" {
		t.Fatalf("outside file changed: %q %v", data, err)
	}
}

func TestMkdirAllWithinRootCreatesMissingRootChain(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	root := filepath.Join(base, "missing-parent", "missing-root")
	dir := filepath.Join(root, "project-id")
	if err := MkdirAllWithinRoot(root, dir, 0o755); err != nil {
		t.Fatalf("MkdirAllWithinRoot missing root chain: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("created dir = %v, %v", info, err)
	}
}

func TestWithinRootHelpersAllowLinkedRootAndMissingTail(t *testing.T) {
	base := t.TempDir()
	realRoot := filepath.Join(base, "real-root")
	linkRoot := filepath.Join(base, "link-root")
	if err := os.MkdirAll(realRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realRoot, "file.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForPathTest(t, realRoot, linkRoot)

	data, err := ReadFileWithinRoot(linkRoot, filepath.Join(linkRoot, "file.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("ReadFileWithinRoot linked root = %q %v", data, err)
	}
	if _, err := ReadFileWithinRoot(linkRoot, filepath.Join(linkRoot, "missing.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing read err = %v, want os.ErrNotExist", err)
	}
	if err := WriteFileAtomicWithinRoot(linkRoot, filepath.Join(linkRoot, "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomicWithinRoot linked root: %v", err)
	}
	nested := filepath.Join(linkRoot, "a", "b")
	if err := MkdirAllWithinRoot(linkRoot, nested, 0o755); err != nil {
		t.Fatalf("MkdirAllWithinRoot missing tail: %v", err)
	}
	exclusive := filepath.Join(nested, "exclusive.txt")
	if err := WriteFileExclusiveWithinRoot(linkRoot, exclusive, []byte("one"), 0o644); err != nil {
		t.Fatalf("WriteFileExclusiveWithinRoot: %v", err)
	}
	if err := WriteFileExclusiveWithinRoot(linkRoot, exclusive, []byte("two"), 0o644); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second exclusive write err = %v, want os.ErrExist", err)
	}
	entries, err := ReadDirWithinRoot(linkRoot, nested)
	if err != nil || len(entries) != 1 {
		t.Fatalf("ReadDirWithinRoot = %v %v", entries, err)
	}
	if _, err := StatWithinRoot(linkRoot, exclusive); err != nil {
		t.Fatalf("StatWithinRoot: %v", err)
	}
	if err := RenameWithinRoot(linkRoot, exclusive, filepath.Join(nested, "renamed.txt")); err != nil {
		t.Fatalf("RenameWithinRoot: %v", err)
	}
	if err := RemoveWithinRoot(linkRoot, filepath.Join(nested, "renamed.txt")); err != nil {
		t.Fatalf("RemoveWithinRoot: %v", err)
	}
	if err := RemoveWithinRoot(linkRoot, filepath.Join(nested, "missing.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing remove err = %v, want os.ErrNotExist", err)
	}
	if err := RemoveAllWithinRoot(linkRoot, filepath.Join(linkRoot, "never")); err != nil {
		t.Fatalf("RemoveAllWithinRoot missing: %v", err)
	}
}

func TestRemoveAllWithinRootNeverDescendsIntoLinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	precious := filepath.Join(outside, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForPathTest(t, outside, filepath.Join(tree, "linked"))

	if err := RemoveAllWithinRoot(root, tree); err != nil {
		t.Fatalf("RemoveAllWithinRoot: %v", err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tree still exists: %v", err)
	}
	if data, err := os.ReadFile(precious); err != nil || string(data) != "keep" {
		t.Fatalf("outside file changed: %q %v", data, err)
	}
}

func TestValidateStateRoot(t *testing.T) {
	t.Run("missing allowed", func(t *testing.T) {
		if err := ValidateStateRoot(t.TempDir()); err != nil {
			t.Fatalf("ValidateStateRoot missing state: %v", err)
		}
	})
	t.Run("real state allowed", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, StateDirName), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, StateDirName, "config.yml"), []byte("version: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := ValidateStateRoot(root); err != nil {
			t.Fatalf("ValidateStateRoot real state: %v", err)
		}
	})
	t.Run("linked state dir rejected", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		linkDirectoryForPathTest(t, outside, filepath.Join(root, StateDirName))
		if err := ValidateStateRoot(root); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("err = %v, want ErrUnsafePath", err)
		}
	})
	for _, name := range []string{"config.yml"} {
		t.Run("linked "+name+" rejected", func(t *testing.T) {
			root := t.TempDir()
			state := filepath.Join(root, StateDirName)
			if err := os.MkdirAll(state, 0o755); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			linkFileForOpsTest(t, outside, filepath.Join(state, name))
			if err := ValidateStateRoot(root); !errors.Is(err, ErrUnsafePath) {
				t.Fatalf("err = %v, want ErrUnsafePath", err)
			}
		})
	}
}
