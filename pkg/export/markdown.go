package export

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
	mermaid "github.com/zkrebbekx/go-mermaid"
	xhtml "golang.org/x/net/html"
)

// Heading is one rendered page heading.
type Heading struct {
	Level int
	ID    string
	Text  string
}

// MarkdownResult is rendered body HTML plus extracted navigation data.
type MarkdownResult struct {
	HTML      string
	Headings  []Heading
	PlainText string
}

// RenderContext supplies the page-specific parts of link rewriting.
type RenderContext struct {
	CurrentID   string
	CurrentSlug string
	Included    map[string]bool
	PageNames   map[string]string // UUID -> export HTML filename
	PageLinks   map[string]string // UUID -> export HTML filename with ?adr=<slug>
	Attachments map[string]bool   // relative attachment path -> exists
	// Print switches link rewriting to a merged, single-document layout:
	// internal ADR links become in-document anchors and attachment URLs come
	// from AttachmentURLs instead of relative files.
	Print bool
	// IDPrefix namespaces heading, author, fragment, and Mermaid IDs. Print
	// mode sets it to "print-<uuid>-" so merged ADR bodies never collide.
	IDPrefix string
	// AttachmentURLs maps a relative attachment path to a data URI in print
	// mode. Paths absent here are rendered as text without a destination.
	AttachmentURLs map[string]string
	Warnings       *[]Warning
}

// printSectionAnchor is the in-document anchor for an included ADR's section.
func printSectionAnchor(id string) string { return "print-" + id }

// printFragmentAnchor maps an author-supplied fragment to a namespaced one.
func printFragmentAnchor(targetID, anchor string) string {
	prefix := "print-" + targetID + "-"
	if strings.HasPrefix(anchor, "adr-") || strings.HasPrefix(anchor, "user-") {
		return "#" + prefix + anchor
	}
	return "#" + prefix + "adr-" + slugify(anchor)
}

// RenderMarkdown renders one ADR body and rewrites internal references.
func RenderMarkdown(body string, ctx RenderContext) (MarkdownResult, error) {
	p := parser.New(
		parser.WithExtensions(extension.NewGFMParser()),
		parser.WithAutoHeadingID(),
	)
	r := html.New(
		html.WithExtensions(extension.NewGFMHTMLRenderer()),
		html.WithUnsafe(),
	)
	source := []byte(body)
	doc := p.Parse(source)
	var raw strings.Builder
	if err := r.Render(&raw, source, doc); err != nil {
		return MarkdownResult{}, fmt.Errorf("render markdown: %w", err)
	}
	policy := sanitizerPolicy()
	sanitized := policy.Sanitize(raw.String())
	root, err := xhtml.Parse(strings.NewReader(sanitized))
	if err != nil {
		return MarkdownResult{}, fmt.Errorf("parse rendered markdown: %w", err)
	}
	idMap, headings := assignMarkdownIDs(root, ctx.IDPrefix)
	replaceMermaidBlocks(root, ctx)
	var text strings.Builder
	walkHTML(root, func(n *xhtml.Node, parent *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			if parent != nil && (parent.Data == "script" || parent.Data == "style") {
				return
			}
			text.WriteString(n.Data)
			text.WriteByte(' ')
			return
		case xhtml.ElementNode:
		}
		switch n.Data {
		case "a":
			href := attr(n, "href")
			if href == "" {
				return
			}
			if isExternal(href) {
				setAttr(n, "rel", "noopener noreferrer")
				return
			}
			if ref, ok := attachmentName(href); ok {
				key := ref.Path()
				if ctx.Print {
					if url := ctx.AttachmentURLs[key]; url != "" {
						setAttr(n, "href", url)
					} else {
						// A browser PDF cannot open non-image attachments and
						// over-limit images; keep the link text plus a note.
						removeAttr(n, "href")
						appendText(n, parent, fmt.Sprintf(" (attachment: %s)", key))
					}
					return
				}
				if ctx.Attachments[key] {
					setAttr(n, "href", key)
				} else {
					addWarning(ctx, Warning{Code: "missingAttachment", ADRID: ctx.CurrentID, Message: fmt.Sprintf("attachment %q is missing", key)})
				}
				return
			}
			target, anchor, ok := resolveLink(href)
			if ok && ctx.Included[target] {
				if ctx.Print {
					if anchor != "" && target == ctx.CurrentID {
						setAttr(n, "href", rewriteFragment("#"+anchor, idMap))
					} else if anchor != "" {
						setAttr(n, "href", printFragmentAnchor(target, anchor))
					} else {
						setAttr(n, "href", "#"+printSectionAnchor(target))
					}
					return
				}
				name := ctx.PageNames[target]
				if target == ctx.CurrentID {
					if anchor != "" {
						setAttr(n, "href", rewriteFragment("#"+anchor, idMap))
					} else {
						setAttr(n, "href", "?adr="+ctx.CurrentSlug)
					}
				} else if link := ctx.PageLinks[target]; link != "" {
					if anchor != "" {
						setAttr(n, "href", rewriteFragment("./"+link+"#"+anchor, idMap))
					} else {
						setAttr(n, "href", "./"+link)
					}
				} else if anchor != "" {
					setAttr(n, "href", rewriteFragment("./"+name+"#"+anchor, idMap))
				} else {
					setAttr(n, "href", "./"+name)
				}
				return
			}
			if strings.HasPrefix(href, "#") {
				setAttr(n, "href", rewriteFragment(href, idMap))
			}
			if ok || strings.HasPrefix(strings.ToLower(href), "adr://") {
				// Keep the link text but remove the dangling destination.
				unwrapNode(n, parent)
				addWarning(ctx, Warning{Code: "unresolvedReference", ADRID: ctx.CurrentID, Message: fmt.Sprintf("unresolved reference %q", href)})
			}
		case "img":
			src := attr(n, "src")
			if ref, ok := attachmentName(src); ok {
				key := ref.Path()
				if ctx.Print {
					if url := ctx.AttachmentURLs[key]; url != "" {
						setAttr(n, "src", url)
					} else {
						// Missing or over-limit images degrade to alt text; the
						// build pass already recorded the warning.
						alt := strings.TrimSpace(attr(n, "alt"))
						if alt == "" {
							alt = key
						}
						replaceNodeWithText(n, parent, alt)
					}
					return
				}
				if ctx.Attachments[key] {
					setAttr(n, "src", key)
				} else {
					addWarning(ctx, Warning{Code: "missingAttachment", ADRID: ctx.CurrentID, Message: fmt.Sprintf("attachment %q is missing", key)})
				}
			}
			setAttr(n, "loading", "lazy")
			setAttr(n, "decoding", "async")
		case "table":
			wrapTable(n, parent)
		}
	})
	var out strings.Builder
	// Render the body's children, not the parsed document wrapper: embedding
	// <html>/<head>/<body> inside a page or a print section is invalid HTML.
	bodyRoot := findElement(root, "body")
	if bodyRoot == nil {
		bodyRoot = root
	}
	for node := bodyRoot.FirstChild; node != nil; node = node.NextSibling {
		if err := xhtml.Render(&out, node); err != nil {
			return MarkdownResult{}, fmt.Errorf("render sanitized html: %w", err)
		}
	}
	plain := strings.Join(strings.Fields(text.String()), " ")
	if utf8.RuneCountInString(plain) > 20000 {
		runes := []rune(plain)
		plain = string(runes[:20000])
	}
	return MarkdownResult{HTML: out.String(), Headings: headings, PlainText: plain}, nil
}

const mermaidCodeLanguage = "language-mermaid"

// unsafeMermaidSVG is a defense-in-depth check for renderer output. The pure
// Go renderer escapes labels and rejects unsafe click targets, but author
// content must never be able to smuggle script or embedded content into the
// exported page.
var unsafeMermaidSVG = regexp.MustCompile(`(?i)<(script|foreignobject|iframe|object|embed)\b|\son[a-z]+\s*=|javascript:`)

// replaceMermaidBlocks turns Mermaid fenced code blocks into pre-rendered SVG
// figures. The fence is kept when rendering fails so the source stays readable.
// It runs after assignMarkdownIDs so the generated SVG keeps its internal
// marker and reference IDs intact.
func replaceMermaidBlocks(parent *xhtml.Node, ctx RenderContext) {
	nextDiagram := 0
	replaceMermaidBlocksIn(parent, ctx, &nextDiagram)
}

func replaceMermaidBlocksIn(parent *xhtml.Node, ctx RenderContext, nextDiagram *int) {
	for child := parent.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == xhtml.ElementNode && child.Data == "pre" {
			if source, ok := mermaidSource(child); ok {
				*nextDiagram = *nextDiagram + 1
				if figure, err := renderMermaidFigure(source, ctx.IDPrefix, *nextDiagram); err == nil {
					parent.InsertBefore(figure, child)
					parent.RemoveChild(child)
				} else {
					addWarning(ctx, Warning{
						Code:    "mermaidRenderFailed",
						ADRID:   ctx.CurrentID,
						Message: fmt.Sprintf("mermaid diagram could not be rendered: %v", err),
					})
				}
			}
		} else {
			replaceMermaidBlocksIn(child, ctx, nextDiagram)
		}
		child = next
	}
}

func mermaidSource(pre *xhtml.Node) (string, bool) {
	for child := pre.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != xhtml.ElementNode || child.Data != "code" {
			continue
		}
		for _, class := range strings.Fields(attr(child, "class")) {
			if strings.EqualFold(class, mermaidCodeLanguage) {
				return textOf(child), true
			}
		}
	}
	return "", false
}

func renderMermaidFigure(source, idPrefix string, diagram int) (*xhtml.Node, error) {
	svg, err := mermaid.Render(source)
	if err != nil {
		return nil, err
	}
	if unsafeMermaidSVG.Match(svg) {
		return nil, fmt.Errorf("renderer produced unsafe SVG")
	}
	doc, err := xhtml.Parse(bytes.NewReader(svg))
	if err != nil {
		return nil, fmt.Errorf("parse mermaid SVG: %w", err)
	}
	svgNode := findElement(doc, "svg")
	if svgNode == nil {
		return nil, fmt.Errorf("renderer produced no SVG")
	}
	if svgNode.Parent != nil {
		svgNode.Parent.RemoveChild(svgNode)
	}
	prefixSVGIDs(svgNode, fmt.Sprintf("%sdf-mermaid-%d", idPrefix, diagram))
	figure := &xhtml.Node{
		Type: xhtml.ElementNode,
		Data: "figure",
		Attr: []xhtml.Attribute{{Key: "class", Val: "df-mermaid"}},
	}
	figure.AppendChild(svgNode)
	return figure, nil
}

// prefixSVGIDs makes the renderer's internal IDs unique across diagrams and
// rewrites the references those IDs serve (markers, gradients, clips). The
// HTML ID namespacing pass has already run, so these IDs stay stable.
func prefixSVGIDs(root *xhtml.Node, prefix string) {
	ids := make(map[string]string)
	walkHTML(root, func(n, _ *xhtml.Node) {
		if n.Type != xhtml.ElementNode {
			return
		}
		old := attr(n, "id")
		if old == "" {
			return
		}
		mapped := prefix + "-" + old
		ids[old] = mapped
		setAttr(n, "id", mapped)
	})
	if len(ids) == 0 {
		return
	}
	walkHTML(root, func(n, _ *xhtml.Node) {
		if n.Type != xhtml.ElementNode {
			return
		}
		for i := range n.Attr {
			n.Attr[i].Val = rewriteSVGReferences(n.Attr[i].Val, ids)
		}
	})
}

func rewriteSVGReferences(value string, ids map[string]string) string {
	for old, mapped := range ids {
		value = strings.ReplaceAll(value, "url(#"+old+")", "url(#"+mapped+")")
		if value == "#"+old {
			value = "#" + mapped
		}
	}
	return value
}

func findElement(root *xhtml.Node, name string) *xhtml.Node {
	if root.Type == xhtml.ElementNode && root.Data == name {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findElement(child, name); found != nil {
			return found
		}
	}
	return nil
}

var reservedPageIDs = map[string]bool{
	"main": true, "adr-title": true, "ai-summary-heading": true,
	"refs-heading": true, "backlinks-heading": true,
}

// assignMarkdownIDs namespaces generated heading IDs with adr- and author IDs
// with user-, so body content can never collide with page chrome IDs. A
// non-empty prefix additionally namespaces every ID, which keeps merged print
// documents unique per ADR.
func assignMarkdownIDs(root *xhtml.Node, prefix string) (map[string]string, []Heading) {
	idMap := make(map[string]string)
	used := make(map[string]bool, len(reservedPageIDs))
	for id := range reservedPageIDs {
		used[id] = true
	}
	headings := make([]Heading, 0, 8)
	walkHTML(root, func(n, parent *xhtml.Node) {
		if n.Type != xhtml.ElementNode {
			return
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := int(n.Data[1] - '0')
			old := attr(n, "id")
			if old == "" {
				old = slugify(textOf(n))
			}
			base := prefix + "adr-" + slugify(old)
			id := uniqueID(base, used)
			setAttr(n, "id", id)
			if old != "" {
				idMap[old] = id
			}
			if level > 1 {
				headings = append(headings, Heading{Level: level, ID: id, Text: strings.TrimSpace(textOf(n))})
			}
		default:
			old := attr(n, "id")
			if old == "" {
				return
			}
			base := old
			if !strings.HasPrefix(base, "user-") {
				base = "user-" + slugify(old)
			}
			id := uniqueID(prefix+base, used)
			setAttr(n, "id", id)
			idMap[old] = id
		}
	})
	return idMap, headings
}

func rewriteFragment(href string, idMap map[string]string) string {
	idx := strings.IndexByte(href, '#')
	if idx < 0 {
		return href
	}
	fragment := href[idx+1:]
	if fragment == "" {
		return href
	}
	if mapped, ok := idMap[fragment]; ok {
		return href[:idx+1] + mapped
	}
	if strings.HasPrefix(fragment, "adr-") || strings.HasPrefix(fragment, "user-") {
		return href
	}
	return href[:idx+1] + "adr-" + slugify(fragment)
}

func sanitizerPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements(
		"p", "br", "strong", "em", "del", "s", "code", "pre", "blockquote",
		"ul", "ol", "li", "table", "thead", "tbody", "tr", "th", "td",
		"a", "img", "h1", "h2", "h3", "h4", "h5", "h6", "hr",
		"details", "summary", "kbd", "mark", "sub", "sup", "figure",
		"figcaption", "div", "span",
	)
	p.AllowAttrs("href", "title").OnElements("a")
	p.AllowAttrs("src", "alt", "title", "loading", "decoding").OnElements("img")
	p.AllowAttrs("class", "id").Globally()
	p.AllowStandardURLs()
	p.AllowURLSchemes("adr")
	p.AllowRelativeURLs(true)
	p.RequireNoFollowOnLinks(false)
	p.RequireParseableURLs(true)
	return p
}

func walkHTML(n *xhtml.Node, fn func(*xhtml.Node, *xhtml.Node)) {
	var walk func(*xhtml.Node, *xhtml.Node)
	walk = func(node, parent *xhtml.Node) {
		fn(node, parent)
		for child := node.FirstChild; child != nil; {
			next := child.NextSibling
			walk(child, node)
			child = next
		}
	}
	walk(n, nil)
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *xhtml.Node, key, value string) {
	for i := range n.Attr {
		if strings.EqualFold(n.Attr[i].Key, key) {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, xhtml.Attribute{Key: key, Val: value})
}

func removeAttr(n *xhtml.Node, key string) {
	for i := range n.Attr {
		if strings.EqualFold(n.Attr[i].Key, key) {
			n.Attr = append(n.Attr[:i], n.Attr[i+1:]...)
			return
		}
	}
}

// appendText inserts a text node after n when a parent exists.
func appendText(n, parent *xhtml.Node, text string) {
	if parent == nil {
		return
	}
	parent.InsertBefore(&xhtml.Node{Type: xhtml.TextNode, Data: text}, n.NextSibling)
}

// replaceNodeWithText swaps a node for escaped text content.
func replaceNodeWithText(n, parent *xhtml.Node, text string) {
	if parent == nil {
		return
	}
	parent.InsertBefore(&xhtml.Node{Type: xhtml.TextNode, Data: text}, n)
	parent.RemoveChild(n)
}

func textOf(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		if node.Type == xhtml.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func unwrapNode(n, parent *xhtml.Node) {
	if parent == nil {
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		parent.InsertBefore(c, n)
		c = next
	}
	parent.RemoveChild(n)
}

func wrapTable(n, parent *xhtml.Node) {
	if parent == nil {
		return
	}
	wrapper := &xhtml.Node{
		Type: xhtml.ElementNode,
		Data: "div",
		Attr: []xhtml.Attribute{
			{Key: "class", Val: "df-table-wrap"},
			{Key: "role", Val: "region"},
			{Key: "tabindex", Val: "0"},
			{Key: "aria-label", Val: "Table"},
		},
	}
	parent.InsertBefore(wrapper, n)
	parent.RemoveChild(n)
	wrapper.AppendChild(n)
}

func isExternal(href string) bool {
	lower := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "//")
}

func resolveLink(destination string) (string, string, bool) {
	d := strings.TrimSpace(destination)
	d = strings.Trim(d, "<>")
	anchor := ""
	if idx := strings.IndexByte(d, '#'); idx >= 0 {
		anchor = d[idx+1:]
		d = d[:idx]
	}
	if idx := strings.IndexByte(d, '?'); idx >= 0 {
		d = d[:idx]
	}
	lower := strings.ToLower(d)
	if d == "" || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "adr://attachment/") {
		return "", "", false
	}
	if ref, ok := adr.ParseAdrReference(d); ok {
		return ref.UUID, anchor, true
	}
	if ref, ok := adr.ParseAdrFilename(path.Base(d)); ok {
		return ref.UUID, anchor, true
	}
	return "", "", false
}

func attachmentName(destination string) (bodylinks.AttachmentRef, bool) {
	return bodylinks.ParseAttachmentRef(destination)
}

func slugify(value string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func uniqueID(id string, seen map[string]bool) string {
	id = slugify(id)
	if id == "" {
		id = "section"
	}
	base := id
	for i := 2; seen[id]; i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	seen[id] = true
	return id
}

func addWarning(ctx RenderContext, warning Warning) {
	if ctx.Warnings != nil {
		*ctx.Warnings = append(*ctx.Warnings, warning)
	}
}

// SortHeadings returns headings in document order (kept for callers that build
// a table of contents separately).
func SortHeadings(headings []Heading) []Heading {
	out := append([]Heading(nil), headings...)
	sort.SliceStable(out, func(i, j int) bool { return false })
	return out
}
