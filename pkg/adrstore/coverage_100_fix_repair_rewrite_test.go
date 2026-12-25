package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func covWriteADRAt(t *testing.T, path string, a *adrdom.ADR) {
	t.Helper()
	content, err := Marshal(a)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func covMismatchedRepo(t *testing.T) (string, *FSAdrRepository, string) {
	t.Helper()
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "New Title", "Body")
	if _, err := repo.Create(a); err != nil {
		t.Fatal(err)
	}
	from := filepath.Join(dir, adrdom.CanonicalFilename(a))
	to := filepath.Join(dir, "stale-slug_"+id+".md")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	return dir, repo, id
}

func TestCoverage100ClassifyFix(t *testing.T) {
	cases := []struct {
		finding adrdom.Finding
		wantOK  bool
		want    string
	}{
		{adrdom.Finding{Code: "filenameTitleMismatch"}, true, adrdom.FixRenameTitle},
		{adrdom.Finding{Code: "bodyLinkNotRelative"}, true, adrdom.FixBodyLink},
		{adrdom.Finding{Code: "bodyLinkUsesHttpAdrUrl"}, true, adrdom.FixBodyLink},
		{adrdom.Finding{Code: "referenceSlugStale", Field: "supersededBy"}, true, adrdom.FixSupersededBy},
		{adrdom.Finding{Code: "referenceSlugStale", Field: "body"}, true, adrdom.FixBodyLink},
		{adrdom.Finding{Code: "referenceTargetNotFound", Field: "supersededBy"}, true, adrdom.FixSupersededBy},
		{adrdom.Finding{Code: "referenceTargetNotFound", Field: "body"}, true, adrdom.FixBodyLink},
		{adrdom.Finding{Code: "somethingElse"}, false, ""},
	}
	for _, tc := range cases {
		ok, kind := adrdom.ClassifyFix(0, tc.finding)
		if ok != tc.wantOK || kind != tc.want {
			t.Errorf("ClassifyFix(%+v) = %v, %q; want %v, %q", tc.finding, ok, kind, tc.wantOK, tc.want)
		}
	}
}

func TestCoverage100FixCorpusBranches(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"

	t.Run("scope skips mismatched entry", func(t *testing.T) {
		_, repo, _ := covMismatchedRepo(t)
		report, err := repo.FixCorpus(adrdom.FixOptions{UUIDs: []string{id2}})
		if err != nil {
			t.Fatalf("FixCorpus scoped = %v", err)
		}
		if len(report.Renamed) != 0 {
			t.Fatalf("scoped FixCorpus renamed %+v", report.Renamed)
		}
	})

	t.Run("load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil {
			t.Fatal("FixCorpus load error succeeded")
		}
	})

	t.Run("read before rename error", func(t *testing.T) {
		_, repo, _ := covMismatchedRepo(t)
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil || !strings.Contains(err.Error(), "before rename") {
			t.Fatalf("FixCorpus read error = %v", err)
		}
	})

	t.Run("rename error", func(t *testing.T) {
		_, repo, _ := covMismatchedRepo(t)
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil {
			t.Fatal("FixCorpus rename error succeeded")
		}
	})

	t.Run("rewrite all load error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(r *FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				calls++
				if calls == 1 {
					return r.LoadWithDiagnostics()
				}
				return nil, nil, errors.New("rewrite load failed")
			}
		})
		if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil || !strings.Contains(err.Error(), "rewrite load failed") {
			t.Fatalf("FixCorpus rewrite load error = %v", err)
		}
	})

	t.Run("remaining findings load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(r *FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				calls++
				if calls <= 2 {
					return r.LoadWithDiagnostics()
				}
				return nil, nil, errors.New("remaining load failed")
			}
		})
		if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil || !strings.Contains(err.Error(), "remaining load failed") {
			t.Fatalf("FixCorpus remaining load error = %v", err)
		}
	})
}

func TestCoverage100FixCorpusNotifyAndRewriteBranches(t *testing.T) {
	t.Run("notify success and load error and read error", func(t *testing.T) {
		_, repo, id, _, _, _ := covSingleADR(t)
		var events []ContentWrite
		repo.SetContentWriteObserver(func(event ContentWrite) { events = append(events, event) })
		repo.notifyAllContentWrites()
		if len(events) != 1 || events[0].UUID != id {
			t.Fatalf("notify events = %+v", events)
		}

		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		repo.notifyAllContentWrites()
	})
	t.Run("notify read error", func(t *testing.T) {
		_, repo, _, _, _, _ := covSingleADR(t)
		events := 0
		repo.SetContentWriteObserver(func(ContentWrite) { events++ })
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		repo.notifyAllContentWrites()
		if events != 0 {
			t.Fatalf("notify emitted %d events despite read failure", events)
		}
	})

	t.Run("rewrite README skip", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		entry := &FSAdr{ADR: *coverageADR("11111111-1111-4111-8111-111111111111", "Readme", "Body"), Path: filepath.Join(dir, "README.md")}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		if rewritten, err := repo.rewriteAllReferences(); err != nil || len(rewritten) != 0 {
			t.Fatalf("rewriteAllReferences README = %v, %v", rewritten, err)
		}
	})

	t.Run("rewrite read error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		entry := &FSAdr{ADR: *coverageADR("11111111-1111-4111-8111-111111111111", "X", "Body"), Path: filepath.Join(dir, "x_11111111-1111-4111-8111-111111111111.md")}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := repo.rewriteAllReferences(); err == nil || !strings.Contains(err.Error(), "for reference repair") {
			t.Fatalf("rewriteAllReferences read error = %v", err)
		}
	})

	t.Run("rewrite parse error skip", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		entry := &FSAdr{ADR: *coverageADR("11111111-1111-4111-8111-111111111111", "X", "Body"), Path: filepath.Join(dir, "x_11111111-1111-4111-8111-111111111111.md")}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return []byte("not an ADR"), nil }
		})
		if rewritten, err := repo.rewriteAllReferences(); err != nil || len(rewritten) != 0 {
			t.Fatalf("rewriteAllReferences parse skip = %v, %v", rewritten, err)
		}
	})

	t.Run("rewrite link and superseded branches", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		const id1 = "11111111-1111-4111-8111-111111111111"
		const id2 = "22222222-2222-4222-8222-222222222222"
		target := coverageADR(id2, "Target Decision", "Body")
		if _, err := repo.Create(target); err != nil {
			t.Fatal(err)
		}
		source := coverageADR(id1, "Source Decision", strings.Join([]string{
			"[att](adr://attachment/" + id1 + "/pic.png)",
			"[bad](adr://not-valid/x.md)",
			"[unknown](adr://99999999-9999-4999-8999-999999999999/x.md)",
			"[stale](old-target_" + id2 + ".md)",
		}, "\n"))
		source.Frontmatter.SupersededBy = "old-target_" + id2 + ".md"
		sourcePath := filepath.Join(dir, "source-decision_"+id1+".md")
		covWriteADRAt(t, sourcePath, source)

		rewritten, err := repo.rewriteAllReferences()
		if err != nil {
			t.Fatalf("rewriteAllReferences = %v", err)
		}
		if len(rewritten) != 1 || rewritten[0] != filepath.Base(sourcePath) {
			t.Fatalf("rewritten = %v", rewritten)
		}
		parsed, err := parseFile(sourcePath)
		if err != nil {
			t.Fatal(err)
		}
		targetName := "target-decision_" + id2 + ".md"
		if parsed.Frontmatter.SupersededBy != targetName {
			t.Fatalf("supersededBy not repaired: %q", parsed.Frontmatter.SupersededBy)
		}
		if !strings.Contains(parsed.Body, "["+"stale"+"]("+targetName+")") {
			t.Fatalf("stale body link not repaired: %s", parsed.Body)
		}
	})

	prepareRewrite := func(t *testing.T) (string, *FSAdrRepository, string) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		const id1 = "11111111-1111-4111-8111-111111111111"
		const id2 = "22222222-2222-4222-8222-222222222222"
		if _, err := repo.Create(coverageADR(id2, "Target Decision", "Body")); err != nil {
			t.Fatal(err)
		}
		source := coverageADR(id1, "Source Decision", "See [x](old_"+id2+".md)")
		path := filepath.Join(dir, "source-decision_"+id1+".md")
		covWriteADRAt(t, path, source)
		return dir, repo, path
	}

	t.Run("rewrite marshal error", func(t *testing.T) {
		_, repo, _ := prepareRewrite(t)
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := repo.rewriteAllReferences(); err == nil || !strings.Contains(err.Error(), "marshal repaired") {
			t.Fatalf("rewriteAllReferences marshal error = %v", err)
		}
	})

	t.Run("rewrite write error", func(t *testing.T) {
		_, repo, _ := prepareRewrite(t)
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := repo.rewriteAllReferences(); err == nil || !strings.Contains(err.Error(), "write repaired") {
			t.Fatalf("rewriteAllReferences write error = %v", err)
		}
	})

	t.Run("remaining findings adds filename consistency", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		const id = "11111111-1111-4111-8111-111111111111"
		a := coverageADR(id, "Actual Title", "See [missing](missing.md)")
		path := filepath.Join(dir, "stale-slug_"+id+".md")
		covWriteADRAt(t, path, a)
		remaining, err := repo.remainingFindings()
		if err != nil {
			t.Fatalf("remainingFindings = %v", err)
		}
		found := false
		for _, r := range remaining {
			if r.Code == "filenameTitleMismatch" {
				found = true
			}
		}
		if !found {
			t.Fatalf("remaining findings missing filenameTitleMismatch: %+v", remaining)
		}
	})
}

func TestCoverage100RepairBrokenReferencesBranches(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"

	t.Run("load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.RepairBrokenReferences(); err == nil {
			t.Fatal("RepairBrokenReferences load error succeeded")
		}
	})

	t.Run("read error", func(t *testing.T) {
		_, repo, _, _, _, _ := covSingleADR(t)
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return nil, errors.New("read failed") }
		})
		if _, err := repo.RepairBrokenReferences(); err == nil || !strings.Contains(err.Error(), "for reference repair") {
			t.Fatalf("RepairBrokenReferences read error = %v", err)
		}
	})

	t.Run("parse error skip", func(t *testing.T) {
		_, repo, _, _, _, _ := covSingleADR(t)
		withCovHooks(t, func(h *adrHooks) {
			h.readFileWithinRoot = func(string, string) ([]byte, error) { return []byte("not an ADR"), nil }
		})
		repaired, err := repo.RepairBrokenReferences()
		if err != nil || repaired != 0 {
			t.Fatalf("RepairBrokenReferences parse skip = %d, %v", repaired, err)
		}
	})

	t.Run("supersededBy repair", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		if _, err := repo.Create(coverageADR(id2, "Target Decision", "Body")); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Create(coverageADR(id1, "Source Decision", "Body")); err != nil {
			t.Fatal(err)
		}
		sourcePath := filepath.Join(dir, "source-decision_"+id1+".md")
		updated := coverageADR(id1, "Source Decision", "Body")
		updated.Frontmatter.SupersededBy = "old-target_" + id2 + ".md"
		covWriteADRAt(t, sourcePath, updated)
		repaired, err := repo.RepairBrokenReferences()
		if err != nil || repaired < 1 {
			t.Fatalf("RepairBrokenReferences superseded = %d, %v", repaired, err)
		}
		parsed, err := parseFile(sourcePath)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Frontmatter.SupersededBy != "target-decision_"+id2+".md" {
			t.Fatalf("supersededBy = %q", parsed.Frontmatter.SupersededBy)
		}
	})

	prepareRepair := func(t *testing.T) (string, *FSAdrRepository) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		if _, err := repo.Create(coverageADR(id2, "Target Decision", "Body")); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Create(coverageADR(id1, "Source Decision", "Body")); err != nil {
			t.Fatal(err)
		}
		sourcePath := filepath.Join(dir, "source-decision_"+id1+".md")
		updated := coverageADR(id1, "Source Decision", "Body")
		updated.Frontmatter.SupersededBy = "old-target_" + id2 + ".md"
		covWriteADRAt(t, sourcePath, updated)
		return dir, repo
	}

	t.Run("marshal error", func(t *testing.T) {
		_, repo := prepareRepair(t)
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := repo.RepairBrokenReferences(); err == nil || !strings.Contains(err.Error(), "marshal repaired") {
			t.Fatalf("RepairBrokenReferences marshal error = %v", err)
		}
	})

	t.Run("write error", func(t *testing.T) {
		_, repo := prepareRepair(t)
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := repo.RepairBrokenReferences(); err == nil || !strings.Contains(err.Error(), "write repaired") {
			t.Fatalf("RepairBrokenReferences write error = %v", err)
		}
	})

	if _, ok := repairTarget("missing.md", map[string]bool{}, map[string]string{}); ok {
		t.Fatal("repairTarget accepted a non-UUID filename")
	}
	if got := uuidFromFilename("no-separator.md"); got != "" {
		t.Fatalf("uuidFromFilename(no separator) = %q", got)
	}
	if got := uuidFromFilename("slug_.md"); got != "" {
		t.Fatalf("uuidFromFilename(empty id) = %q", got)
	}
	if got := uuidFromFilename("slug_not-a-uuid.md"); got != "" {
		t.Fatalf("uuidFromFilename(invalid uuid) = %q", got)
	}
}

type covDirEntry struct {
	name string
	dir  bool
	mode os.FileMode
}

func (e covDirEntry) Name() string               { return e.name }
func (e covDirEntry) IsDir() bool                { return e.dir }
func (e covDirEntry) Type() os.FileMode          { return e.mode }
func (e covDirEntry) Info() (os.FileInfo, error) { return nil, nil }

func TestCoverage100RewriteReferencesBranches(t *testing.T) {
	const renamedID = "11111111-1111-4111-8111-111111111111"
	const otherID = "22222222-2222-4222-8222-222222222222"

	t.Run("validate dir error", func(t *testing.T) {
		withCovHooks(t, func(h *adrHooks) {
			h.validateDirNotLinked = func(string) error { return errors.New("linked") }
		})
		if _, err := rewriteReferences(t.TempDir(), renamedID, "old.md", "new.md", nil); err == nil || !strings.Contains(err.Error(), "read org dir") {
			t.Fatalf("rewriteReferences validate error = %v", err)
		}
	})

	t.Run("read dir error", func(t *testing.T) {
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) { return nil, errors.New("read dir failed") }
		})
		if _, err := rewriteReferences(t.TempDir(), renamedID, "old.md", "new.md", nil); err == nil || !strings.Contains(err.Error(), "read org dir") {
			t.Fatalf("rewriteReferences readDir error = %v", err)
		}
	})

	t.Run("symlink entry reported", func(t *testing.T) {
		var got []adrdom.Diagnostic
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) {
				return []os.DirEntry{covDirEntry{name: "link.md", mode: os.ModeSymlink}}, nil
			}
		})
		if _, err := rewriteReferences(t.TempDir(), renamedID, "old.md", "new.md", func(d adrdom.Diagnostic) { got = append(got, d) }); err != nil {
			t.Fatalf("rewriteReferences symlink = %v", err)
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, "symlink") {
			t.Fatalf("symlink diagnostics = %+v", got)
		}
	})

	t.Run("read entry error reported", func(t *testing.T) {
		var got []adrdom.Diagnostic
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) {
				return []os.DirEntry{covDirEntry{name: "bad.md"}}, nil
			}
			h.readFileStableWithinRoot = func(string, string, int64) ([]byte, os.FileInfo, error) {
				return nil, nil, errors.New("read file failed")
			}
		})
		if _, err := rewriteReferences(t.TempDir(), renamedID, "old.md", "new.md", func(d adrdom.Diagnostic) { got = append(got, d) }); err != nil {
			t.Fatalf("rewriteReferences read entry = %v", err)
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, "read referenced file") {
			t.Fatalf("read diagnostics = %+v", got)
		}
	})

	t.Run("parse entry error reported", func(t *testing.T) {
		var got []adrdom.Diagnostic
		withCovHooks(t, func(h *adrHooks) {
			h.readDirWithinRoot = func(string, string) ([]os.DirEntry, error) {
				return []os.DirEntry{covDirEntry{name: "bad.md"}}, nil
			}
			h.readFileStableWithinRoot = func(string, string, int64) ([]byte, os.FileInfo, error) {
				return []byte("not an ADR"), nil, nil
			}
		})
		if _, err := rewriteReferences(t.TempDir(), renamedID, "old.md", "new.md", func(d adrdom.Diagnostic) { got = append(got, d) }); err != nil {
			t.Fatalf("rewriteReferences parse entry = %v", err)
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, "parse referenced file") {
			t.Fatalf("parse diagnostics = %+v", got)
		}
	})

	prepareReferencingFile := func(t *testing.T) (string, string, string, string) {
		dir := t.TempDir()
		oldName := "old_" + renamedID + ".md"
		newName := "new_" + renamedID + ".md"
		a := coverageADR(otherID, "Other Decision", "See [x]("+oldName+")")
		path := filepath.Join(dir, "other_"+otherID+".md")
		covWriteADRAt(t, path, a)
		return dir, path, oldName, newName
	}

	t.Run("marshal error", func(t *testing.T) {
		dir, _, oldName, newName := prepareReferencingFile(t)
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := rewriteReferences(dir, renamedID, oldName, newName, nil); err == nil || !strings.Contains(err.Error(), "marshal updated") {
			t.Fatalf("rewriteReferences marshal error = %v", err)
		}
	})

	t.Run("check unchanged conflict", func(t *testing.T) {
		dir, path, oldName, newName := prepareReferencingFile(t)
		withCovHooks(t, func(h *adrHooks) {
			origRead := h.readFileStableWithinRoot
			h.readFileStableWithinRoot = func(root, target string, maxBytes int64) ([]byte, os.FileInfo, error) {
				data, info, err := origRead(root, target, maxBytes)
				if err == nil && target == path {
					_ = os.WriteFile(target, append(data, []byte("\nchanged")...), 0o644)
				}
				return data, info, err
			}
		})
		if _, err := rewriteReferences(dir, renamedID, oldName, newName, nil); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("rewriteReferences conflict = %v", err)
		}
	})

	t.Run("write error", func(t *testing.T) {
		dir, _, oldName, newName := prepareReferencingFile(t)
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := rewriteReferences(dir, renamedID, oldName, newName, nil); err == nil || !strings.Contains(err.Error(), "write updated") {
			t.Fatalf("rewriteReferences write error = %v", err)
		}
	})

	reportReferenceProblem(nil, "p", "ignored")
	var got []adrdom.Diagnostic
	reportReferenceProblem(func(d adrdom.Diagnostic) { got = append(got, d) }, "p", "message")
	if len(got) != 1 || got[0].Message != "message" {
		t.Fatalf("reportReferenceProblem = %+v", got)
	}
}
