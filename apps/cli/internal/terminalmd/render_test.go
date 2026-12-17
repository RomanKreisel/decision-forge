package terminalmd

import (
	"strings"
	"testing"
)

func TestRenderFormatsCoreMarkdown(t *testing.T) {
	src := "# Title\n\nA **bold** and *soft* paragraph with [link](https://example.com).\n\n- one\n- two\n\n> quoted\n\n```go\nfmt.Println(\"hi\")\n```\n"
	got := Render(src, Options{Color: false})
	for _, want := range []string{"Title", "bold", "soft", "link (https://example.com)", "- one", "- two", "│ quoted", "fmt.Println"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b[") {
		t.Errorf("color=false output contains ANSI escapes: %q", got)
	}
}

func TestRenderSkipsHTMLAndShowsMermaidSource(t *testing.T) {
	src := "<div>hidden</div>\n\n```mermaid\nflowchart LR\n  A-->B\n```\n"
	got := Render(src, Options{Color: false})
	if strings.Contains(got, "hidden") {
		t.Errorf("raw HTML leaked into terminal output: %q", got)
	}
	if !strings.Contains(got, "flowchart LR") {
		t.Errorf("mermaid source missing: %q", got)
	}
}

func TestRenderColorAddsANSI(t *testing.T) {
	got := Render("# Title\n", Options{Color: true})
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("color=true output has no ANSI: %q", got)
	}
}

func TestRenderFormatsGFMTable(t *testing.T) {
	src := "| a | b |\n|---|---|\n| 1 | 2 |\n"
	got := Render(src, Options{Color: false})
	for _, want := range []string{"| a | b |", "| 1 | 2 |"} {
		if !strings.Contains(got, want) {
			t.Errorf("table output missing %q:\n%s", want, got)
		}
	}
}
