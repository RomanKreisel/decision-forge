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

func covCopyADR(a *adrdom.ADR) *adrdom.ADR {
	cp := *a
	return &cp
}

func covReadEntry(t *testing.T, path string) *FSAdr {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := adrdom.ParseBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	return &FSAdr{ADR: *parsed, Path: path, data: data, etag: adrdom.ComputeETag(data)}
}

func covSingleADR(t *testing.T) (string, *FSAdrRepository, string, string, []byte, *FSAdr) {
	t.Helper()
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const id = "11111111-1111-4111-8111-111111111111"
	created, err := repo.Create(coverageADR(id, "Single Decision", "## Context\n\nBody.\n"))
	if err != nil {
		t.Fatal(err)
	}
	path, err := repo.FilePath(id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := covReadEntry(t, path)
	_ = created
	return dir, repo, id, path, data, entry
}

func TestCoverage100RepositoryLookupAndCreateErrors(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const otherID = "33333333-3333-4333-8333-333333333333"

	t.Run("body lookup and normalize load errors", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.bodyLookup(nil); err == nil || !strings.Contains(err.Error(), "load failed") {
			t.Fatalf("bodyLookup error = %v", err)
		}
		if err := repo.normalizeReferences(coverageADR(id, "Title", "Body")); err == nil || !strings.Contains(err.Error(), "load corpus for reference normalization") {
			t.Fatalf("normalizeReferences error = %v", err)
		}
	})

	t.Run("findByUUID load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, _, err := repo.GetByUUID(id); err == nil {
			t.Fatal("GetByUUID succeeded despite load error")
		}
	})

	t.Run("findByUUID entry nil", func(t *testing.T) {
		_, repo, id, _, _, _ := covSingleADR(t)
		withCovHooks(t, func(h *adrHooks) {
			h.entryAt = func([]*FSAdr, string) *FSAdr { return nil }
		})
		if _, _, err := repo.GetByUUID(id); !errors.Is(err, adrdom.ErrNotFound) {
			t.Fatalf("GetByUUID entry nil = %v, want ErrNotFound", err)
		}
	})

	t.Run("findByUUID cached data fallback", func(t *testing.T) {
		_, repo, id, path, data, entry := covSingleADR(t)
		entry.data = nil
		entry.etag = ""
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		_, etag, err := repo.GetByUUID(id)
		if err != nil || etag != adrdom.ComputeETag(data) || entry.data == nil {
			t.Fatalf("GetByUUID fallback = etag %q err %v data nil=%v", etag, err, entry.data == nil)
		}
		if entry.Path != path {
			t.Fatalf("unexpected entry path %q", entry.Path)
		}
	})

	t.Run("findByUUID cached read error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		parsed := coverageADR(id, "Missing Decision", "Body")
		entry := &FSAdr{ADR: *parsed, Path: filepath.Join(dir, adrdom.CanonicalFilename(parsed))}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		if _, _, err := repo.GetByUUID(id); err == nil || !strings.Contains(err.Error(), "read ADR file") {
			t.Fatalf("GetByUUID fallback read error = %v", err)
		}
	})

	if entryAt(nil, "missing") != nil {
		t.Fatal("entryAt on empty slice returned non-nil")
	}
	if got := parsedIDs(nil); got != "<none>" {
		t.Fatalf("parsedIDs(nil) = %q", got)
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "x.md")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if etag, err := computeFileETag(file); err != nil || etag != adrdom.ComputeETag([]byte("hello")) {
		t.Fatalf("computeFileETag(file) = %q, %v", etag, err)
	}
	if _, err := computeFileETag(filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("computeFileETag(missing) succeeded")
	}

	t.Run("create load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.Create(coverageADR(otherID, "New Decision", "Body")); err == nil || !strings.Contains(err.Error(), "load failed") {
			t.Fatalf("Create load error = %v", err)
		}
	})

	t.Run("create damaged corpus", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{{ADR: *coverageADR(id, "Bad", "Body"), Path: filepath.Join("root", "bad.md")}}, nil, nil
			}
		})
		if _, err := repo.Create(coverageADR(otherID, "New Decision", "Body")); !errors.As(err, new(*adrdom.ErrIdentityDamaged)) {
			t.Fatalf("Create damaged corpus = %v", err)
		}
	})

	t.Run("create marshal error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := repo.Create(coverageADR(otherID, "New Decision", "Body")); err == nil || !strings.Contains(err.Error(), "encode") {
			t.Fatalf("Create marshal error = %v", err)
		}
	})

	t.Run("create write exists", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return os.ErrExist }
		})
		if _, err := repo.Create(coverageADR(otherID, "New Decision", "Body")); !errors.Is(err, adrdom.ErrAlreadyExists) {
			t.Fatalf("Create write exists = %v, want ErrAlreadyExists", err)
		}
	})

	t.Run("create write error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("disk full") }
		})
		if _, err := repo.Create(coverageADR(otherID, "New Decision", "Body")); err == nil || !strings.Contains(err.Error(), "disk full") {
			t.Fatalf("Create write error = %v", err)
		}
	})
}

func TestCoverage100RepositoryRestoreRecreateAndPrefixErrors(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"

	t.Run("restore load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		content, err := Marshal(coverageADR(id, "Restore", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.Restore(id, content, "etag"); err == nil {
			t.Fatal("Restore load error succeeded")
		}
	})

	t.Run("restore ambiguous", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		content, err := Marshal(coverageADR(id, "Restore", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		entries := []*FSAdr{
			{ADR: *coverageADR(id, "One", "Body"), Path: filepath.Join(dir, "one_"+id+".md")},
			{ADR: *coverageADR(id, "Two", "Body"), Path: filepath.Join(dir, "two_"+id+".md")},
		}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return entries, nil, nil
			}
		})
		if _, err := repo.Restore(id, content, "etag"); !errors.As(err, new(*adrdom.ErrAmbiguousID)) {
			t.Fatalf("Restore ambiguous = %v", err)
		}
	})

	t.Run("restore replace error", func(t *testing.T) {
		_, repo, id, _, data, _ := covSingleADR(t)
		parsed, err := adrdom.ParseBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		content, err := Marshal(parsed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Restore(id, content, "wrong-etag"); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("Restore wrong etag = %v", err)
		}
	})

	t.Run("recreate load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		content, err := Marshal(coverageADR(id, "Recreate", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.Recreate(id, "unrelated.md", content); err == nil {
			t.Fatal("Recreate load error succeeded")
		}
	})

	t.Run("recreate restore path error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		content, err := Marshal(coverageADR(id, "!!!", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Recreate(id, "unrelated.md", content); err == nil {
			t.Fatal("Recreate invalid canonical filename succeeded")
		}
	})

	t.Run("recreate occupied path", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		restored := coverageADR(id, "Recreate", "Body")
		content, err := Marshal(restored)
		if err != nil {
			t.Fatal(err)
		}
		canonicalPath := filepath.Join(dir, adrdom.CanonicalFilename(restored))
		other := coverageADR(id2, "Other", "Body")
		entries := []*FSAdr{{ADR: *other, Path: canonicalPath}}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return entries, nil, nil
			}
		})
		if _, err := repo.Recreate(id, "unrelated.md", content); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("Recreate occupied path = %v", err)
		}
	})

	t.Run("recreate write exists", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		content, err := Marshal(coverageADR(id, "Recreate", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return os.ErrExist }
		})
		if _, err := repo.Recreate(id, "unrelated.md", content); !errors.Is(err, adrdom.ErrAlreadyExists) {
			t.Fatalf("Recreate write exists = %v", err)
		}
	})

	t.Run("recreate write error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		content, err := Marshal(coverageADR(id, "Recreate", "Body"))
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("disk full") }
		})
		if _, err := repo.Recreate(id, "unrelated.md", content); err == nil || !strings.Contains(err.Error(), "disk full") {
			t.Fatalf("Recreate write error = %v", err)
		}
	})

	t.Run("resolve prefix load error and filename error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		if _, err := repo.Filename(id); !errors.Is(err, adrdom.ErrNotFound) {
			t.Fatalf("Filename missing = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.ResolveByUUIDPrefix("abc"); err == nil || !strings.Contains(err.Error(), "list ADRs") {
			t.Fatalf("ResolveByUUIDPrefix load error = %v", err)
		}
	})

	t.Run("parseFile helpers", func(t *testing.T) {
		dir := t.TempDir()
		valid := filepath.Join(dir, "valid.md")
		if err := os.WriteFile(valid, []byte("---\nid: x\n---\n# Title\n\nBody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if parsed, err := parseFile(valid); err != nil || parsed.Frontmatter.ID != "x" {
			t.Fatalf("parseFile(valid) = %+v, %v", parsed, err)
		}
		if _, err := parseFileWithinRoot(dir, filepath.Join(dir, "missing.md")); err == nil || !strings.Contains(err.Error(), "read file") {
			t.Fatalf("parseFileWithinRoot(missing) = %v", err)
		}
		invalid := filepath.Join(dir, "invalid.md")
		if err := os.WriteFile(invalid, []byte("not adr"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := parseFileWithinRoot(dir, invalid); err == nil {
			t.Fatal("parseFileWithinRoot(invalid) succeeded")
		}
	})
}

func TestCoverage100RepositoryUpdateBranches(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"

	t.Run("load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		updated := coverageADR(id1, "Title", "Body")
		if _, _, err := repo.Update(id1, updated, "etag"); err == nil {
			t.Fatal("Update load error succeeded")
		}
	})

	t.Run("damaged corpus", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{{ADR: *coverageADR(id1, "Bad", "Body"), Path: filepath.Join("root", "bad.md")}}, nil, nil
			}
		})
		updated := coverageADR(id1, "Title", "Body")
		if _, _, err := repo.Update(id1, updated, "etag"); !errors.As(err, new(*adrdom.ErrIdentityDamaged)) {
			t.Fatalf("Update damaged = %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, nil
			}
		})
		updated := coverageADR(id1, "Title", "Body")
		if _, _, err := repo.Update(id1, updated, "etag"); !errors.Is(err, adrdom.ErrNotFound) {
			t.Fatalf("Update not found = %v", err)
		}
	})

	t.Run("entryAt nil", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		entry := &FSAdr{ADR: *coverageADR(id1, "Title", "Body"), Path: filepath.Join(dir, adrdom.CanonicalFilename(coverageADR(id1, "Title", "Body")))}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
			h.entryAt = func([]*FSAdr, string) *FSAdr { return nil }
		})
		updated := coverageADR(id1, "Title", "Body")
		if _, _, err := repo.Update(id1, updated, "etag"); !errors.Is(err, adrdom.ErrNotFound) {
			t.Fatalf("Update entryAt nil = %v", err)
		}
	})

	t.Run("cached data fallback success", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		entry.data = nil
		entry.etag = ""
		updated := covCopyADR(&entry.ADR)
		updated.Body = "changed through fallback"
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); err != nil {
			t.Fatalf("Update fallback = %v", err)
		}
		if entry.data == nil {
			t.Fatal("Update fallback did not populate entry.data")
		}
	})

	t.Run("cached data read error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		parsed := coverageADR(id1, "Title", "Body")
		entry := &FSAdr{ADR: *parsed, Path: filepath.Join(dir, adrdom.CanonicalFilename(parsed))}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		updated := coverageADR(id1, "Title", "Body2")
		if _, _, err := repo.Update(id1, updated, "etag"); err == nil || !strings.Contains(err.Error(), "read ADR file") {
			t.Fatalf("Update cached read error = %v", err)
		}
	})

	t.Run("empty title", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Title = "!!!"
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "empty kebab-case") {
			t.Fatalf("Update empty title = %v", err)
		}
	})

	t.Run("duplicate title", func(t *testing.T) {
		_, repo, id1, id2 := covTwoADRs(t)
		entry, etag, err := repo.GetByUUID(id1)
		if err != nil {
			t.Fatal(err)
		}
		_ = id2
		updated := covCopyADR(entry)
		updated.Title = "Existing Two"
		if _, _, err := repo.Update(id1, updated, etag); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("Update duplicate title = %v", err)
		}
	})

	t.Run("normalize references error", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Body = "See [x](adr://99999999-9999-4999-8999-999999999999/x.md)."
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); !errors.Is(err, adrdom.ErrUnresolvedBodyLink) {
			t.Fatalf("Update unresolved link = %v", err)
		}
	})

	t.Run("marshal error", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Body = "new body"
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "marshal updated") {
			t.Fatalf("Update marshal error = %v", err)
		}
	})

	t.Run("replace error", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Body = "new body"
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("Update replace error = %v", err)
		}
	})

	t.Run("post load error", func(t *testing.T) {
		_, repo, id, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Body = "post load failure"
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(r *FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				calls++
				if calls < 3 {
					return r.LoadWithDiagnostics()
				}
				return nil, nil, errors.New("post load failed")
			}
		})
		if _, _, err := repo.Update(id, updated, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "post load failed") {
			t.Fatalf("Update post load error = %v", err)
		}
	})

	t.Run("post ambiguous", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		orig := coverageADR(id1, "Original", "Body")
		if _, err := repo.Create(orig); err != nil {
			t.Fatal(err)
		}
		_, etag, err := repo.GetByUUID(id1)
		if err != nil {
			t.Fatal(err)
		}
		updated := covCopyADR(orig)
		updated.Body = "post ambiguous"
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(r *FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				calls++
				if calls < 3 {
					return r.LoadWithDiagnostics()
				}
				return []*FSAdr{
					{ADR: *coverageADR(id1, "Original", "Body"), Path: filepath.Join(dir, "a_"+id1+".md")},
					{ADR: *coverageADR(id1, "Two", "Body"), Path: filepath.Join(dir, "b_"+id1+".md")},
				}, nil, nil
			}
		})
		if _, _, err := repo.Update(id1, updated, etag); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("Update post ambiguous = %v", err)
		}
	})

	t.Run("post duplicate title", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		orig := coverageADR(id1, "Original", "Body")
		if _, err := repo.Create(orig); err != nil {
			t.Fatal(err)
		}
		_, etag, err := repo.GetByUUID(id1)
		if err != nil {
			t.Fatal(err)
		}
		updated := covCopyADR(orig)
		updated.Title = "New Title"
		updated.Body = "post duplicate"
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(r *FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				calls++
				if calls < 3 {
					return r.LoadWithDiagnostics()
				}
				return []*FSAdr{
					{ADR: *coverageADR(id1, "New Title", "Body"), Path: filepath.Join(dir, "a_"+id1+".md")},
					{ADR: *coverageADR(id2, "New Title", "Body"), Path: filepath.Join(dir, "b_"+id2+".md")},
				}, nil, nil
			}
		})
		if _, _, err := repo.Update(id1, updated, etag); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("Update post duplicate title = %v", err)
		}
	})
}

func TestCoverage100RepositoryRenameFileBranches(t *testing.T) {
	setup := func(t *testing.T) (string, *FSAdrRepository, *FSAdr, string) {
		dir, repo, _, _, data, entry := covSingleADR(t)
		updated := covCopyADR(&entry.ADR)
		updated.Title = "Renamed Title"
		entry.etag = adrdom.ComputeETag(data)
		return dir, repo, entry, adrdom.CanonicalFilename(updated)
	}

	t.Run("target equals source", func(t *testing.T) {
		_, repo, entry, _ := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), filepath.Base(entry.Path)); err == nil || !strings.Contains(err.Error(), "equals source") {
			t.Fatalf("rename same target = %v", err)
		}
	})

	t.Run("target exists", func(t *testing.T) {
		dir, repo, entry, newFilename := setup(t)
		if err := os.WriteFile(filepath.Join(dir, newFilename), []byte("existing"), 0o644); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("rename target exists = %v", err)
		}
	})

	t.Run("stat target error", func(t *testing.T) {
		_, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.statWithinRoot = func(string, string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
		})
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); err == nil || !strings.Contains(err.Error(), "stat rename target") {
			t.Fatalf("rename stat error = %v", err)
		}
	})

	t.Run("marshal error", func(t *testing.T) {
		_, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); err == nil || !strings.Contains(err.Error(), "marshal renamed") {
			t.Fatalf("rename marshal error = %v", err)
		}
	})

	t.Run("write new error", func(t *testing.T) {
		_, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); err == nil || !strings.Contains(err.Error(), "write new ADR") {
			t.Fatalf("rename write error = %v", err)
		}
	})

	t.Run("verify new failure compensates", func(t *testing.T) {
		dir, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(_ string, path string, _ []byte, _ os.FileMode) error {
				return os.WriteFile(path, []byte("not an ADR"), 0o644)
			}
		})
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); err == nil || !strings.Contains(err.Error(), "verify new ADR") {
			t.Fatalf("rename verify error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, newFilename)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("compensate did not remove new file: %v", err)
		}
	})

	t.Run("check unchanged failure compensates", func(t *testing.T) {
		dir, repo, entry, newFilename := setup(t)
		if _, err := repo.renameFile(entry, &entry.ADR, "wrong-etag", newFilename); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("rename check unchanged error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, newFilename)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("compensate did not remove new file: %v", err)
		}
	})

	t.Run("remove old error compensates", func(t *testing.T) {
		dir, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		oldPath := entry.Path
		withCovHooks(t, func(h *adrHooks) {
			origRemove := h.removeWithinRoot
			h.removeWithinRoot = func(root, path string) error {
				if path == oldPath {
					return errors.New("remove failed")
				}
				return origRemove(root, path)
			}
		})
		if _, err := repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename); err == nil || !strings.Contains(err.Error(), "remove old ADR") {
			t.Fatalf("rename remove old error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, newFilename)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("compensate did not remove new file: %v", err)
		}
		if _, err := os.Stat(oldPath); err != nil {
			t.Fatalf("old file should remain: %v", err)
		}
	})

	t.Run("rewrite references error partial rename", func(t *testing.T) {
		dir, repo, entry, newFilename := setup(t)
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.validateDirNotLinked = func(string) error { return errors.New("unsafe dir") }
		})
		_, err = repo.renameFile(entry, &entry.ADR, adrdom.ComputeETag(data), newFilename)
		var partial *adrdom.PartialRenameError
		if !errors.As(err, &partial) {
			t.Fatalf("rename rewrite error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, newFilename)); err != nil {
			t.Fatalf("new file missing after partial rename: %v", err)
		}
	})
}

func TestCoverage100RepositoryNormalizeDeleteAndChecks(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"

	t.Run("checkUnchanged helpers", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.md")
		if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := checkUnchanged(path, adrdom.ComputeETag([]byte("data"))); err != nil {
			t.Fatalf("checkUnchanged match = %v", err)
		}
		if err := checkUnchanged(path, "wrong"); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("checkUnchanged conflict = %v", err)
		}
		if err := checkUnchangedWithinRoot(dir, filepath.Join(dir, "missing.md"), "x"); err == nil || !strings.Contains(err.Error(), "read ADR file") {
			t.Fatalf("checkUnchanged missing = %v", err)
		}
	})

	t.Run("normalize read error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		if err := repo.NormalizeFile(filepath.Join(dir, "missing.md")); err == nil || !strings.Contains(err.Error(), "read ADR file for normalization") {
			t.Fatalf("NormalizeFile read error = %v", err)
		}
	})

	t.Run("normalize parse error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		if err := os.WriteFile(filepath.Join(dir, "bad.md"), []byte("not adr"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := repo.NormalizeFile(filepath.Join(dir, "bad.md")); err == nil || !strings.Contains(err.Error(), "parse ADR file for normalization") {
			t.Fatalf("NormalizeFile parse error = %v", err)
		}
	})

	t.Run("normalize references error", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		a := coverageADR(id, "Norm", "See [x](adr://99999999-9999-4999-8999-999999999999/x.md).")
		content, err := Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		name := adrdom.CanonicalFilename(a)
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := repo.NormalizeFile(filepath.Join(dir, name)); !errors.Is(err, adrdom.ErrUnresolvedBodyLink) {
			t.Fatalf("NormalizeFile unresolved = %v", err)
		}
	})

	t.Run("normalize unchanged", func(t *testing.T) {
		_, repo, _, path, _, _ := covSingleADR(t)
		if err := repo.NormalizeFile(path); err != nil {
			t.Fatalf("NormalizeFile unchanged = %v", err)
		}
	})

	prepareExternalLink := func(t *testing.T) (string, *FSAdrRepository, string) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		target := coverageADR(id2, "Target Decision", "Body")
		if _, err := repo.Create(target); err != nil {
			t.Fatal(err)
		}
		source := coverageADR(id, "Source Decision", "Body")
		if _, err := repo.Create(source); err != nil {
			t.Fatal(err)
		}
		path, err := repo.FilePath(id)
		if err != nil {
			t.Fatal(err)
		}
		external := *source
		external.Body = "See [t](adr://" + id2 + "/target-decision.md)."
		content, err := Marshal(&external)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		return path, repo, path
	}

	t.Run("normalize marshal error", func(t *testing.T) {
		name, repo, _ := prepareExternalLink(t)
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if err := repo.NormalizeFile(name); err == nil || !strings.Contains(err.Error(), "marshal normalized") {
			t.Fatalf("NormalizeFile marshal error = %v", err)
		}
	})

	t.Run("normalize write error", func(t *testing.T) {
		name, repo, _ := prepareExternalLink(t)
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		if err := repo.NormalizeFile(name); err == nil || !strings.Contains(err.Error(), "write normalized") {
			t.Fatalf("NormalizeFile write error = %v", err)
		}
	})

	t.Run("delete empty etag", func(t *testing.T) {
		_, repo, _, _, _, _ := covSingleADR(t)
		if err := repo.Delete(id, ""); !errors.Is(err, adrdom.ErrPreconditionRequired) {
			t.Fatalf("Delete empty etag = %v", err)
		}
	})

	t.Run("delete load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if err := repo.Delete(id, "etag"); err == nil {
			t.Fatal("Delete load error succeeded")
		}
	})

	t.Run("delete ambiguous", func(t *testing.T) {
		dir := t.TempDir()
		repo := NewFSAdrRepository(dir)
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{
					{ADR: *coverageADR(id, "One", "Body"), Path: filepath.Join(dir, "one_"+id+".md")},
					{ADR: *coverageADR(id, "Two", "Body"), Path: filepath.Join(dir, "two_"+id+".md")},
				}, nil, nil
			}
		})
		if err := repo.Delete(id, "etag"); !errors.As(err, new(*adrdom.ErrAmbiguousID)) {
			t.Fatalf("Delete ambiguous = %v", err)
		}
	})

	t.Run("delete first check error", func(t *testing.T) {
		_, repo, _, _, _, _ := covSingleADR(t)
		if err := repo.Delete(id, "wrong-etag"); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("Delete wrong etag = %v", err)
		}
	})

	t.Run("delete second check error", func(t *testing.T) {
		_, repo, _, _, data, _ := covSingleADR(t)
		calls := 0
		withCovHooks(t, func(h *adrHooks) {
			origRead := h.readFileWithinRoot
			h.readFileWithinRoot = func(root, path string) ([]byte, error) {
				calls++
				if calls == 2 {
					return []byte("changed between checks"), nil
				}
				return origRead(root, path)
			}
		})
		if err := repo.Delete(id, adrdom.ComputeETag(data)); !errors.As(err, new(*adrdom.ConflictError)) {
			t.Fatalf("Delete second check = %v", err)
		}
	})

	t.Run("delete remove error", func(t *testing.T) {
		_, repo, _, _, data, _ := covSingleADR(t)
		withCovHooks(t, func(h *adrHooks) {
			h.removeWithinRoot = func(string, string) error { return errors.New("remove failed") }
		})
		if err := repo.Delete(id, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "remove failed") {
			t.Fatalf("Delete remove error = %v", err)
		}
	})

	t.Run("delete attachment cleanup error", func(t *testing.T) {
		_, repo, _, _, data, _ := covSingleADR(t)
		withCovHooks(t, func(h *adrHooks) {
			h.resolveDirWithinRoot = func(string, string) (string, bool, error) { return "", false, errors.New("unsafe") }
		})
		if err := repo.Delete(id, adrdom.ComputeETag(data)); err == nil || !strings.Contains(err.Error(), "ADR deleted but attachment cleanup failed") {
			t.Fatalf("Delete cleanup error = %v", err)
		}
	})
}
