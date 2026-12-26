package export

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/version"
)

//go:embed assets/site.css assets/site.js assets/decision-forge.png
var assetsFS embed.FS

type generator struct {
	input       Input
	opts        Options
	sink        Sink
	plan        *Plan
	files       []fileInfo
	warnings    []Warning
	attachments int
	usedSummary bool
}

type fileInfo struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type statusGroup struct {
	Status string
	Label  string
	Items  []*adrPage
}

type linkRef struct {
	ID    string
	Title string
	Href  string
}

type adrPage struct {
	ID               string
	Title            string
	Status           string
	StatusLabel      string
	Date             string
	Notes            string
	DecisionMakers   []adr.RoleMember
	Consulted        []adr.RoleMember
	Informed         []adr.RoleMember
	Summary          string
	Labels           []LabelView
	HasSummary       bool
	Body             template.HTML
	Headings         []Heading
	SupersededBy     *linkRef
	Slug             string
	HTMLName         string
	MarkdownName     string
	Meta             string
	PlainText        string
	Permalink        string
	PermalinkDisplay string
}

type siteData struct {
	Title        string
	Language     string
	Root         string
	IsIndex      bool
	Included     []*adrPage
	Groups       []statusGroup
	Search       bool
	SummaryUsed  bool
	SummaryModel string
	Generated    string
	BaseURL      string
	L            map[string]string
	Page         *adrPage
}

// siteBuild is the shared selection, attachment, and page-model preparation for
// the static site and the merged print document. It never writes files.
type siteBuild struct {
	pages           []*adrPage
	included        map[string]*adr.ADR
	pageNames       map[string]string
	pageSlugs       map[string]string
	pageLinks       map[string]string
	attachments     map[string]bool
	attachmentURLs  map[string]string
	attachmentCount int
}

// buildPages resolves selection, attachments, and one rendered page model per
// included ADR. printMode switches link rewriting to a merged document and
// inlines image attachments as data URIs.
func (g *generator) buildPages(ctx context.Context, printMode bool) (*siteBuild, error) {
	all := make(map[string]*adr.ADR, len(g.input.ADRs))
	for _, a := range g.input.ADRs {
		if a != nil {
			all[a.Frontmatter.ID] = a
		}
	}
	included := make(map[string]*adr.ADR, len(g.plan.Included))
	for _, item := range g.plan.Included {
		if a := all[item.ID]; a != nil {
			included[item.ID] = a
		}
	}
	b := &siteBuild{
		included:  included,
		pageNames: make(map[string]string, len(g.plan.Included)),
		pageSlugs: make(map[string]string, len(g.plan.Included)),
		pageLinks: make(map[string]string, len(g.plan.Included)),
	}
	for _, item := range g.plan.Included {
		b.pageNames[item.ID] = item.ID + ".html"
		slug := slugify(item.Title)
		if slug == "" {
			slug = item.ID
		}
		b.pageSlugs[item.ID] = slug
		b.pageLinks[item.ID] = b.pageNames[item.ID] + "?adr=" + slug
	}

	var attachmentWarnings []Warning
	var err error
	if printMode {
		b.attachments, b.attachmentURLs, attachmentWarnings, b.attachmentCount, err = g.collectPrintAttachments(included)
		if err != nil {
			return nil, err
		}
	} else {
		b.attachments, attachmentWarnings = g.collectAttachments(included)
	}

	g.warnings = append(g.warnings, g.plan.Warnings...)
	g.warnings = append(g.warnings, attachmentWarnings...)
	if g.input.SummaryNote != "" {
		g.warnings = append(g.warnings, Warning{Code: "summaryFallback", Message: g.input.SummaryNote})
	}

	renderedIDs := includedIDs(g.plan)
	b.pages = make([]*adrPage, 0, len(g.plan.Included))
	for _, item := range g.plan.Included {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a := included[item.ID]
		if a == nil {
			continue
		}
		renderCtx := RenderContext{
			CurrentID:   a.Frontmatter.ID,
			CurrentSlug: b.pageSlugs[a.Frontmatter.ID],
			Included:    renderedIDs,
			PageNames:   b.pageNames,
			PageLinks:   b.pageLinks,
			Attachments: b.attachments,
			Print:       printMode,
			Warnings:    &g.warnings,
		}
		if printMode {
			renderCtx.IDPrefix = printIDPrefix(a.Frontmatter.ID)
			renderCtx.AttachmentURLs = b.attachmentURLs
		}
		rendered, err := RenderMarkdown(a.Body, renderCtx)
		if err != nil {
			return nil, err
		}
		summary := Summary{}
		if g.opts.Summaries != SummaryOff {
			summary = g.input.Summaries[a.Frontmatter.ID]
			if summary.Text != "" {
				g.usedSummary = true
			}
		}
		page := &adrPage{
			ID:             a.Frontmatter.ID,
			Title:          a.Title,
			Status:         a.Frontmatter.Status,
			StatusLabel:    labels(g.opts.Language)["status."+a.Frontmatter.Status],
			Date:           a.Frontmatter.Date,
			Notes:          a.Frontmatter.Notes,
			DecisionMakers: a.Frontmatter.DecisionMakers,
			Consulted:      a.Frontmatter.Consulted,
			Informed:       a.Frontmatter.Informed,
			Summary:        summary.Text,
			Labels:         labelViews(a.Frontmatter.Labels),
			HasSummary:     summary.Text != "" && g.opts.Summaries != SummaryOff,
			Body:           template.HTML(rendered.HTML), //nolint:gosec // sanitized by RenderMarkdown
			Headings:       rendered.Headings,
			Slug:           b.pageSlugs[item.ID],
			HTMLName:       b.pageNames[item.ID],
			MarkdownName:   strings.TrimSuffix(b.pageNames[item.ID], ".html") + ".md",
			// The meta description must not carry unlabelled AI-generated
			// text; use the authored plain text instead.
			Meta:      metaDescription("", rendered.PlainText),
			PlainText: rendered.PlainText,
		}
		if a.Frontmatter.SupersededBy != "" {
			if _, target, _, ok := resolveSuperseded(a.Frontmatter.SupersededBy, included); ok {
				href := b.pageLinks[target.Frontmatter.ID]
				if printMode {
					href = "#" + printSectionAnchor(target.Frontmatter.ID)
				}
				page.SupersededBy = &linkRef{ID: target.Frontmatter.ID, Title: target.Title, Href: href}
			}
		}
		b.pages = append(b.pages, page)
	}
	return b, nil
}

func (g *generator) run(ctx context.Context) (*Result, error) {
	b, err := g.buildPages(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, page := range b.pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := g.writePage(page); err != nil {
			return nil, err
		}
		a := b.included[page.ID]
		if a != nil {
			if err := g.writeMarkdown(a); err != nil {
				return nil, err
			}
		}
	}

	if err := g.writeIndex(b.pages); err != nil {
		return nil, err
	}
	if err := g.writeAssets(); err != nil {
		return nil, err
	}
	g.attachments = 0
	if err := g.writeAttachments(b.attachments); err != nil {
		return nil, err
	}
	if err := g.writeSearch(b.pages); err != nil {
		return nil, err
	}
	if err := g.writeMachine(b.pages, b.pageNames); err != nil {
		return nil, err
	}
	if err := g.writeManifest(); err != nil {
		return nil, err
	}
	summaryPlan := g.plan.Summaries
	summaryPlan.Used = g.usedSummary
	g.plan.Summaries.Used = g.usedSummary
	return &Result{
		Included:     g.plan.Included,
		Warnings:     append([]Warning(nil), g.warnings...),
		Files:        filePaths(g.files),
		Attachments:  g.attachments,
		Summaries:    summaryPlan,
		ManifestPath: "export-manifest.json",
	}, nil
}

func includedIDs(plan *Plan) map[string]bool {
	out := make(map[string]bool, len(plan.Included))
	for _, item := range plan.Included {
		out[item.ID] = true
	}
	return out
}

func (g *generator) writePage(page *adrPage) error {
	base := strings.TrimRight(g.opts.BaseURL, "/")
	page.Permalink = page.HTMLName + "?adr=" + page.Slug
	page.PermalinkDisplay = "adr/" + page.HTMLName + "?adr=" + page.Slug
	if base != "" {
		page.Permalink = base + "/adr/" + page.HTMLName + "?adr=" + page.Slug
		page.PermalinkDisplay = page.Permalink
	}
	data := siteData{
		Title:        g.opts.Title,
		Language:     g.opts.Language,
		Root:         "../",
		IsIndex:      false,
		Search:       g.opts.Search,
		SummaryUsed:  g.usedSummary,
		SummaryModel: g.input.SummaryModel,
		Generated:    g.generatedAt().Format("2006-01-02"),
		BaseURL:      strings.TrimRight(g.opts.BaseURL, "/"),
		L:            labels(g.opts.Language),
		Page:         page,
	}
	html, err := renderTemplate("adr", data)
	if err != nil {
		return err
	}
	return g.write("adr/"+page.HTMLName, html)
}

func (g *generator) writeIndex(pages []*adrPage) error {
	groups := make([]statusGroup, 0)
	for _, status := range StatusOrder {
		var items []*adrPage
		for _, p := range pages {
			if p.Status == status {
				items = append(items, p)
			}
		}
		if len(items) == 0 {
			continue
		}
		groups = append(groups, statusGroup{Status: status, Label: labels(g.opts.Language)["status."+status], Items: items})
	}
	data := siteData{
		Title:        g.opts.Title,
		Language:     g.opts.Language,
		Root:         "",
		IsIndex:      true,
		Included:     pages,
		Groups:       groups,
		Search:       g.opts.Search,
		SummaryUsed:  g.usedSummary,
		SummaryModel: g.input.SummaryModel,
		Generated:    g.generatedAt().Format("2006-01-02"),
		BaseURL:      strings.TrimRight(g.opts.BaseURL, "/"),
		L:            labels(g.opts.Language),
	}
	html, err := renderTemplate("index", data)
	if err != nil {
		return err
	}
	return g.write("index.html", html)
}

func (g *generator) writeAssets() error {
	for _, name := range []string{"assets/site.css", "assets/site.js", "assets/decision-forge.png"} {
		data, err := assetsFS.ReadFile(name)
		if err != nil {
			return err
		}
		if name == "assets/site.js" && !g.opts.Search {
			continue
		}
		if err := g.write(name, data); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) baseName(id string, a *adr.ADR) string {
	if path := g.input.Paths[id]; path != "" {
		return filepath.Base(path)
	}
	if name := adr.CanonicalFilename(a); name != "" {
		return name
	}
	return id + ".md"
}

func (g *generator) writeMarkdown(a *adr.ADR) error {
	name := a.Frontmatter.ID + ".md"
	source := g.input.Paths[a.Frontmatter.ID]
	if source == "" {
		source = filepath.Join(g.input.AdrDir, name)
	}
	data, err := fsutil.ReadCorpusFileWithinRoot(g.input.AdrDir, source)
	if err != nil {
		g.warnings = append(g.warnings, Warning{Code: "missingSource", ADRID: a.Frontmatter.ID, Message: fmt.Sprintf("read source %s: %s", filepath.Base(source), sourceErrorDetail(err))})
		return nil
	}
	return g.write("adr/"+name, relativizeMarkdown(data, g.input.Paths))
}

func relativizeMarkdown(data []byte, paths map[string]string) []byte {
	filenames := make(map[string]string, len(paths))
	for id, source := range paths {
		filenames[strings.ToLower(filepath.Base(source))] = id
	}
	return []byte(bodylinks.Walk(string(data), func(m bodylinks.LinkMatch) (string, bool) {
		dest := strings.TrimSpace(m.Destination)
		if ref, ok := adr.ParseAttachmentRef(dest); ok {
			return ref.Path(), true
		}
		base, suffix := dest, ""
		if idx := strings.IndexAny(base, "?#"); idx >= 0 {
			suffix = base[idx:]
			base = base[:idx]
		}
		if ref, ok := adr.ParseAdrReference(base); ok {
			if paths[ref.UUID] != "" {
				return ref.UUID + ".md" + suffix, true
			}
			return dest, false
		}
		if id, ok := filenames[strings.ToLower(filepath.Base(base))]; ok {
			return id + ".md" + suffix, true
		}
		return dest, false
	}))
}

func (g *generator) collectAttachments(included map[string]*adr.ADR) (map[string]bool, []Warning) {
	refs := make(map[string]bool)
	warnings := make([]Warning, 0)
	for _, item := range g.plan.Included {
		a := included[item.ID]
		if a == nil {
			continue
		}
		scanAttachments(a.Body, func(ref adr.AttachmentRef) {
			key := ref.Path()
			ok := false
			if _, resolved := resolvedAttachmentPath(g.input.AdrDir, ref.Owner, ref.Name); resolved {
				refs[key] = true
				ok = true
			}
			if !ok {
				warnings = append(warnings, Warning{Code: "missingAttachment", ADRID: a.Frontmatter.ID, Message: fmt.Sprintf("attachment %q is missing", key)})
			}
		})
	}
	return refs, warnings
}

func (g *generator) writeAttachments(refs map[string]bool) error {
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		ref, ok := adr.ParseAttachmentRef(name)
		if !ok {
			continue
		}
		resolved, ok := resolvedAttachmentPath(g.input.AdrDir, ref.Owner, ref.Name)
		if !ok {
			continue
		}
		data, err := fsutil.ReadCorpusFileLimitWithinRoot(g.input.AdrDir, resolved, fsutil.MaxAttachmentFileBytes)
		if err != nil {
			continue
		}
		if err := g.write("adr/"+name, data); err != nil {
			return err
		}
		g.attachments++
	}
	return nil
}

func (g *generator) writeSearch(pages []*adrPage) error {
	if !g.opts.Search {
		return nil
	}
	type entry struct {
		ID           string   `json:"i"`
		Title        string   `json:"t"`
		Status       string   `json:"s"`
		Date         string   `json:"d"`
		URL          string   `json:"u"`
		Summary      string   `json:"x,omitempty"`
		SummaryIsAI  bool     `json:"xa,omitempty"`
		SummaryLabel string   `json:"xl,omitempty"`
		Labels       []string `json:"l,omitempty"`
		Headings     []string `json:"h,omitempty"`
		Body         string   `json:"b,omitempty"`
	}
	entries := make([]entry, 0, len(pages))
	for _, p := range pages {
		headings := make([]string, 0, len(p.Headings))
		for _, h := range p.Headings {
			headings = append(headings, h.Text)
		}
		entries = append(entries, entry{ID: p.ID, Title: p.Title, Status: p.StatusLabel, Date: p.Date, URL: "adr/" + p.HTMLName + "?adr=" + p.Slug, Summary: p.Summary, SummaryIsAI: p.HasSummary, SummaryLabel: summaryLabel(p.HasSummary, g.opts.Language), Labels: labelNames(p.Labels), Headings: headings, Body: p.Meta})
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return g.write("assets/search-index.js", []byte("window.__DF_SEARCH_INDEX="+string(data)+";\n"))
}

func (g *generator) write(name string, data []byte) error {
	if err := g.sink.WriteFile(name, data); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	g.files = append(g.files, fileInfo{Path: filepath.ToSlash(name), SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(data))})
	return nil
}

func (g *generator) generatedAt() time.Time {
	if g.opts.Now.IsZero() {
		return time.Now().UTC()
	}
	return g.opts.Now
}

func labels(lang string) map[string]string {
	if lang == "de" {
		return map[string]string{
			"skip": "Zum Inhalt springen", "all": "Alle Entscheidungen", "decisions": "Entscheidungen",
			"search": "Suchen", "searchPlaceholder": "Titel, Inhalt oder Label suchen", "searchFallback": "Die Suche benötigt JavaScript. Nutze die vollständige Liste oder index.json / llms.txt.",
			"searchNoResults": "Keine Treffer.", "onThisPage": "Auf dieser Seite", "metadata": "Metadaten",
			"date": "Datum", "id": "ID", "decision-makers": "Entscheider", "consulted": "Konsultiert", "informed": "Informiert", "notes": "Notizen",
			"supersededBy": "Abgelöst von", "includedByReference": "durch Referenz eingeschlossen",
			"aiSummary": "Zusammenfassung", "permalink": "Permalink", "copy": "Kopieren", "copied": "Kopiert", "aiBadge": "KI-generiert", "aiDisclaimer": "Von einem Modell erzeugt; kann ungenau sein.",
			"published": "Veröffentlicht", "machineReadable": "Maschinenlesbar", "markdown": "Markdown-Quelle",
			"generatedBy": "Statischer Export erzeugt von DecisionForge", "included": "eingeschlossen",
			"printHint":       "Mit Drucken (Strg+P / Cmd+P) drucken; manche Browser bieten dort „Als PDF speichern“ an.",
			"printCoverIndex": "Eingeschlossene Entscheidungen",
			"status.accepted": "akzeptiert", "status.proposed": "vorgeschlagen", "status.superseded": "abgelöst",
			"status.deprecated": "veraltet", "status.rejected": "abgelehnt",
			"stance.agree": "Zustimmung", "stance.disagree": "Ablehnung", "stance.neutral": "Neutral",
		}
	}
	return map[string]string{
		"skip": "Skip to content", "all": "All decisions", "decisions": "Decisions",
		"search": "Search", "searchPlaceholder": "Search titles, content, or labels", "searchFallback": "Search needs JavaScript. Use the complete list below or index.json / llms.txt.",
		"searchNoResults": "No matches.", "onThisPage": "On this page", "metadata": "Metadata",
		"date": "Date", "id": "ID", "decision-makers": "Decision makers", "consulted": "Consulted", "informed": "Informed", "notes": "Notes",
		"supersededBy": "Superseded by", "includedByReference": "included by reference",
		"aiSummary": "Summary", "permalink": "Permalink", "copy": "Copy", "copied": "Copied", "aiBadge": "AI-generated", "aiDisclaimer": "Generated by a model; may be inaccurate.",
		"published": "Published", "machineReadable": "Machine-readable", "markdown": "Markdown source",
		"generatedBy": "Static export generated by DecisionForge", "included": "included",
		"printHint":       "Use Print (Ctrl+P / Cmd+P); some browsers offer Save as PDF there.",
		"printCoverIndex": "Included decisions",
		"status.accepted": "accepted", "status.proposed": "proposed", "status.superseded": "superseded",
		"status.deprecated": "deprecated", "status.rejected": "rejected",
		"stance.agree": "Agree", "stance.disagree": "Disagree", "stance.neutral": "Neutral",
	}
}

func sourceErrorDetail(err error) string {
	if errors.Is(err, fsutil.ErrFileTooLarge) {
		return "file exceeds the maximum corpus size"
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

func metaDescription(summary, plain string) string {
	text := summary
	if text == "" {
		text = plain
	}
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	const limit = 160
	if len(runes) <= limit {
		return text
	}
	// Reserve one rune for the ellipsis and cut at a word boundary.
	cut := limit - 1
	for i := cut - 1; i >= 0; i-- {
		if unicode.IsSpace(runes[i]) {
			cut = i
			break
		}
	}
	trimmed := strings.TrimRight(string(runes[:cut]), " .,;:-–—")
	if trimmed == "" {
		trimmed = string(runes[:limit-1])
	}
	return trimmed + "…"
}

func filePaths(files []fileInfo) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	sort.Strings(out)
	return out
}

func renderTemplate(name string, data siteData) ([]byte, error) {
	tmpl, err := template.New("layout").Parse(layoutTemplate + indexTemplate + adrTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse site template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

func resolveSuperseded(value string, included map[string]*adr.ADR) (string, *adr.ADR, string, bool) {
	ref, ok := adr.ParseAdrRefValue(value)
	if !ok {
		return "", nil, "", false
	}
	if target := included[ref.UUID]; target != nil {
		return ref.UUID, target, "", true
	}
	return "", nil, "", false
}

func anchorSuffix(anchor string) string {
	if anchor == "" {
		return ""
	}
	return "#" + anchor
}

func writeManifestData(g *generator, extra map[string]any) ([]byte, error) {
	manifest := map[string]any{
		"schemaVersion": 1,
		"generator":     map[string]string{"name": "decision-forge", "version": version.Version()},
		"generatedAt":   g.generatedAt().UTC().Format(time.RFC3339),
		"options":       g.opts,
		"selection":     g.plan.Included,
		"summaries":     g.plan.Summaries,
		"warnings":      g.warnings,
		"files":         g.files,
	}
	maps.Copy(manifest, extra)
	return json.MarshalIndent(manifest, "", "  ")
}

func (g *generator) writeManifest() error {
	data, err := writeManifestData(g, nil)
	if err != nil {
		return err
	}
	return g.write("export-manifest.json", append(data, '\n'))
}

func scanAttachments(body string, fn func(adr.AttachmentRef)) {
	adr.WalkBodyAttachmentRefs(body, fn)
}
