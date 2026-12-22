package adr

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func (f covFakeRepo) All() ([]*ADR, error)                          { return nil, f.err }
func (f covFakeRepo) GetByUUID(string) (*ADR, ETag, error)          { return nil, "", f.err }
func (f covFakeRepo) Create(a *ADR) (*ADR, error)                   { return a, f.err }
func (f covFakeRepo) Update(string, *ADR, ETag) (*ADR, ETag, error) { return nil, "", f.err }
func (f covFakeRepo) Delete(string, ETag) error                     { return f.err }

type covFakeLookupAdapter struct{}

func (covFakeLookupAdapter) Canonicalize(body string, _ ReferenceLookup) string { return body }
func (covFakeLookupAdapter) Relativize(body string, _ ReferenceLookup) string   { return body }

type covYAMLEncoder struct {
	encodeErr error
	closeErr  error
}

func (e *covYAMLEncoder) SetIndent(int)    {}
func (e *covYAMLEncoder) Encode(any) error { return e.encodeErr }
func (e *covYAMLEncoder) Close() error     { return e.closeErr }

func TestCoverage100ParseBytesEdgeErrors(t *testing.T) {
	if _, err := ParseBytes([]byte("---")); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Fatalf("ParseBytes(---) error = %v", err)
	}
	if _, err := ParseBytes([]byte("not frontmatter")); err == nil || !strings.Contains(err.Error(), "opening delimiter") {
		t.Fatalf("ParseBytes(no delimiter) error = %v", err)
	}
	// Syntax error comes from YAML parsing.
	if _, err := ParseBytes([]byte("---\nid: [unclosed\n---\n# Title\n")); err == nil || !strings.Contains(err.Error(), "parse frontmatter") {
		t.Fatalf("ParseBytes(bad yaml) error = %v", err)
	}
	// Type mismatch comes from decoding the parsed node into Frontmatter.
	if _, err := ParseBytes([]byte("---\ndecision-makers: not-a-list\n---\n# Title\n")); err == nil || !strings.Contains(err.Error(), "parse frontmatter") {
		t.Fatalf("ParseBytes(type mismatch) error = %v", err)
	}
	a, err := ParseBytes([]byte("---\nid: x\n---\n# Title\n\nBody\n"))
	if err != nil || a.Frontmatter.ID != "x" || a.Title != "Title" {
		t.Fatalf("ParseBytes(valid) = %+v, %v", a, err)
	}
}

func TestCoverage100IdentityErrorsAndDuplicates(t *testing.T) {
	dupID := &ErrDuplicateIdentity{Kind: "uuid", Value: "id", Paths: []string{"b", "a"}}
	if got := dupID.Error(); !strings.Contains(got, "duplicate ADR id") || !strings.Contains(got, "a, b") {
		t.Fatalf("duplicate uuid error = %q", got)
	}
	dupTitle := &ErrDuplicateIdentity{Kind: "title", Value: "Title", Paths: []string{"x"}}
	if got := dupTitle.Error(); !strings.Contains(got, "duplicate ADR title") {
		t.Fatalf("duplicate title error = %q", got)
	}
	amb := &ErrAmbiguousID{UUID: "u", Paths: []string{"b", "a"}}
	if got := amb.Error(); !strings.Contains(got, "ambiguous") || !strings.Contains(got, "a, b") {
		t.Fatalf("ambiguous error = %q", got)
	}
	under := errors.New("boom")
	partial := &PartialRenameError{UUID: "u", NewFilename: "new.md", Err: under}
	if got := partial.Error(); !strings.Contains(got, "renamed to new.md") || !strings.Contains(got, "boom") {
		t.Fatalf("partial rename error = %q", got)
	}
	if !errors.Is(partial, under) {
		t.Fatal("PartialRenameError Unwrap did not expose cause")
	}
	if got := (&ErrIdentityDamaged{}).Error(); !strings.Contains(got, "repair it before writing") {
		t.Fatalf("empty identity damaged error = %q", got)
	}
	conflicts := &ErrIdentityDamaged{Conflicts: []IdentityConflict{{Path: "a.md", Message: "bad"}, {Path: "b.md", Message: "worse"}}}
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
	var damaged *ErrIdentityDamaged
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

func TestCoverage100CorpusWrappersAndErrors(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "Wrapper Decision", "## Context\n\nBody.\n")
	corpus := &Corpus{
		adrs:       []*ADR{a},
		byUUID:     map[string]*ADR{id: a},
		byLower:    map[string]*ADR{strings.ToLower(id): a},
		byFilename: map[string]bool{},
		shortIDs:   map[string]string{id: "1"},
	}
	inv := AttachmentInventory{Owners: map[string]map[string]bool{}}
	if got := corpus.LintAll(); len(got) != 0 {
		t.Fatalf("LintAll = %+v", got)
	}
	if got := corpus.LintAllWithAttachments(inv); len(got) != 0 {
		t.Fatalf("LintAllWithAttachments = %+v", got)
	}
	if got := corpus.LintAllConfigured(nil); len(got) != 0 {
		t.Fatalf("LintAllConfigured = %+v", got)
	}
	if got := corpus.LintAllWithAttachmentsConfigured(inv, nil); len(got) != 0 {
		t.Fatalf("LintAllWithAttachmentsConfigured = %+v", got)
	}
	if got := corpus.LintOne(id); len(got) != 0 {
		t.Fatalf("LintOne = %+v", got)
	}
	if got := corpus.LintOneWithAttachments(id, inv); len(got) != 0 {
		t.Fatalf("LintOneWithAttachments = %+v", got)
	}
	if got := corpus.LintOneConfigured(id, nil); len(got) != 0 {
		t.Fatalf("LintOneConfigured = %+v", got)
	}
	if got := corpus.LintOneWithAttachmentsConfigured(id, inv, nil); len(got) != 0 {
		t.Fatalf("LintOneWithAttachmentsConfigured = %+v", got)
	}

	missingDir := filepath.Join(t.TempDir(), "missing")
	if _, err := NewCorpus(NewFSAdrRepository(missingDir)); err == nil || !strings.Contains(err.Error(), "load ADRs") {
		t.Fatalf("NewCorpus(FS error) = %v", err)
	}
	if _, err := NewCorpus(covFakeRepo{err: errors.New("boom")}); err == nil || !strings.Contains(err.Error(), "load ADRs") {
		t.Fatalf("NewCorpus(plain repo error) = %v", err)
	}

	prefixes := shortestUniquePrefixes([]string{"abc", "abc"})
	if prefixes["abc"] != "abc" {
		t.Fatalf("shortestUniquePrefixes duplicate = %v", prefixes)
	}
}

func TestCoverage100ListKeywordValidateAndTemplate(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"
	a := coverageADR(id1, "Beta", "body")
	b := coverageADR(id2, "Alpha", "body")
	a.Frontmatter.Date = "2026-01-01"
	b.Frontmatter.Date = "2026-01-01"
	summaries := Summarize([]*ADR{a, b})
	if summaries[0].Title != "Alpha" || summaries[1].Title != "Beta" {
		t.Fatalf("Summarize tie order = %+v", summaries)
	}
	if got := ShortestUniquePrefix("abc", []string{"abc", "abc"}); got != "abc" {
		t.Fatalf("ShortestUniquePrefix duplicate target = %q", got)
	}

	if got := KeywordSearch([]*ADR{a}, "   "); got != nil {
		t.Fatalf("KeywordSearch blank = %+v", got)
	}
	mk := func(id, title, date, body string) *ADR {
		x := coverageADR(id, title, body)
		x.Frontmatter.Date = date
		return x
	}
	// Same non-title matches with different dates and then same date exercise
	// the full sort comparator.
	m1 := mk("11111111-1111-4111-8111-111111111111", "Z", "2026-01-03", "needle")
	m2 := mk("22222222-2222-4222-8222-222222222222", "A", "2026-01-01", "needle")
	m3 := mk("33333333-3333-4333-8333-333333333333", "Ab", "2026-01-01", "needle")
	got := KeywordSearch([]*ADR{m1, m2, m3}, "needle")
	if len(got) != 3 || got[0].Entry.Frontmatter.Date != "2026-01-03" || got[1].Entry.Title != "A" {
		t.Fatalf("KeywordSearch sort = %+v", got)
	}
	notesADR := mk("44444444-4444-4444-8444-444444444444", "Notes", "2026-01-01", "body")
	notesADR.Frontmatter.Notes = "first\nfind needle here"
	if got := KeywordSearch([]*ADR{notesADR}, "needle"); len(got) != 1 || got[0].Location != "notes:2" {
		t.Fatalf("KeywordSearch notes = %+v", got)
	}
	long := strings.Repeat("x", 210) + " needle"
	longADR := mk("55555555-5555-4555-8555-555555555555", "Long", "2026-01-01", long)
	if got := KeywordSearch([]*ADR{longADR}, "needle"); len(got) != 1 || !strings.HasSuffix(got[0].Snippet, "…") {
		t.Fatalf("KeywordSearch long snippet = %+v", got)
	}
	if itoa(0) != "0" {
		t.Fatalf("itoa(0) = %q", itoa(0))
	}

	// Validation branches: invalid/future date, missing/placeholder email,
	// placeholder/invalid stance.
	badDate := coverageADR(id1, "Bad Date", "body")
	badDate.Frontmatter.Date = "2026/01/01"
	if f := Validate(badDate); !hasCode(f, "invalidDateFormat") {
		t.Fatalf("invalid date findings = %+v", f)
	}
	future := coverageADR(id1, "Future", "body")
	future.Frontmatter.Date = time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	if f := Validate(future); !hasCode(f, "dateFuture") {
		t.Fatalf("future date findings = %+v", f)
	}
	roles := coverageADR(id1, "Roles", "body")
	roles.Frontmatter.DecisionMakers = []RoleMember{{Name: "Ada", Email: ""}}
	roles.Frontmatter.Consulted = []RoleMember{{Name: "Bob", Email: "<email>"}}
	roles.Frontmatter.Informed = []RoleMember{{Name: "Cy", Email: "cy@example.com"}}
	if f := Validate(roles); !hasCode(f, "roleMemberEmailRequired") || !hasCode(f, "roleMemberEmailPlaceholder") {
		t.Fatalf("role email findings = %+v", f)
	}
	stances := coverageADR(id1, "Stances", "body")
	stances.Frontmatter.DecisionMakers = []RoleMember{
		{Name: "Ada", Email: "ada@example.com", Stance: "<stance>"},
		{Name: "Bob", Email: "bob@example.com", Stance: "maybe"},
	}
	if f := Validate(stances); !hasCode(f, "roleStancePlaceholder") || !hasCode(f, "roleStanceInvalid") {
		t.Fatalf("stance findings = %+v", f)
	}
	if isCanonicalUUIDv4("not-a-uuid") || isCanonicalUUIDv4("12345678-1234-1234-1234-123456789012") {
		t.Fatal("isCanonicalUUIDv4 accepted invalid/non-v4 id")
	}

	// Template linting: missing id and date placeholders.
	template := []byte("---\nstatus: proposed\ndecision-makers:\n  - name: <Full Name>\n    email: <email>\n---\n# <concise statement of what was decided>\n\n" + TemplateIDPlaceholder + "\n" + TemplateTitlePlaceholder + "\n" + TemplateDatePlaceholder + "\n")
	findings := LintTemplate(template)
	if !hasCode(findings, "idRequired") || !hasCode(findings, "dateRequired") {
		t.Fatalf("LintTemplate missing fields = %+v", findings)
	}
}

func TestCoverage100LintWrappersAndSort(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "Lint Wrapper", "## Context\n\nBody\n\n~~~\n# Not a title\n~~~\n")
	if got := stripCodeFences("a\n~~~\n# fake\n~~~\nb"); strings.Contains(got, "fake") {
		t.Fatalf("stripCodeFences tilde = %q", got)
	}
	labeled := coverageADR("22222222-2222-4222-8222-222222222222", "Labeled", "Body")
	labeled.Frontmatter.Labels = []string{"bad"}
	inv := AttachmentInventory{Owners: map[string]map[string]bool{}}
	if got := LintAllWithAttachmentsConfigured([]*ADR{labeled}, inv, []string{"good"}); len(got) == 0 {
		t.Fatal("LintAllWithAttachmentsConfigured returned no findings")
	}
	if got := LintOneWithAttachmentsConfigured([]*ADR{labeled}, labeled.Frontmatter.ID, inv, []string{"good"}); len(got) == 0 {
		t.Fatal("LintOneWithAttachmentsConfigured returned no findings")
	}
	if got := LintOne([]*ADR{a}, "99999999-9999-4999-8999-999999999999"); got != nil {
		t.Fatalf("LintOne missing = %+v", got)
	}
	if got := lintKnownLabels(a, []string{"good"}); got != nil {
		t.Fatalf("lintKnownLabels no labels = %+v", got)
	}

	// Unreferenced attachment owned by a UUID not present in the corpus yields
	// a synthetic finding.
	orphan := AttachmentInventory{Owners: map[string]map[string]bool{
		"99999999-9999-4999-8999-999999999999": {"orphan.png": true},
	}}
	res := LintAllWithAttachments([]*ADR{a}, orphan)
	foundSynthetic := false
	for _, af := range res {
		if af.Index == -1 && strings.HasPrefix(af.Path, "attachments/") {
			foundSynthetic = true
		}
	}
	if !foundSynthetic {
		t.Fatalf("LintAllWithAttachments synthetic = %+v", res)
	}

	corpus := &Corpus{adrs: []*ADR{a}, byFilename: map[string]bool{}}
	clean := coverageADR("33333333-3333-4333-8333-333333333333", "Clean", "Body")
	unknownLabel := coverageADR("44444444-4444-4444-8444-444444444444", "Unknown Label", "Body")
	unknownLabel.Frontmatter.Labels = []string{"other"}
	_ = LintOneInFlightWithAttachments(corpus, clean, true, inv)
	if got := LintOneInFlightConfigured(corpus, unknownLabel, false, []string{"allowed"}); !hasCode(got, "unknownLabel") {
		t.Fatalf("LintOneInFlightConfigured = %+v", got)
	}
	_ = LintOneInFlightWithAttachmentsConfigured(corpus, clean, false, inv, []string{"allowed"})
	if got := LintInFlightConfigured(corpus, unknownLabel, false, nil, []string{"allowed"}); !hasCode(got, "unknownLabel") {
		t.Fatalf("LintInFlightConfigured = %+v", got)
	}

	sortFindings([]Finding{{Line: 0, Code: "z"}, {Line: 2, Code: "a"}, {Line: 0, Code: "a"}, {Line: 1, Code: "b"}})
	sortFindings([]Finding{{Line: 0, Code: "zero"}, {Line: 1, Code: "one"}})
	sortFindings([]Finding{{Line: 1, Code: "one"}, {Line: 0, Code: "zero"}})
}

func TestCoverage100AttachmentsRefsAndReferenceHelpers(t *testing.T) {
	WalkBodyAttachmentRefs("body", nil)
	WalkBodyAttachments("body", nil)
	body := "[a](attachments/11111111-1111-4111-8111-111111111111/pic.png) [b](adr://attachment/22222222-2222-4222-8222-222222222222/doc.pdf)"
	var names []string
	WalkBodyAttachments(body, func(name string) { names = append(names, name) })
	if len(names) != 2 || names[0] != "doc.pdf" || names[1] != "pic.png" {
		t.Fatalf("WalkBodyAttachments = %v", names)
	}
	if ref, ok := ParseAttachmentRef("adr://attachment/11111111-1111-4111-8111-111111111111/pic.png"); !ok || ref.Name != "pic.png" {
		t.Fatalf("ParseAttachmentRef = %+v, %v", ref, ok)
	}
	if name, ok := AttachmentFilename("attachments/11111111-1111-4111-8111-111111111111/pic.png"); !ok || name != "pic.png" {
		t.Fatalf("AttachmentFilename = %q, %v", name, ok)
	}
	if _, ok := AttachmentFilename("not-an-attachment"); ok {
		t.Fatal("AttachmentFilename accepted invalid destination")
	}

	lookup := SlugLookup{}
	lookup.Add(nil)
	lookup.Add(&ADR{})
	const id = "11111111-1111-4111-8111-111111111111"
	lookup.Add(coverageADR(id, "Slug Name", "Body"))
	if !lookup.ResolveFilename("slug-name_" + id + ".md") {
		t.Fatal("ResolveFilename did not find known file")
	}
	if lookup.ResolveFilename("other.md") {
		t.Fatal("ResolveFilename matched unknown file")
	}
}

func TestCoverage100ReferenceGraphSelfAndMissing(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "Self", "[self](adr://"+id+"/self.md)\n[missing](missing.md)")
	g := BuildReferenceGraph([]*ADR{a}, nil)
	if len(g.Out[id]) != 0 {
		t.Fatalf("self edge was added: %+v", g.Out[id])
	}
	if len(g.Unresolved) != 1 || g.Unresolved[0].Destination != "missing.md" {
		t.Fatalf("unresolved = %+v", g.Unresolved)
	}
	if id, anchor, ok := resolveGraphDestination("missing.md", map[string]bool{}, map[string]string{}); ok || id != "" || anchor != "" {
		t.Fatalf("resolveGraphDestination fallback = %q %q %v", id, anchor, ok)
	}
}

func TestCoverage100ChangeSetAndRepositoryErrorTypes(t *testing.T) {
	if got := invalidChangeSet("bad %s", "thing").Error(); got != "invalid change set: bad thing" {
		t.Fatalf("invalidChangeSet = %q", got)
	}
	under := errors.New("write failed")
	partial := &PartialApplyError{Applied: []string{"a.md"}, Pending: []string{"b.md"}, Err: under}
	if got := partial.Error(); !strings.Contains(got, "apply wrote a.md") || !strings.Contains(got, "left b.md pending") {
		t.Fatalf("PartialApplyError = %q", got)
	}
	if !errors.Is(partial, under) {
		t.Fatal("PartialApplyError Unwrap did not expose cause")
	}

	repo := NewFSAdrRepository(t.TempDir(), nil, WithBodyLinkAdapter(nil))
	if _, ok := repo.bodyLinkAdapter.(interface {
		Canonicalize(string, ReferenceLookup) string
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
	if _, err := marshalingMapping(nil); err == nil {
		t.Fatal("marshalingMapping(nil) succeeded")
	}
	if node, err := marshalingMapping(&yaml.Node{Kind: yaml.DocumentNode}); err != nil || node.Kind != yaml.MappingNode {
		t.Fatalf("marshalingMapping(empty doc) = %+v, %v", node, err)
	}
	if node, err := marshalingMapping(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}); err != nil || node.Kind != yaml.MappingNode {
		t.Fatalf("marshalingMapping(null) = %+v, %v", node, err)
	}
	if _, err := marshalingMapping(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}); err == nil {
		t.Fatal("marshalingMapping(scalar) succeeded")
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
	badRaw := &ADR{Title: "T", raw: &rawDocument{frontmatter: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}}}
	if _, err := Marshal(badRaw); !errors.Is(err, ErrLossyWrite) {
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
			a.raw = &rawDocument{frontmatter: covMappingNode(), eol: "\n"}
			if _, err := Marshal(a); !errors.Is(err, ErrLossyWrite) {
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
					a.raw = &rawDocument{frontmatter: covMappingNode(), eol: "\n"}
				}
				if _, err := Marshal(a); err == nil {
					t.Fatal("Marshal succeeded with failing encoder")
				}
			})
		}
	}

	if got := (&ADR{}).unknownFrontmatterKeys(); got != nil {
		t.Fatalf("unknownFrontmatterKeys(raw nil) = %v", got)
	}
	badKeys := &ADR{raw: &rawDocument{frontmatter: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}}}
	if got := badKeys.unknownFrontmatterKeys(); got != nil {
		t.Fatalf("unknownFrontmatterKeys(non-mapping) = %v", got)
	}
}

func TestCoverage100DiagnosticsHelpers(t *testing.T) {
	if d := readErrorDiagnostic("p", fmt.Errorf("wrap: %w", fsutil.ErrUnsafePath)); d.Kind != DiagnosticSymlink {
		t.Fatalf("unsafe path diagnostic = %+v", d)
	}
	if d := readErrorDiagnostic("p", os.ErrNotExist); d.Kind != DiagnosticUnstable || !strings.Contains(d.Message, "disappeared") {
		t.Fatalf("not-exist diagnostic = %+v", d)
	}
	if d := readErrorDiagnostic("p", errors.New("boom")); d.Kind != DiagnosticUnstable || d.Message != "boom" {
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
	if _, d := parseFileStable(badPath); d == nil || d.Kind != DiagnosticUnparseable {
		t.Fatalf("parseFileStable(bad) = %+v", d)
	}
	if _, d := parseFileStable(filepath.Join(dir, "missing.md")); d == nil || d.Kind != DiagnosticUnstable {
		t.Fatalf("parseFileStable(missing) = %+v", d)
	}

	missingDir := filepath.Join(t.TempDir(), "missing")
	repo := NewFSAdrRepository(missingDir)
	if _, err := repo.All(); err == nil {
		t.Fatal("All on missing directory succeeded")
	}

	repo = NewFSAdrRepository(t.TempDir())
	repo.addDiagnostic(Diagnostic{Path: "a.md", Kind: DiagnosticUnparseable, Message: "first"})
	repo.addDiagnostic(Diagnostic{Path: "a.md", Kind: DiagnosticUnparseable, Message: "duplicate"})
	repo.addDiagnostic(Diagnostic{Path: "b.md", Kind: DiagnosticSubdirectory})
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
