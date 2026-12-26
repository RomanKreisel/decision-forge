package export

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/llms"
)

type indexLink struct {
	ID string `json:"id"`
}

type indexRoleMember struct {
	Name   string `json:"name"`
	Email  string `json:"email,omitempty"`
	Stance string `json:"stance,omitempty"`
}

type indexADR struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	Status         string            `json:"status"`
	Date           string            `json:"date"`
	Notes          string            `json:"notes,omitempty"`
	DecisionMakers []indexRoleMember `json:"decision-makers,omitempty"`
	Consulted      []indexRoleMember `json:"consulted,omitempty"`
	Informed       []indexRoleMember `json:"informed,omitempty"`
	Summary        string            `json:"summary,omitempty"`
	SummaryIsAI    bool              `json:"summaryIsAIGenerated,omitempty"`
	SummaryLabel   string            `json:"summaryLabel,omitempty"`
	Labels         []string          `json:"labels,omitempty"`
	URL            string            `json:"url"`
	MarkdownURL    string            `json:"markdownUrl"`
	SupersededBy   *indexLink        `json:"supersededBy,omitempty"`
}

type indexDocument struct {
	SchemaVersion int `json:"schemaVersion"`
	Site          struct {
		Title    string `json:"title"`
		Language string `json:"language"`
		BaseURL  string `json:"baseUrl,omitempty"`
	} `json:"site"`
	GeneratedAt string     `json:"generatedAt"`
	ADRs        []indexADR `json:"adrs"`
}

func summaryLabel(hasSummary bool, language string) string {
	if !hasSummary {
		return ""
	}
	return labels(language)["aiBadge"]
}

func indexRoleMembers(members []adr.RoleMember) []indexRoleMember {
	if len(members) == 0 {
		return nil
	}
	out := make([]indexRoleMember, 0, len(members))
	for _, member := range members {
		out = append(out, indexRoleMember{Name: member.Name, Email: member.Email, Stance: member.Stance})
	}
	return out
}

func (g *generator) writeMachine(pages []*adrPage, pageNames map[string]string) error {
	doc := indexDocument{SchemaVersion: 1, GeneratedAt: g.generatedAt().UTC().Format(time.RFC3339)}
	doc.Site.Title = g.opts.Title
	doc.Site.Language = g.opts.Language
	doc.Site.BaseURL = strings.TrimRight(g.opts.BaseURL, "/")
	for _, p := range pages {
		item := indexADR{
			ID: p.ID, Title: p.Title, Status: p.Status, Date: p.Date,
			Notes: p.Notes, Summary: p.Summary,
			SummaryIsAI: p.HasSummary, SummaryLabel: summaryLabel(p.HasSummary, g.opts.Language),
			Labels:         labelNames(p.Labels),
			DecisionMakers: indexRoleMembers(p.DecisionMakers),
			Consulted:      indexRoleMembers(p.Consulted),
			Informed:       indexRoleMembers(p.Informed),
			URL:            "adr/" + p.HTMLName + "?adr=" + p.Slug, MarkdownURL: "adr/" + p.MarkdownName,
		}
		if p.SupersededBy != nil {
			item.SupersededBy = &indexLink{ID: p.SupersededBy.ID}
		}
		doc.ADRs = append(doc.ADRs, item)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := g.write("index.json", append(data, '\n')); err != nil {
		return err
	}

	groups := make([]llms.Group, 0, len(StatusOrder))
	for _, group := range groupPages(pages) {
		entries := make([]llms.Entry, 0, len(group.Items))
		for _, p := range group.Items {
			entries = append(entries, llms.Entry{
				Title:  p.Title,
				Link:   "adr/" + p.MarkdownName,
				Date:   p.Date,
				Labels: llms.OrderLabels(labelNames(p.Labels), g.input.LabelOrder),
			})
		}
		groups = append(groups, llms.Group{
			Heading: labels(g.opts.Language)["status."+group.Status],
			Entries: entries,
		})
	}
	infoLine := fmt.Sprintf("%d decisions exported from DecisionForge on %s.", len(pages), g.generatedAt().UTC().Format("2006-01-02"))
	llmsData := llms.Render(llms.Options{Title: g.opts.Title, InfoLines: []string{infoLine}, Groups: groups})
	if err := g.write("llms.txt", llmsData); err != nil {
		return err
	}

	var full strings.Builder
	for _, p := range pages {
		source := g.sourcePath(p.ID)
		data, err := fsutil.ReadCorpusFileWithinRoot(g.input.AdrDir, source)
		if err != nil {
			g.warnings = append(g.warnings, Warning{Code: "missingSource", ADRID: p.ID, Message: fmt.Sprintf("read source for llms-full: %s", sourceErrorDetail(err))})
			continue
		}
		full.WriteString("---\n\n")
		full.Write(data)
		full.WriteString("\n\n")
	}
	if err := g.write("llms-full.txt", []byte(full.String())); err != nil {
		return err
	}

	if g.opts.BaseURL != "" {
		base := strings.TrimRight(g.opts.BaseURL, "/")
		var sitemap strings.Builder
		sitemap.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
		sitemap.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
		fmt.Fprintf(&sitemap, "  <url><loc>%s/</loc></url>\n", escapeXML(base))
		for _, p := range pages {
			fmt.Fprintf(&sitemap, "  <url><loc>%s/adr/%s</loc><lastmod>%s</lastmod></url>\n", escapeXML(base), escapeXML(p.HTMLName), escapeXML(p.Date))
		}
		sitemap.WriteString("</urlset>\n")
		if err := g.write("sitemap.xml", []byte(sitemap.String())); err != nil {
			return err
		}
		robots := "User-agent: *\nAllow: /\nSitemap: " + base + "/sitemap.xml\n"
		if err := g.write("robots.txt", []byte(robots)); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) sourcePath(id string) string {
	if p := g.input.Paths[id]; p != "" {
		return p
	}
	for _, a := range g.input.ADRs {
		if a != nil && a.Frontmatter.ID == id {
			return filepath.Join(g.input.AdrDir, adr.CanonicalFilename(a))
		}
	}
	return filepath.Join(g.input.AdrDir, id+".md")
}

func groupPages(pages []*adrPage) []statusGroup {
	groups := make([]statusGroup, 0, len(StatusOrder))
	for _, status := range StatusOrder {
		var items []*adrPage
		for _, p := range pages {
			if p.Status == status {
				items = append(items, p)
			}
		}
		if len(items) > 0 {
			groups = append(groups, statusGroup{Status: status, Items: items})
		}
	}
	return groups
}

func escapeXML(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(value)
}
