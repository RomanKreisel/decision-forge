package demopacks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
)

// install writes one pack's ADRs into dir, exactly as the CLI seeding does.
func install(t *testing.T, pack Pack, dir string) []string {
	t.Helper()
	files, err := pack.Files()
	if err != nil {
		t.Fatalf("files: %v", err)
	}
	names := make([]string, 0, len(files))
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(dir, file.Name), file.Content, 0o644); err != nil {
			t.Fatalf("write %s: %v", file.Name, err)
		}
		names = append(names, file.Name)
	}
	return names
}

// loadCorpus installs the pack into a scratch directory and loads it through
// the same repository the CLI and API use, so filename checks participate.
func loadCorpus(t *testing.T, pack Pack) (*adr.Corpus, []*adrstore.FSAdr) {
	t.Helper()
	dir := t.TempDir()
	install(t, pack, dir)

	repo := adrstore.NewFSAdrRepository(dir)
	entries, diagnostics, err := repo.LoadFullWithDiagnostics()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("pack %q produced %d load diagnostics, first: %+v", pack.ID, len(diagnostics), diagnostics[0])
	}
	if len(entries) != pack.ADRCount {
		t.Fatalf("pack %q has %d ADRs on disk, manifest says %d", pack.ID, len(entries), pack.ADRCount)
	}
	for _, entry := range entries {
		if findings := repo.ValidateFilenameConsistency(entry); len(findings) > 0 {
			t.Fatalf("pack %q: %s: %s", pack.ID, filepath.Base(entry.Path), findings[0].Message)
		}
	}

	corpus, err := adr.NewCorpus(repo)
	if err != nil {
		t.Fatalf("corpus: %v", err)
	}
	return corpus, entries
}

func TestPacksAreValidCorpora(t *testing.T) {
	packs, err := List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(packs) == 0 {
		t.Fatal("no embedded packs")
	}

	today := time.Now().Format("2006-01-02")
	for _, pack := range packs {
		t.Run(pack.ID, func(t *testing.T) {
			corpus, entries := loadCorpus(t, pack)

			if findings := corpus.LintAll(); len(findings) > 0 {
				first := findings[0]
				t.Fatalf("pack %q lints with %d ADR(s) having findings; first %s: %s",
					pack.ID, len(findings), first.ADR.Frontmatter.ID, first.Findings[0].Message)
			}

			counts := map[string]int{}
			byUUID := make(map[string]*adr.ADR, len(entries))
			lengths := make([]int, 0, len(entries))
			hasConsulted := false
			hasInformed := false
			for _, entry := range entries {
				counts[entry.Frontmatter.Status]++
				byUUID[entry.Frontmatter.ID] = &entry.ADR
				lengths = append(lengths, len(strings.Split(strings.TrimSpace(entry.Body), "\n")))
				if !strings.Contains(entry.Body, "<!-- DEMO CONTENT ("+pack.ID+")") {
					t.Errorf("%s: missing the DEMO CONTENT marker", entry.Frontmatter.ID)
				}
				if entry.Frontmatter.Date > today {
					t.Errorf("%s: date %s is in the future", entry.Frontmatter.ID, entry.Frontmatter.Date)
				}
				if len(entry.Frontmatter.Consulted) > 0 {
					hasConsulted = true
				}
				if len(entry.Frontmatter.Informed) > 0 {
					hasInformed = true
				}
			}
			for status, want := range pack.StatusCounts {
				if counts[status] != want {
					t.Errorf("status %q: %d ADRs, manifest says %d", status, counts[status], want)
				}
			}
			if !hasConsulted && !hasInformed {
				t.Errorf("pack %q uses only the decision-makers role", pack.ID)
			}

			assertLengthTiers(t, pack, lengths)
			assertSupersessionChains(t, pack, entries, byUUID)
		})
	}
}

// assertLengthTiers enforces the authoring guide's mix: at least one short
// call and, for packs of 50 or more, at least one long debate.
func assertLengthTiers(t *testing.T, pack Pack, lengths []int) {
	t.Helper()
	min, max := lengths[0], lengths[0]
	for _, n := range lengths[1:] {
		if n < min {
			min = n
		}
		if n > max {
			max = n
		}
	}
	shortLimit := 30
	if pack.ADRCount >= 50 {
		shortLimit = 35
	}
	if min > shortLimit {
		t.Errorf("pack %q: shortest ADR body is %d lines; want at least one quick call of <= %d lines", pack.ID, min, shortLimit)
	}
	if pack.ADRCount >= 50 && max < 100 {
		t.Errorf("pack %q: longest ADR body is %d lines; want at least one debate of >= 100 lines", pack.ID, max)
	}
}

// assertSupersessionChains verifies that every superseded ADR points at an
// existing ADR and that chains terminate without cycles.
func assertSupersessionChains(t *testing.T, pack Pack, entries []*adrstore.FSAdr, byUUID map[string]*adr.ADR) {
	t.Helper()
	superseded := 0
	for _, entry := range entries {
		if entry.Frontmatter.Status != "superseded" {
			if entry.Frontmatter.SupersededBy != "" {
				t.Errorf("%s: supersededBy set on status %q", entry.Frontmatter.ID, entry.Frontmatter.Status)
			}
			continue
		}
		superseded++

		ref, ok := adr.ParseAdrFilename(entry.Frontmatter.SupersededBy)
		if !ok {
			t.Errorf("%s: supersededBy %q is not a filename", entry.Frontmatter.ID, entry.Frontmatter.SupersededBy)
			continue
		}
		if _, ok := byUUID[ref.UUID]; !ok {
			t.Errorf("%s: supersededBy target %s is not in the pack", entry.Frontmatter.ID, ref.UUID)
			continue
		}

		seen := map[string]bool{entry.Frontmatter.ID: true}
		current := byUUID[ref.UUID]
		for current != nil && current.Frontmatter.Status == "superseded" {
			if seen[current.Frontmatter.ID] {
				t.Errorf("%s: supersession chain loops", entry.Frontmatter.ID)
				break
			}
			seen[current.Frontmatter.ID] = true
			next, ok := adr.ParseAdrFilename(current.Frontmatter.SupersededBy)
			if !ok {
				break
			}
			current = byUUID[next.UUID]
		}
	}
	if superseded != pack.StatusCounts["superseded"] {
		t.Errorf("pack %q: %d superseded ADRs on disk, manifest says %d", pack.ID, superseded, pack.StatusCounts["superseded"])
	}
}
