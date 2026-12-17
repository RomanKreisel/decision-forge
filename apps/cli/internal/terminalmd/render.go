// Package terminalmd renders the subset of Markdown that is useful in a
// terminal. It is deliberately small: headings, paragraphs, emphasis, code,
// lists, blockquotes, links, images, rules, and GFM tables. Rich constructs
// such as Mermaid and raw HTML degrade to source or are skipped.
package terminalmd

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extensionast "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/parser"
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	italic = "\x1b[3m"
	cyan   = "\x1b[36m"
	yellow = "\x1b[33m"
)

// Options controls one render.
type Options struct {
	Color bool
}

// Render turns Markdown source into terminal text. With Color false the
// result contains no ANSI escapes, which keeps piped output and tests stable.
func Render(src string, opts Options) string {
	p := parser.New(parser.WithExtensions(extension.NewGFMParser()))
	source := []byte(src)
	doc := p.Parse(source)
	r := &renderer{source: source, color: opts.Color}
	r.blocks(doc)
	return strings.TrimRight(r.b.String(), "\n") + "\n"
}

type renderer struct {
	source    []byte
	color     bool
	b         strings.Builder
	listDepth int
}

func (r *renderer) paint(code, value string) string {
	if !r.color || value == "" {
		return value
	}
	return code + value + reset
}

func (r *renderer) newline(count int) {
	current := r.b.String()
	trailing := 0
	for i := len(current) - 1; i >= 0 && current[i] == '\n'; i-- {
		trailing++
	}
	for trailing < count {
		r.b.WriteByte('\n')
		trailing++
	}
}

func (r *renderer) blocks(parent ast.Node) {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		switch n := node.(type) {
		case *ast.Document:
			r.blocks(n)
		case *ast.Heading:
			r.heading(n)
		case *ast.Paragraph:
			r.paragraph(n)
		case *ast.List:
			r.list(n)
		case *ast.Blockquote:
			r.blockquote(n)
		case *ast.CodeBlock:
			r.code(n)
		case *ast.ThematicBreak:
			r.newline(1)
			r.b.WriteString(r.paint(dim, strings.Repeat("─", 48)))
			r.b.WriteString("\n\n")
		case *extensionast.Table:
			r.table(n)
		case *ast.HTMLBlock, *ast.RawHTML:
			// Terminal output must not interpret raw HTML.
		default:
			r.blocks(n)
		}
	}
}

func (r *renderer) heading(n *ast.Heading) {
	text := r.inlineString(n)
	if strings.TrimSpace(text) == "" {
		return
	}
	r.newline(1)
	style := bold + cyan
	if n.Level >= 3 {
		style = bold
	}
	r.b.WriteString(r.paint(style, text))
	r.b.WriteString("\n\n")
}

func (r *renderer) paragraph(n ast.Node) {
	text := r.inlineString(n)
	if strings.TrimSpace(text) == "" {
		return
	}
	r.b.WriteString(text)
	r.b.WriteString("\n\n")
}

func (r *renderer) list(n *ast.List) {
	r.newline(1)
	ordered := n.IsOrdered()
	index := n.Start
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		marker := "- "
		if ordered {
			marker = fmt.Sprintf("%d. ", index)
			index++
		}
		r.b.WriteString(strings.Repeat("  ", r.listDepth))
		r.b.WriteString(marker)
		r.listDepth++
		first := true
		for child := item.FirstChild(); child != nil; child = child.NextSibling() {
			if first {
				switch c := child.(type) {
				case *ast.Paragraph:
					r.b.WriteString(r.inlineString(c))
					r.b.WriteByte('\n')
				default:
					r.blocks(child)
				}
				first = false
				continue
			}
			r.blocks(child)
		}
		r.listDepth--
	}
	r.b.WriteByte('\n')
}

func (r *renderer) blockquote(n *ast.Blockquote) {
	sub := &renderer{source: r.source, color: r.color, listDepth: r.listDepth}
	sub.blocks(n)
	lines := strings.Split(strings.TrimRight(sub.b.String(), "\n"), "\n")
	r.newline(1)
	for _, line := range lines {
		r.b.WriteString(r.paint(dim, "│ "))
		r.b.WriteString(line)
		r.b.WriteByte('\n')
	}
	r.b.WriteByte('\n')
}

func (r *renderer) code(n *ast.CodeBlock) {
	r.newline(1)
	if lang, ok := n.Language(r.source); ok {
		if lang = strings.TrimSpace(lang); lang != "" {
			r.b.WriteString(r.paint(dim, lang))
			r.b.WriteByte('\n')
		}
	}
	for _, segment := range n.Value.Segments() {
		r.b.WriteString(r.paint(dim, "    "+strings.TrimRight(segment.Str(r.source), "\n")))
		r.b.WriteByte('\n')
	}
	r.b.WriteByte('\n')
}

func (r *renderer) table(n *extensionast.Table) {
	r.newline(1)
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		switch row := child.(type) {
		case *extensionast.TableHeader:
			r.tableRow(row, true)
		case *extensionast.TableBody:
			for bodyRow := row.FirstChild(); bodyRow != nil; bodyRow = bodyRow.NextSibling() {
				if tr, ok := bodyRow.(*extensionast.TableRow); ok {
					r.tableRow(tr, false)
				}
			}
		case *extensionast.TableRow:
			r.tableRow(row, false)
		}
	}
	r.b.WriteByte('\n')
}

func (r *renderer) tableRow(row ast.Node, header bool) {
	cells := make([]string, 0, 4)
	for child := row.FirstChild(); child != nil; child = child.NextSibling() {
		if _, ok := child.(*extensionast.TableCell); !ok {
			continue
		}
		value := r.inlineString(child)
		if header {
			value = r.paint(bold, value)
		}
		cells = append(cells, value)
	}
	r.b.WriteString("| ")
	r.b.WriteString(strings.Join(cells, " | "))
	r.b.WriteString(" |\n")
}

func (r *renderer) inlineString(parent ast.Node) string {
	var out strings.Builder
	r.inline(parent, &out)
	return strings.TrimSpace(out.String())
}

func (r *renderer) inline(parent ast.Node, out *strings.Builder) {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		switch n := node.(type) {
		case *ast.Text:
			out.WriteString(n.Value.Value(r.source))
			if n.HardLineBreak() || n.SoftLineBreak() {
				out.WriteByte('\n')
			}
		case *ast.Emphasis:
			out.WriteString(r.paint(italic, r.inlineString(n)))
		case *ast.Strong:
			out.WriteString(r.paint(bold, r.inlineString(n)))
		case *ast.CodeSpan:
			out.WriteString(r.paint(cyan, n.Value.Value(r.source)))
		case *ast.Link:
			label := r.inlineString(n)
			destination := strings.TrimSpace(n.Destination.Value(r.source))
			if destination == "" || destination == label {
				out.WriteString(label)
			} else {
				out.WriteString(label)
				out.WriteString(r.paint(dim, " ("+destination+")"))
			}
		case *ast.AutoLink:
			url := strings.TrimSpace(n.Destination.Value(r.source))
			out.WriteString(url)
		case *ast.Image:
			label := r.inlineString(n)
			destination := strings.TrimSpace(n.Destination.Value(r.source))
			out.WriteString("image: " + label)
			if destination != "" {
				out.WriteString(r.paint(dim, " ("+destination+")"))
			}
		case *ast.RawHTML:
			// Skip inline HTML.
		default:
			r.inline(n, out)
		}
	}
}
