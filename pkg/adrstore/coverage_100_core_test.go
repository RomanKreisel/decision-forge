package adrstore

import (
	"errors"
	"fmt"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

func withCovHooks(t *testing.T, mutate func(h *adrHooks)) {
	t.Helper()
	orig := adrOps
	adrOps = defaultADRHooks()
	mutate(&adrOps)
	t.Cleanup(func() { adrOps = orig })
}

type covFakeRepo struct {
	err error
}

func (f covFakeRepo) All() ([]*adrdom.ADR, error)                        { return nil, f.err }
func (f covFakeRepo) GetByUUID(string) (*adrdom.ADR, adrdom.ETag, error) { return nil, "", f.err }
func (f covFakeRepo) Create(a *adrdom.ADR) (*adrdom.ADR, error)          { return a, f.err }
func (f covFakeRepo) Update(string, *adrdom.ADR, adrdom.ETag) (*adrdom.ADR, adrdom.ETag, error) {
	return nil, "", f.err
}
func (f covFakeRepo) Delete(string, adrdom.ETag) error { return f.err }

type covFakeLookupAdapter struct{}

func (covFakeLookupAdapter) Canonicalize(body string, _ adrdom.ReferenceLookup) string { return body }
func (covFakeLookupAdapter) Relativize(body string, _ adrdom.ReferenceLookup) string   { return body }

type covYAMLEncoder struct {
	encodeErr error
	closeErr  error
}

func (e *covYAMLEncoder) SetIndent(int)    {}
func (e *covYAMLEncoder) Encode(any) error { return e.encodeErr }
func (e *covYAMLEncoder) Close() error     { return e.closeErr }

func TestCoverage100IdentityErrorsAndDuplicates(t *testing.T) {
	dupID := &adrdom.ErrDuplicateIdentity{Kind: "uuid", Value: "id", Paths: []string{"b", "a"}}
	if got := dupID.Error(); !strings.Contains(got, "duplicate ADR id") || !strings.Contains(got, "a, b") {
		t.Fatalf("duplicate uuid error = %q", got)
	}
	dupTitle := &adrdom.ErrDuplicateIdentity{Kind: "title", Value: "Title", Paths: []string{"x"}}
	if got := dupTitle.Error(); !strings.Contains(got, "duplicate ADR title") {
		t.Fatalf("duplicate title error = %q", got)
	}
	amb := &adrdom.ErrAmbiguousID{UUID: "u", Paths: []string{"b", "a"}}
	if got := amb.Error(); !strings.Contains(got, "ambiguous") || !strings.Contains(got, "a, b") {
		t.Fatalf("ambiguous error = %q", got)
	}
	under := errors.New("boom")
	partial := &adrdom.PartialRenameError{UUID: "u", NewFilename: "new.md", Err: under}
	if got := partial.Error(); !strings.Contains(got, "renamed to new.md") || !strings.Contains(got, "boom") {
		t.Fatalf("partial rename error = %q", got)
	}
	if !errors.Is(partial, under) {
		t.Fatal("PartialRenameError Unwrap did not expose cause")
	}
	if got := (&adrdom.ErrIdentityDamaged{}).Error(); !strings.Contains(got, "repair it before writing") {
		t.Fatalf("empty identity damaged error = %q", got)
	}
	conflicts := &adrdom.ErrIdentityDamaged{Conflicts: []adrdom.IdentityConflict{{Path: "a.md", Message: "bad"}, {Path: "b.md", Message: "worse"}}}
	if got := conflicts.Error(); !strings.Contains(got, "a.md: bad") || !strings.Contains(got, "b.md: worse") {
		t.Fatalf("identity damaged error = %q", got)
	}

	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"
	// Same filename with the same id triggers both filenameConvention and
	// duplicateId conflicts on one path, exercising the code tie-break sort.
	tieEntries := []*FSAdr{
		{ADR: *coverageADR(id1, "Title One", "Body"), Path: filepath.Join("root", "bad.md")},
		{ADR: *coverageADR(id1, "Title Two", "Body"), Path: filepath.Join("root", "bad.md")},
	}
	err := EnsureWritableCorpus(tieEntries)
	var damaged *adrdom.ErrIdentityDamaged
	if !errors.As(err, &damaged) || len(damaged.Conflicts) < 2 {
		t.Fatalf("EnsureWritableCorpus(tie) = %v", err)
	}
	// Different conflicting paths exercise the path comparison in the sort.
	mixedPaths := []*FSAdr{
		{ADR: *coverageADR(id1, "Title One", "Body"), Path: filepath.Join("root", "z.md")},
		{ADR: *coverageADR(id1, "Title Two", "Body"), Path: filepath.Join("root", "a.md")},
	}
	if err := EnsureWritableCorpus(mixedPaths); !errors.As(err, &damaged) {
		t.Fatalf("EnsureWritableCorpus(mixed paths) = %v", err)
	}

	sameTitle := []*FSAdr{
		{ADR: *coverageADR(id1, "Same Title", "Body"), Path: filepath.Join("root", "same-title_"+id1+".md")},
		{ADR: *coverageADR(id2, "Same Title", "Body"), Path: filepath.Join("root", "same-title_"+id2+".md")},
	}
	if err := EnsureWritableCorpus(sameTitle); !errors.As(err, &damaged) {
		t.Fatalf("EnsureWritableCorpus(same title) = %v", err)
	}
	foundTitle := false
	for _, c := range damaged.Conflicts {
		if c.Code == "duplicateTitle" {
			foundTitle = true
		}
	}
	if !foundTitle {
		t.Fatalf("same-title conflicts = %+v", damaged.Conflicts)
	}
}

func TestCoverage100ChangeSetAndRepositoryErrorTypes(t *testing.T) {
	if got := adrdom.InvalidChangeSet("bad %s", "thing").Error(); got != "invalid change set: bad thing" {
		t.Fatalf("invalidChangeSet = %q", got)
	}
	under := errors.New("write failed")
	partial := &adrdom.PartialApplyError{Applied: []string{"a.md"}, Pending: []string{"b.md"}, Err: under}
	if got := partial.Error(); !strings.Contains(got, "apply wrote a.md") || !strings.Contains(got, "left b.md pending") {
		t.Fatalf("PartialApplyError = %q", got)
	}
	if !errors.Is(partial, under) {
		t.Fatal("PartialApplyError Unwrap did not expose cause")
	}

	repo := NewFSAdrRepository(t.TempDir(), nil, WithBodyLinkAdapter(nil))
	if _, ok := repo.bodyLinkAdapter.(interface {
		Canonicalize(string, adrdom.ReferenceLookup) string
	}); !ok {
		t.Fatal("default adapter missing")
	}
	adapter := covFakeLookupAdapter{}
	repo = NewFSAdrRepository(t.TempDir(), WithBodyLinkAdapter(adapter))
	if _, ok := repo.bodyLinkAdapter.(covFakeLookupAdapter); !ok {
		t.Fatalf("adapter not injected: %T", repo.bodyLinkAdapter)
	}
	// A nil adapter must leave a previously injected adapter in place.
	WithBodyLinkAdapter(nil)(repo)
	if _, ok := repo.bodyLinkAdapter.(covFakeLookupAdapter); !ok {
		t.Fatalf("nil adapter replaced injected adapter: %T", repo.bodyLinkAdapter)
	}
}

func TestCoverage100LockingFallback(t *testing.T) {
	withCovHooks(t, func(h *adrHooks) {
		h.resolveRoot = func(string) (string, error) { return "", errors.New("cannot resolve") }
	})
	lock := projectLockForDir("relative-adr-dir")
	if lock == nil {
		t.Fatal("projectLockForDir returned nil")
	}
}

func covMappingNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "id"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
	}}
}

func TestCoverage100PreserveHelpersAndErrors(t *testing.T) {
	if cloneYAMLNode(nil) != nil {
		t.Fatal("cloneYAMLNode(nil) != nil")
	}
	if _, err := adrdom.FrontmatterMapping(nil); err == nil {
		t.Fatal("adrdom.FrontmatterMapping(nil) succeeded")
	}
	if node, err := adrdom.FrontmatterMapping(&yaml.Node{Kind: yaml.DocumentNode}); err != nil || node.Kind != yaml.MappingNode {
		t.Fatalf("adrdom.FrontmatterMapping(empty doc) = %+v, %v", node, err)
	}
	if node, err := adrdom.FrontmatterMapping(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}); err != nil || node.Kind != yaml.MappingNode {
		t.Fatalf("adrdom.FrontmatterMapping(null) = %+v, %v", node, err)
	}
	if _, err := adrdom.FrontmatterMapping(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}); err == nil {
		t.Fatal("adrdom.FrontmatterMapping(scalar) succeeded")
	}

	mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if err := setNodeValue(mapping, "new-key", "value"); err != nil {
		t.Fatalf("setNodeValue(append) = %v", err)
	}
	if !hasNodeKey(mapping, "new-key") {
		t.Fatal("setNodeValue did not append key")
	}
	t.Run("set-node-value-encode-error", func(t *testing.T) {
		withCovHooks(t, func(h *adrHooks) {
			h.encodeFrontmatterValue = func(string, *yaml.Node, any) error { return errors.New("encode failed") }
		})
		if err := setNodeValue(mapping, "key", "value"); err == nil || !strings.Contains(err.Error(), "encode failed") {
			t.Fatalf("setNodeValue encode error = %v", err)
		}
	})

	// Non-mapping raw frontmatter is refused as a lossy write.
	badRaw := &adrdom.ADR{Title: "T"}
	badRaw.SetShape(adrdom.DocumentShape{Frontmatter: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}, EOL: "\n"})
	if _, err := Marshal(badRaw); !errors.Is(err, adrdom.ErrLossyWrite) {
		t.Fatalf("Marshal(non-mapping) = %v, want ErrLossyWrite", err)
	}

	keys := []string{"id", "status", "date", "supersededBy", "decision-makers", "notes", "labels"}
	for _, key := range keys {
		t.Run("encode-"+key, func(t *testing.T) {
			withCovHooks(t, func(h *adrHooks) {
				h.encodeFrontmatterValue = func(k string, _ *yaml.Node, _ any) error {
					if k == key {
						return errors.New("encode failed")
					}
					return nil
				}
			})
			a := coverageADR("11111111-1111-4111-8111-111111111111", "Title", "Body")
			a.Frontmatter.SupersededBy = "target_22222222-2222-4222-8222-222222222222.md"
			a.Frontmatter.Notes = "notes"
			a.Frontmatter.Labels = []string{"label"}
			a.SetShape(adrdom.DocumentShape{Frontmatter: covMappingNode(), EOL: "\n"})
			if _, err := Marshal(a); !errors.Is(err, adrdom.ErrLossyWrite) {
				t.Fatalf("Marshal with %s encode error = %v", key, err)
			}
		})
	}

	// Encoder Encode/Close failures in both preserving and canonical paths.
	for _, preserving := range []bool{false, true} {
		for _, closeErr := range []bool{false, true} {
			t.Run(fmt.Sprintf("encoder-preserving=%v-close=%v", preserving, closeErr), func(t *testing.T) {
				withCovHooks(t, func(h *adrHooks) {
					h.newYAMLEncoder = func(io.Writer) yamlEncoder {
						if closeErr {
							return &covYAMLEncoder{closeErr: errors.New("close failed")}
						}
						return &covYAMLEncoder{encodeErr: errors.New("encode failed")}
					}
				})
				a := coverageADR("11111111-1111-4111-8111-111111111111", "Title", "Body")
				if preserving {
					a.SetShape(adrdom.DocumentShape{Frontmatter: covMappingNode(), EOL: "\n"})
				}
				if _, err := Marshal(a); err == nil {
					t.Fatal("Marshal succeeded with failing encoder")
				}
			})
		}
	}

}

func TestCoverage100DiagnosticsHelpers(t *testing.T) {
	if d := readErrorDiagnostic("p", fmt.Errorf("wrap: %w", fsutil.ErrUnsafePath)); d.Kind != adrdom.DiagnosticSymlink {
		t.Fatalf("unsafe path diagnostic = %+v", d)
	}
	if d := readErrorDiagnostic("p", os.ErrNotExist); d.Kind != adrdom.DiagnosticUnstable || !strings.Contains(d.Message, "disappeared") {
		t.Fatalf("not-exist diagnostic = %+v", d)
	}
	if d := readErrorDiagnostic("p", errors.New("boom")); d.Kind != adrdom.DiagnosticUnstable || d.Message != "boom" {
		t.Fatalf("generic diagnostic = %+v", d)
	}

	dir := t.TempDir()
	validPath := filepath.Join(dir, "valid.md")
	if err := os.WriteFile(validPath, []byte("---\nid: x\n---\n# Title\n\nBody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if parsed, d := parseFileStable(validPath); d != nil || parsed == nil || parsed.Frontmatter.ID != "x" {
		t.Fatalf("parseFileStable(valid) = %+v, %+v", parsed, d)
	}
	badPath := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(badPath, []byte("not an adr"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, d := parseFileStable(badPath); d == nil || d.Kind != adrdom.DiagnosticUnparseable {
		t.Fatalf("parseFileStable(bad) = %+v", d)
	}
	if _, d := parseFileStable(filepath.Join(dir, "missing.md")); d == nil || d.Kind != adrdom.DiagnosticUnstable {
		t.Fatalf("parseFileStable(missing) = %+v", d)
	}

	missingDir := filepath.Join(t.TempDir(), "missing")
	repo := NewFSAdrRepository(missingDir)
	if _, err := repo.All(); err == nil {
		t.Fatal("All on missing directory succeeded")
	}

	repo = NewFSAdrRepository(t.TempDir())
	repo.addDiagnostic(adrdom.Diagnostic{Path: "a.md", Kind: adrdom.DiagnosticUnparseable, Message: "first"})
	repo.addDiagnostic(adrdom.Diagnostic{Path: "a.md", Kind: adrdom.DiagnosticUnparseable, Message: "duplicate"})
	repo.addDiagnostic(adrdom.Diagnostic{Path: "b.md", Kind: adrdom.DiagnosticSubdirectory})
	got := repo.Diagnostics()
	if len(got) != 2 || got[0].Message != "first" || got[1].Path != "b.md" {
		t.Fatalf("Diagnostics = %+v", got)
	}
}

func TestCoverage100EmbeddingSidecarCleanup(t *testing.T) {
	dir := t.TempDir()
	adrPath := filepath.Join(dir, "decision.md")
	sidecarDir := filepath.Join(dir, embeddingSidecarDir)
	if err := os.MkdirAll(sidecarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	regular := filepath.Join(sidecarDir, "decision.md.embedding.one.json")
	if err := os.WriteFile(regular, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dir, "decision.md.embedding.legacy.json")
	if err := os.WriteFile(legacy, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirSidecar := filepath.Join(sidecarDir, "decision.md.embedding.dir.json")
	if err := os.Mkdir(dirSidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemoveEmbeddingCacheSidecars(adrPath); err != nil {
		t.Fatalf("RemoveEmbeddingCacheSidecars = %v", err)
	}
	for _, removed := range []string{regular, legacy} {
		if _, err := os.Stat(removed); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists, err=%v", removed, err)
		}
	}

	stuck := filepath.Join(sidecarDir, "decision.md.embedding.stuck.json")
	if err := os.WriteFile(stuck, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	withCovHooks(t, func(h *adrHooks) {
		h.removeWithinRoot = func(string, string) error { return errors.New("busy") }
	})
	if err := RemoveEmbeddingCacheSidecars(adrPath); err != nil {
		t.Fatalf("RemoveEmbeddingCacheSidecars(busy) = %v", err)
	}
	if _, err := os.Stat(stuck); err != nil {
		t.Fatalf("stuck sidecar removed despite error: %v", err)
	}
}
