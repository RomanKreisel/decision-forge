// Package demopacks embeds the curated demo ADR corpora that `dfcli init
// --demo` seeds into a fresh project.
package demopacks

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed packs
var packsFS embed.FS

const (
	// packsRoot is the embedded directory that contains one directory per pack.
	packsRoot = "packs"
	// ManifestFile is the per-pack metadata file. It is not an ADR and is never
	// copied into a project.
	ManifestFile = "pack.yml"
)

// manifestSchema is the only supported manifest schema version.
const manifestSchema = 1

// statusOrder fixes the display and validation order of the ADR status enum.
var statusOrder = []string{"accepted", "superseded", "rejected", "deprecated", "proposed"}

var validStatuses = func() map[string]bool {
	m := make(map[string]bool, len(statusOrder))
	for _, s := range statusOrder {
		m[s] = true
	}
	return m
}()

var validSizes = map[string]bool{
	"small":      true,
	"small-plus": true,
	"medium":     true,
	"large":      true,
}

var packIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Manifest is the content contract of one pack: it declares what the pack is
// and how many ADRs with which statuses it contains. Tests hold the embedded
// files to it.
type Manifest struct {
	Schema       int            `yaml:"schema"`
	ID           string         `yaml:"id"`
	Product      string         `yaml:"product"`
	Stack        string         `yaml:"stack"`
	Summary      string         `yaml:"summary"`
	Focus        string         `yaml:"focus"`
	Size         string         `yaml:"size"`
	ADRCount     int            `yaml:"adr_count"`
	StatusCounts map[string]int `yaml:"status_counts"`
	DateRange    [2]string      `yaml:"date_range"`
}

// Pack is one embedded demo corpus.
type Pack struct {
	Manifest
	dir string
}

// File is one file to write into the project's ADR directory.
type File struct {
	Name    string
	Content []byte
}

// List returns every embedded pack ordered by size and then id, so the CLI
// table is stable.
func List() ([]Pack, error) {
	entries, err := fs.ReadDir(packsFS, packsRoot)
	if err != nil {
		return nil, fmt.Errorf("read embedded packs: %w", err)
	}

	packs := make([]Pack, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pack, err := Get(entry.Name())
		if err != nil {
			return nil, err
		}
		packs = append(packs, pack)
	}

	sort.SliceStable(packs, func(i, j int) bool {
		if packs[i].ADRCount != packs[j].ADRCount {
			return packs[i].ADRCount < packs[j].ADRCount
		}
		return packs[i].ID < packs[j].ID
	})
	return packs, nil
}

// Get returns the pack with the given id. The error lists the available ids
// so a bad --demo value is self-explanatory.
func Get(id string) (Pack, error) {
	if !packIDRe.MatchString(id) {
		return Pack{}, unknownPackError(id)
	}

	dir := path.Join(packsRoot, id)
	if _, err := fs.Stat(packsFS, dir); err != nil {
		return Pack{}, unknownPackError(id)
	}

	data, err := fs.ReadFile(packsFS, path.Join(dir, ManifestFile))
	if err != nil {
		return Pack{}, fmt.Errorf("read manifest of demo pack %q: %w", id, err)
	}

	var manifest Manifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return Pack{}, fmt.Errorf("parse manifest of demo pack %q: %w", id, err)
	}

	pack := Pack{Manifest: manifest, dir: dir}
	if err := pack.Check(); err != nil {
		return Pack{}, err
	}
	return pack, nil
}

// Dir returns the embed-relative directory of the pack, for error messages.
func (p Pack) Dir() string {
	return p.dir
}

// Files returns the pack's ADRs in filename order. The manifest is not
// included; any other non-ADR file in a pack is an authoring error.
func (p Pack) Files() ([]File, error) {
	entries, err := fs.ReadDir(packsFS, p.dir)
	if err != nil {
		return nil, fmt.Errorf("read demo pack %q: %w", p.ID, err)
	}

	files := make([]File, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			return nil, fmt.Errorf("demo pack %q contains nested directory %q", p.ID, entry.Name())
		}
		name := entry.Name()
		if name == ManifestFile {
			continue
		}
		if !strings.HasSuffix(name, ".md") {
			return nil, fmt.Errorf("demo pack %q contains unexpected file %q", p.ID, name)
		}
		content, err := fs.ReadFile(packsFS, path.Join(p.dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s in demo pack %q: %w", name, p.ID, err)
		}
		files = append(files, File{Name: name, Content: content})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

// Check validates the manifest against the embedded pack directory. It is the
// single implementation used by Get and by the pack self-tests.
func (p Pack) Check() error {
	m := p.Manifest
	if m.Schema != manifestSchema {
		return fmt.Errorf("demo pack %q: unsupported schema %d (want %d)", m.ID, m.Schema, manifestSchema)
	}
	if m.ID == "" {
		return fmt.Errorf("demo pack %q: manifest id is required", p.dir)
	}
	if path.Base(p.dir) != m.ID {
		return fmt.Errorf("demo pack %q: manifest id %q does not match directory", p.dir, m.ID)
	}
	if !packIDRe.MatchString(m.ID) {
		return fmt.Errorf("demo pack %q: id must be lowercase kebab-case", m.ID)
	}
	for field, value := range map[string]string{
		"product": m.Product,
		"stack":   m.Stack,
		"summary": m.Summary,
		"focus":   m.Focus,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("demo pack %q: manifest %s is required", m.ID, field)
		}
	}
	if !validSizes[m.Size] {
		return fmt.Errorf("demo pack %q: manifest size %q must be one of small, small-plus, medium, large", m.ID, m.Size)
	}

	entries, err := fs.ReadDir(packsFS, p.dir)
	if err != nil {
		return fmt.Errorf("demo pack %q: read directory: %w", m.ID, err)
	}
	mdCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == ManifestFile || strings.HasSuffix(name, ".md") {
			if strings.HasSuffix(name, ".md") {
				mdCount++
			}
			continue
		}
		return fmt.Errorf("demo pack %q: unexpected file %q", m.ID, name)
	}
	if mdCount != m.ADRCount {
		return fmt.Errorf("demo pack %q: manifest declares %d ADRs, pack contains %d", m.ID, m.ADRCount, mdCount)
	}
	if mdCount == 0 {
		return fmt.Errorf("demo pack %q: pack contains no ADRs", m.ID)
	}

	sum := 0
	for status, count := range m.StatusCounts {
		if !validStatuses[status] {
			return fmt.Errorf("demo pack %q: invalid status %q in status_counts", m.ID, status)
		}
		if count < 0 {
			return fmt.Errorf("demo pack %q: negative count for status %q", m.ID, status)
		}
		sum += count
	}
	if sum != m.ADRCount {
		return fmt.Errorf("demo pack %q: status_counts sum to %d, want %d", m.ID, sum, m.ADRCount)
	}

	start, err := time.Parse("2006-01-02", m.DateRange[0])
	if err != nil {
		return fmt.Errorf("demo pack %q: invalid date_range start %q", m.ID, m.DateRange[0])
	}
	end, err := time.Parse("2006-01-02", m.DateRange[1])
	if err != nil {
		return fmt.Errorf("demo pack %q: invalid date_range end %q", m.ID, m.DateRange[1])
	}
	if end.Before(start) {
		return fmt.Errorf("demo pack %q: date_range end is before start", m.ID)
	}
	return nil
}

// StatusSummary renders the manifest histogram in the ADR status order, e.g.
// "110 accepted, 25 superseded". Zero counts are omitted.
func (p Pack) StatusSummary() string {
	parts := make([]string, 0, len(statusOrder))
	for _, status := range statusOrder {
		if count := p.StatusCounts[status]; count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, status))
		}
	}
	return strings.Join(parts, ", ")
}

func unknownPackError(id string) error {
	ids, err := IDs()
	if err != nil {
		return fmt.Errorf("unknown demo pack %q", id)
	}
	return fmt.Errorf("unknown demo pack %q (valid: %s; use --demo=list)", id, strings.Join(ids, ", "))
}

// IDs returns the embedded pack ids in sorted order.
func IDs() ([]string, error) {
	entries, err := fs.ReadDir(packsFS, packsRoot)
	if err != nil {
		return nil, fmt.Errorf("read embedded packs: %w", err)
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			ids = append(ids, entry.Name())
		}
	}
	sort.Strings(ids)
	return ids, nil
}
