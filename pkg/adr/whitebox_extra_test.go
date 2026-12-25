package adr

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func coverageADR(id, title, body string) *ADR {
	return &ADR{
		Frontmatter: Frontmatter{
			ID:     id,
			Status: "accepted",
			Date:   "2026-01-01",
			DecisionMakers: []RoleMember{
				{Name: "Ada Example", Email: "ada@example.com"},
			},
		},
		Title: title,
		Body:  body,
	}
}

type covFakeRepo struct{ err error }

func (f covFakeRepo) All() ([]*ADR, error)                          { return nil, f.err }
func (f covFakeRepo) GetByUUID(string) (*ADR, ETag, error)          { return nil, "", f.err }
func (f covFakeRepo) Create(a *ADR) (*ADR, error)                   { return a, f.err }
func (f covFakeRepo) Update(string, *ADR, ETag) (*ADR, ETag, error) { return nil, "", f.err }
func (f covFakeRepo) Delete(string, ETag) error                     { return f.err }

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
	if IsCanonicalUUIDv4("not-a-uuid") || IsCanonicalUUIDv4("12345678-1234-1234-1234-123456789012") {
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

func TestReferenceGraphDestinationHelpers(t *testing.T) {
	for _, tc := range []struct {
		destination string
		want        bool
	}{
		{"adr://" + "11111111-1111-4111-8111-111111111111" + "/x.md", true},
		{"file.md", true},
		{"", false},
		{"#fragment", false},
		{"https://example.com/x.md", false},
		{"http://example.com/x.md", false},
		{"mailto:a@b.example", false},
		{"//example.com/x.md", false},
		{"adr://attachment/11111111-1111-4111-8111-111111111111/x.png", false},
	} {
		if got := isADRDestination(tc.destination); got != tc.want {
			t.Errorf("isADRDestination(%q) = %v, want %v", tc.destination, got, tc.want)
		}
	}
	ids := map[string]bool{"11111111-1111-4111-8111-111111111111": true}
	files := map[string]string{"saved.md": "11111111-1111-4111-8111-111111111111"}
	if target, anchor, ok := resolveGraphDestination("<adr://11111111-1111-4111-8111-111111111111/slug.md?x=1#part>", ids, files); !ok || target != "11111111-1111-4111-8111-111111111111" || anchor != "part" {
		t.Errorf("resolve adr ref = %q %q %v", target, anchor, ok)
	}
	if target, _, ok := resolveGraphDestination("saved.md#frag", ids, files); !ok || target != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("resolve filename = %q %v", target, ok)
	}
	if _, _, ok := resolveGraphDestination("https://example.com/a.md", ids, files); ok {
		t.Fatal("external URL resolved as ADR")
	}
	if _, _, ok := resolveGraphDestination("", ids, files); ok {
		t.Fatal("empty destination resolved as ADR")
	}
}

func TestCoverage100UnknownFrontmatterKeys(t *testing.T) {
	if got := (&ADR{}).unknownFrontmatterKeys(); got != nil {
		t.Fatalf("unknownFrontmatterKeys(raw nil) = %v", got)
	}
	badKeys := &ADR{}
	badKeys.SetShape(DocumentShape{Frontmatter: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}, EOL: "\n"})
	if got := badKeys.unknownFrontmatterKeys(); got != nil {
		t.Fatalf("unknownFrontmatterKeys(non-mapping) = %v", got)
	}
}
