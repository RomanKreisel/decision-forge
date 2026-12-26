package export

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// Print document limits. The whole document is capped by the API layer; these
// per-image and total limits keep a single huge attachment from producing an
// enormous document in the first place.
const (
	// MaxPrintImageBytes is the largest image inlined into a print document.
	MaxPrintImageBytes int64 = 8 << 20
	// MaxPrintImagesTotalBytes is the total inlined image budget per document.
	MaxPrintImagesTotalBytes int64 = 32 << 20
	// PrintDocumentName is the logical name of the generated print document.
	PrintDocumentName = "adr-print.html"
)

// printIDPrefix namespaces IDs inside one ADR's rendered body.
func printIDPrefix(id string) string { return "print-" + id + "-" }

// printData is the template model for one merged print-ready document.
type printData struct {
	Title     string
	Language  string
	Generated string
	Included  []*adrPage
	L         map[string]string
	CSS       template.CSS //nolint:gosec // embedded, trusted stylesheet
}

// GeneratePrint renders one self-contained, print-ready HTML document for the
// selected ADRs. The browser's Print dialog produces the PDF; this function
// does not generate PDF bytes.
func GeneratePrint(ctx context.Context, input Input, opts Options) ([]byte, *Result, error) {
	if err := validateOptions(&opts); err != nil {
		return nil, nil, err
	}
	plan, err := PlanSelection(input, opts)
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	g := &generator{input: input, opts: opts, plan: plan}
	b, err := g.buildPages(ctx, true)
	if err != nil {
		return nil, nil, err
	}
	data, err := g.renderPrint(b)
	if err != nil {
		return nil, nil, err
	}
	summaryPlan := g.plan.Summaries
	summaryPlan.Used = g.usedSummary
	g.plan.Summaries.Used = g.usedSummary
	return data, &Result{
		Included:    g.plan.Included,
		Warnings:    append([]Warning(nil), g.warnings...),
		Files:       []string{PrintDocumentName},
		Attachments: b.attachmentCount,
		Summaries:   summaryPlan,
		OutputBytes: int64(len(data)),
	}, nil
}

func (g *generator) renderPrint(b *siteBuild) ([]byte, error) {
	css, err := assetsFS.ReadFile("assets/site.css")
	if err != nil {
		return nil, fmt.Errorf("read print stylesheet: %w", err)
	}
	tmpl, err := template.New("print").Parse(printTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse print template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, printData{
		Title:     g.opts.Title,
		Language:  g.opts.Language,
		Generated: g.generatedAt().Format("2006-01-02"),
		Included:  b.pages,
		L:         labels(g.opts.Language),
		CSS:       template.CSS(css), //nolint:gosec // embedded, trusted stylesheet
	}); err != nil {
		return nil, fmt.Errorf("render print document: %w", err)
	}
	return buf.Bytes(), nil
}

// collectPrintAttachments resolves attachments referenced by the included ADRs,
// returns the ones that exist, and inlines image data URIs within the per-image
// and total budgets. Non-image and over-limit attachments stay text-only.
func (g *generator) collectPrintAttachments(included map[string]*adr.ADR) (map[string]bool, map[string]string, []Warning, int, error) {
	refs := make(map[string]bool)
	urls := make(map[string]string)
	warnings := make([]Warning, 0)
	referencedBy := make(map[string]string)

	for _, item := range g.plan.Included {
		a := included[item.ID]
		if a == nil {
			continue
		}
		adr.WalkBodyAttachmentRefs(a.Body, func(ref adr.AttachmentRef) {
			key := ref.Path()
			if _, ok := referencedBy[key]; !ok {
				referencedBy[key] = a.Frontmatter.ID
			}
		})
	}

	names := make([]string, 0, len(referencedBy))
	for name := range referencedBy {
		names = append(names, name)
	}
	sort.Strings(names)

	var total int64
	inlined := 0
	for _, name := range names {
		adrID := referencedBy[name]
		ref, ok := adr.ParseAttachmentRef(name)
		if !ok {
			warnings = append(warnings, Warning{Code: "missingAttachment", ADRID: adrID, Message: fmt.Sprintf("attachment %q is missing", name)})
			continue
		}
		resolved, ok := resolvedAttachmentPath(g.input.AdrDir, ref.Owner, ref.Name)
		if !ok {
			warnings = append(warnings, Warning{Code: "missingAttachment", ADRID: adrID, Message: fmt.Sprintf("attachment %q is missing", name)})
			continue
		}
		data, err := fsutil.ReadCorpusFileLimitWithinRoot(g.input.AdrDir, resolved, fsutil.MaxAttachmentFileBytes)
		if err != nil {
			if errors.Is(err, fsutil.ErrFileTooLarge) {
				warnings = append(warnings, Warning{
					Code:    "attachmentTooLarge",
					ADRID:   adrID,
					Message: fmt.Sprintf("attachment %q exceeds the %d MiB per-image print limit; showing its alt text", name, MaxPrintImageBytes>>20),
				})
				continue
			}
			warnings = append(warnings, Warning{Code: "missingAttachment", ADRID: adrID, Message: fmt.Sprintf("attachment %q is missing", name)})
			continue
		}
		refs[name] = true
		mime, isImage := imageMimeType(ref.Name, data)
		if !isImage {
			continue
		}
		if int64(len(data)) > MaxPrintImageBytes {
			warnings = append(warnings, Warning{
				Code:    "attachmentTooLarge",
				ADRID:   adrID,
				Message: fmt.Sprintf("attachment %q exceeds the %d MiB per-image print limit; showing its alt text", name, MaxPrintImageBytes>>20),
			})
			continue
		}
		if total+int64(len(data)) > MaxPrintImagesTotalBytes {
			warnings = append(warnings, Warning{
				Code:    "attachmentTooLarge",
				ADRID:   adrID,
				Message: fmt.Sprintf("attachment %q exceeds the %d MiB total print image budget; showing its alt text", name, MaxPrintImagesTotalBytes>>20),
			})
			continue
		}
		total += int64(len(data))
		urls[name] = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
		inlined++
	}
	return refs, urls, warnings, inlined, nil
}

// safeAttachmentPath confines a stored attachment to its owner folder. Both
// path elements must be single path elements without traversal.
func safeAttachmentPath(dir, owner, name string) (string, bool) {
	if owner == "" || owner == "." || owner == ".." || name == "" || name == "." || name == ".." ||
		filepath.Base(owner) != owner || filepath.Base(name) != name ||
		strings.ContainsAny(owner, `/\`) || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	return filepath.Join(dir, owner, name), true
}

// resolvedAttachmentPath resolves a stored attachment within its owner folder
// and rejects any linked component. The attachments root, the owner directory,
// and the final file must all be real entries inside adr_dir; the resolved file
// must remain inside the resolved owner directory so an owner-folder symlink
// cannot alias another owner's file.
func resolvedAttachmentPath(adrDir, owner, name string) (string, bool) {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return "", false
	}
	attachmentsDir := filepath.Join(adrDir, adr.AttachmentsDirName)
	if _, ok := safeAttachmentPath(attachmentsDir, owner, name); !ok {
		return "", false
	}
	resolvedAttachments, exists, err := fsutil.ResolveDirWithinRoot(adrDir, attachmentsDir)
	if err != nil || !exists {
		return "", false
	}
	ownerDir := filepath.Join(resolvedAttachments, owner)
	resolvedOwner, exists, err := fsutil.ResolveDirWithinRoot(resolvedAttachments, ownerDir)
	if err != nil || !exists {
		return "", false
	}
	target := filepath.Join(resolvedOwner, name)
	resolved, err := fsutil.ResolveFileWithinRoot(resolvedOwner, target)
	if err != nil {
		return "", false
	}
	return resolved, true
}

// imageMimeType detects an inline-able image. Known image extensions take
// precedence because SVG and some formats are not always sniffed reliably.
func imageMimeType(name string, data []byte) (string, bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".gif":
		return "image/gif", true
	case ".webp":
		return "image/webp", true
	case ".avif":
		return "image/avif", true
	case ".bmp":
		return "image/bmp", true
	case ".ico":
		return "image/x-icon", true
	case ".svg", ".svgz":
		return "image/svg+xml", true
	}
	mime := http.DetectContentType(data)
	if strings.HasPrefix(mime, "image/") {
		return mime, true
	}
	return "", false
}
