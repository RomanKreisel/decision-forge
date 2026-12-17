// Package adr provides parsing, validation, linting, and indexing of
// Architecture Decision Records stored as Markdown files with YAML frontmatter.
package adr

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Frontmatter holds the YAML metadata parsed from the header of an ADR file.
// There is deliberately no title field: the title is the single H1 heading
// that begins the Markdown body, so the file stays a complete, readable
// document without a parser.
type Frontmatter struct {
	ID             string       `yaml:"id"`
	Status         string       `yaml:"status"`
	SupersededBy   string       `yaml:"supersededBy"`
	Date           string       `yaml:"date"`
	DecisionMakers []RoleMember `yaml:"decision-makers"`
	Consulted      []RoleMember `yaml:"consulted,omitempty"`
	Informed       []RoleMember `yaml:"informed,omitempty"`
	Notes          string       `yaml:"notes"`
	// Labels are optional project-defined tags. Values are matched against the
	// project's label taxonomy by lint; surrounding whitespace is trimmed on
	// read and write, but case is preserved.
	Labels []string `yaml:"labels,omitempty"`
}

// normalizeLabels trims surrounding whitespace from every label. Blank entries
// are preserved so lint can report them; an empty or nil input stays nil.
func normalizeLabels(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = strings.TrimSpace(label)
	}
	return out
}

// RoleMember describes a person involved in an ADR. The role is expressed by
// the frontmatter list the member appears in, following MADR 4.0:
// decision-makers, consulted, or informed. Stance is optional and only valid
// for decision-makers.
type RoleMember struct {
	Name   string `yaml:"name"`
	Email  string `yaml:"email"`
	Stance string `yaml:"stance,omitempty"`
}

// ADR is a parsed Architecture Decision Record: its frontmatter metadata, the
// title (the single H1 heading that begins the body), and the Markdown body
// below that heading.
//
// raw preserves the parsed frontmatter node tree plus the file's byte-level
// shape (line ending, BOM) so a save rewrites only the modeled fields and
// leaves comments, key order, unknown keys, and scalar styles intact.
type ADR struct {
	Frontmatter Frontmatter
	Title       string
	Body        string

	raw *rawDocument
}

// rawDocument is the parse-time representation of everything a canonical
// re-serialization would otherwise discard.
type rawDocument struct {
	frontmatter *yaml.Node // DocumentNode of the frontmatter block
	eol         string     // "\n" or "\r\n"
	bom         bool
}

// ParseBytes parses the raw bytes of an ADR file into an ADR, extracting the
// YAML frontmatter, the H1 title line, and the Markdown body below it. It
// returns an error if the frontmatter delimiters are missing or the
// frontmatter is not valid YAML. A body that does not begin with an H1 line
// parses with an empty Title; validation reports the defect.
func ParseBytes(data []byte) (*ADR, error) {
	str := string(data)
	bom := strings.HasPrefix(str, "\uFEFF")
	str = strings.TrimPrefix(str, "\uFEFF")

	eol := dominantEOL(str)
	str = strings.ReplaceAll(str, "\r\n", "\n")

	if !strings.HasPrefix(str, "---\n") && str != "---" {
		return nil, fmt.Errorf("missing frontmatter opening delimiter")
	}

	lines := strings.Split(str, "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("file too short for frontmatter")
	}

	if lines[0] != "---" {
		return nil, fmt.Errorf("missing frontmatter opening delimiter")
	}

	closeLine := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closeLine = i
			break
		}
	}
	if closeLine == -1 {
		return nil, fmt.Errorf("missing frontmatter closing delimiter")
	}

	// The trailing newline matters: a literal block scalar (`notes: |`) only
	// clips a final line break when the YAML document ends with one. Without it
	// the parsed value loses its trailing newline and re-serializes as `|-`,
	// breaking the fixed-point round trip.
	frontmatterStr := strings.Join(lines[1:closeLine], "\n") + "\n"
	bodyStr := ""
	if closeLine+1 < len(lines) {
		bodyStr = strings.Join(lines[closeLine+1:], "\n")
	}

	var fm Frontmatter
	if err := yaml.Unmarshal([]byte(frontmatterStr), &fm); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}
	fm.Labels = normalizeLabels(fm.Labels)

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(frontmatterStr), &doc); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}

	title, body := splitH1(bodyStr)
	return &ADR{
		Frontmatter: fm,
		Title:       title,
		Body:        body,
		raw:         &rawDocument{frontmatter: &doc, eol: eol, bom: bom},
	}, nil
}

// dominantEOL returns "\r\n" when the text uses CRLF line endings more often
// than bare LF, and "\n" otherwise.
func dominantEOL(str string) string {
	crlf := strings.Count(str, "\r\n")
	lf := strings.Count(str, "\n") - crlf
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}

// splitH1 splits the raw text that follows the frontmatter into the H1 title
// line and the body below it. Leading blank lines are skipped; the first
// non-blank line must be an H1 heading (`# <title>`) for a title to be
// extracted. When it is not, the title is empty and the raw text is returned
// as the body unchanged, so the defect stays visible to validation instead of
// being silently normalized away.
func splitH1(raw string) (title, body string) {
	rest := strings.TrimLeft(raw, "\r\n")
	if rest == "" {
		return "", ""
	}
	line := rest
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		line = rest[:i]
	}
	if t, ok := parseH1Line(line); ok {
		remainder := ""
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			remainder = rest[i+1:]
		}
		return t, strings.TrimLeft(remainder, "\r\n")
	}
	return "", rest
}

// parseH1Line reports whether line is a Markdown H1 heading and returns its
// title text. A single space after the `#` is required; surrounding whitespace
// of the title text is trimmed.
func parseH1Line(line string) (string, bool) {
	line = strings.TrimRight(line, "\r")
	if !strings.HasPrefix(line, "# ") {
		return "", false
	}
	return strings.TrimSpace(line[2:]), true
}

// hasH1Line reports whether the given (code-fence-stripped) text contains an
// H1 heading line.
func hasH1Line(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if _, ok := parseH1Line(line); ok {
			return true
		}
	}
	return false
}
