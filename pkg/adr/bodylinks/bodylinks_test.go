package bodylinks

import (
	"slices"
	"strings"
	"testing"
)

const (
	uuidA = "11111111-1111-4111-8111-111111111111"
	uuidB = "22222222-2222-4222-8222-222222222222"
)

type fakeLookup map[string]string // uuid -> current kebab slug

func (f fakeLookup) ResolveUUID(uuid string) (string, bool) {
	slug, ok := f[uuid]
	return slug, ok
}

func (f fakeLookup) ResolveFilename(filename string) bool {
	return false
}

func (f fakeLookup) CurrentFilenameForUUID(uuid string) (string, string, bool) {
	slug, ok := f[uuid]
	if !ok {
		return "", "", false
	}
	return slug + "_" + uuid + ".md", slug, true
}

func replaceAll(dest string) (string, bool) {
	if dest == "" {
		return dest, false
	}
	return "REPLACED", true
}

func TestWalk_PreservesTitlesAndBrackets(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "inline with title",
			body: `[text](old_` + uuidA + `.md "the title")`,
			want: `[text](REPLACED "the title")`,
		},
		{
			name: "inline with single-quoted title",
			body: `[text](old_` + uuidA + `.md 'the title')`,
			want: `[text](REPLACED 'the title')`,
		},
		{
			name: "angle-bracketed destination",
			body: `[text](<old_` + uuidA + `.md>)`,
			want: `[text](<REPLACED>)`,
		},
		{
			name: "reference definition",
			body: `[text]: old_` + uuidA + `.md`,
			want: `[text]: REPLACED`,
		},
		{
			name: "autolink",
			body: `<old_` + uuidA + `.md>`,
			want: `<REPLACED>`,
		},
		{
			name: "http autolink",
			body: `<http://127.0.0.1:59792/adrs/` + uuidA + `_local-ai-settings>`,
			want: `<REPLACED>`,
		},
		{
			name: "https autolink",
			body: `<https://example.com/adrs/` + uuidA + `>`,
			want: `<REPLACED>`,
		},
		{
			name: "protocol-relative autolink",
			body: `<//static.example.com/adr/` + uuidA + `.html>`,
			want: `<REPLACED>`,
		},
		{
			name: "html tag is not an autolink",
			body: `<span>`,
			want: `<span>`,
		},
		{
			name: "mailto autolink is ignored",
			body: `<mailto:user@example.com>`,
			want: `<mailto:user@example.com>`,
		},
		{
			name: "multiple links on one line",
			body: `[a](old_` + uuidA + `.md) and [b](old_` + uuidB + `.md)`,
			want: `[a](REPLACED) and [b](REPLACED)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Walk(tt.body, func(m LinkMatch) (string, bool) { return replaceAll(m.Destination) }); got != tt.want {
				t.Errorf("Walk() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWalk_SkipsFencedBlocks(t *testing.T) {
	body := "before [a](old_" + uuidA + ".md)\n```md\n[a](old_" + uuidA + ".md)\n```\nafter [b](old_" + uuidB + ".md)\n"
	want := "before [a](REPLACED)\n```md\n[a](old_" + uuidA + ".md)\n```\nafter [b](REPLACED)\n"
	got := Walk(body, func(m LinkMatch) (string, bool) { return replaceAll(m.Destination) })
	if got != want {
		t.Errorf("Walk() = %q, want %q", got, want)
	}
}

func TestWalk_NoopIsByteIdentical(t *testing.T) {
	body := "# Title\r\n\r\n[a](old_" + uuidA + `.md "t")` + "\r\n\n<old_" + uuidB + ".md>\n"
	got := Walk(body, func(m LinkMatch) (string, bool) { return m.Destination, false })
	if got != body {
		t.Errorf("Walk() = %q, want the input unchanged", got)
	}
}

func TestCanonicalize(t *testing.T) {
	lookup := fakeLookup{uuidA: "current-title"}
	body := "See [a](stale_" + uuidA + `.md "title") and [ext](https://example.com/a.md) and [b](` + uuidB + ".md).\n"
	want := "See [a](adr://" + uuidA + `/current-title.md "title") and [ext](https://example.com/a.md) and [b](` + uuidB + ".md).\n"
	if got := Canonicalize(body, lookup); got != want {
		t.Errorf("Canonicalize() = %q, want %q", got, want)
	}
}

func TestRelativize(t *testing.T) {
	lookup := fakeLookup{uuidA: "current-title"}
	body := "See [a](adr://" + uuidA + "/stale.md) and [b](adr://" + uuidB + "/missing.md) and [att](adr://attachment/" + uuidA + "/x.png).\n"
	want := "See [a](current-title_" + uuidA + ".md) and [b](adr://" + uuidB + "/missing.md) and [att](attachments/" + uuidA + "/x.png).\n"
	if got := Relativize(body, lookup); got != want {
		t.Errorf("Relativize() = %q, want %q", got, want)
	}
}

func TestAdapter_ImplementsFunctions(t *testing.T) {
	lookup := fakeLookup{uuidA: "slug"}
	var adapter Adapter
	body := "[x](x_" + uuidA + ".md)"
	if got, want := adapter.Canonicalize(body, lookup), "[x](adr://"+uuidA+"/slug.md)"; got != want {
		t.Errorf("Canonicalize() = %q, want %q", got, want)
	}
	if got, want := adapter.Relativize("[x](adr://"+uuidA+"/stale.md)", lookup), "[x](slug_"+uuidA+".md)"; got != want {
		t.Errorf("Relativize() = %q, want %q", got, want)
	}
}

func TestRelativize_AttachmentReferences(t *testing.T) {
	body := "![diagram](adr://attachment/" + uuidA + "/diagram.png)\n"
	want := "![diagram](attachments/" + uuidA + "/diagram.png)\n"
	if got := Relativize(body, fakeLookup{}); got != want {
		t.Errorf("Relativize() = %q, want %q", got, want)
	}
}

func TestCanonicalize_AttachmentReferences(t *testing.T) {
	body := "![diagram](attachments/" + uuidA + "/diagram.png)\n"
	want := "![diagram](adr://attachment/" + uuidA + "/diagram.png)\n"
	if got := Canonicalize(body, fakeLookup{}); got != want {
		t.Errorf("Canonicalize() = %q, want %q", got, want)
	}
}

func TestParseAttachmentRef(t *testing.T) {
	valid := []string{
		"attachments/" + uuidA + "/diagram.png",
		"adr://attachment/" + uuidA + "/diagram.png",
	}
	for _, dest := range valid {
		ref, ok := ParseAttachmentRef(dest)
		if !ok || ref.Owner != uuidA || ref.Name != "diagram.png" {
			t.Errorf("ParseAttachmentRef(%q) = %+v, %v", dest, ref, ok)
		}
	}
	invalid := []string{
		"attachments/diagram_" + uuidA + ".png",
		"adr://attachment/diagram.png",
		"attachments/" + uuidA + "/../secret.png",
		"attachments/" + uuidA + "/nested/file.png",
		"attachments/not-a-uuid/diagram.png",
	}
	for _, dest := range invalid {
		if _, ok := ParseAttachmentRef(dest); ok {
			t.Errorf("ParseAttachmentRef(%q) accepted an invalid destination", dest)
		}
	}
}

func TestWebURLUUIDs(t *testing.T) {
	tests := []struct {
		name string
		dest string
		want []string
	}{
		{
			name: "spa read route",
			dest: "http://127.0.0.1:59792/adrs/" + uuidA + "_local-ai-settings",
			want: []string{uuidA},
		},
		{
			name: "spa edit route",
			dest: "/adrs/" + uuidA + "_local-ai-settings/edit",
			want: []string{uuidA},
		},
		{
			name: "static export permalink",
			dest: "https://adr.example.com/adr/" + uuidA + ".html?adr=local-ai-settings",
			want: []string{uuidA},
		},
		{
			name: "protocol relative",
			dest: "//static.example.com/adr/" + uuidA + ".html",
			want: []string{uuidA},
		},
		{
			name: "uppercase uuid",
			dest: "https://adr.example.com/adr/" + strings.ToUpper(uuidA) + ".html",
			want: []string{uuidA},
		},
		{
			name: "percent-encoded uuid hyphens",
			dest: "https://adr.example.com/adr/" + strings.ReplaceAll(uuidA, "-", "%2D") + ".html",
			want: []string{uuidA},
		},
		{
			name: "relative filename is the correct disk form",
			dest: "local-ai-settings_" + uuidA + ".md",
			want: nil,
		},
		{
			name: "adr reference",
			dest: "adr://" + uuidA + "/local-ai-settings.md",
			want: nil,
		},
		{
			name: "static export attachment",
			dest: "https://adr.example.com/adr/attachments/diagram_" + uuidA + ".png",
			want: nil,
		},
		{
			name: "api attachment download",
			dest: "https://adr.example.com/api/adrs/" + uuidA + "/attachments/diagram_" + uuidA + ".png",
			want: nil,
		},
		{
			name: "root-relative attachment",
			dest: "/attachments/diagram_" + uuidA + ".png",
			want: nil,
		},
		{
			name: "attachment base name names another corpus ADR",
			dest: "https://adr.example.com/adr/attachments/diagram_" + uuidB + "_" + uuidA + ".png",
			want: nil,
		},
		{
			name: "foreign uuid is still a candidate",
			dest: "https://other.example.com/adrs/" + uuidB + "_foreign",
			want: []string{uuidB},
		},
		{
			name: "two candidates",
			dest: "https://example.com/compare?left=" + uuidA + "&right=" + uuidB,
			want: []string{uuidA, uuidB},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WebURLUUIDs(tt.dest); !slices.Equal(got, tt.want) {
				t.Errorf("WebURLUUIDs(%q) = %v, want %v", tt.dest, got, tt.want)
			}
		})
	}
}

func TestCanonicalize_WebSelfReferences(t *testing.T) {
	lookup := fakeLookup{uuidA: "current-title", uuidB: "other-title"}
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "spa read route",
			body: "[x](http://127.0.0.1:59792/adrs/" + uuidA + "_local-ai-settings)",
			want: "[x](adr://" + uuidA + "/current-title.md)",
		},
		{
			name: "static export permalink",
			body: "[x](https://adr.example.com/adr/" + uuidA + ".html?adr=local-ai-settings)",
			want: "[x](adr://" + uuidA + "/current-title.md)",
		},
		{
			name: "root relative",
			body: "[x](/adrs/" + uuidA + "_local-ai-settings)",
			want: "[x](adr://" + uuidA + "/current-title.md)",
		},
		{
			name: "protocol relative",
			body: "[x](//adr.example.com/adrs/" + uuidA + "_local-ai-settings/edit)",
			want: "[x](adr://" + uuidA + "/current-title.md)",
		},
		{
			name: "fragment is preserved",
			body: "[x](https://adr.example.com/adr/" + uuidA + ".html#decision)",
			want: "[x](adr://" + uuidA + "/current-title.md#decision)",
		},
		{
			name: "relative filename fragment is preserved",
			body: "[x](stale_" + uuidA + ".md#decision)",
			want: "[x](adr://" + uuidA + "/current-title.md#decision)",
		},
		{
			name: "foreign uuid is unchanged",
			body: "[x](https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign)",
			want: "[x](https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign)",
		},
		{
			name: "attachment is unchanged",
			body: "![d](https://adr.example.com/adr/attachments/diagram_" + uuidA + ".png)",
			want: "![d](https://adr.example.com/adr/attachments/diagram_" + uuidA + ".png)",
		},
		{
			name: "two corpus uuids are unchanged",
			body: "[x](https://example.com/compare?left=" + uuidA + "&right=" + uuidB + ")",
			want: "[x](https://example.com/compare?left=" + uuidA + "&right=" + uuidB + ")",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Canonicalize(tt.body, lookup); got != tt.want {
				t.Errorf("Canonicalize() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRelativize_WebSelfReferences(t *testing.T) {
	lookup := fakeLookup{uuidA: "current-title", uuidB: "other-title"}
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "spa read route",
			body: "[x](http://127.0.0.1:59792/adrs/" + uuidA + "_local-ai-settings)",
			want: "[x](current-title_" + uuidA + ".md)",
		},
		{
			name: "static export permalink",
			body: "[x](https://adr.example.com/adr/" + uuidA + ".html?adr=local-ai-settings)",
			want: "[x](current-title_" + uuidA + ".md)",
		},
		{
			name: "root relative",
			body: "[x](/adrs/" + uuidA + "_local-ai-settings)",
			want: "[x](current-title_" + uuidA + ".md)",
		},
		{
			name: "protocol relative",
			body: "[x](//adr.example.com/adrs/" + uuidA + "_local-ai-settings/edit)",
			want: "[x](current-title_" + uuidA + ".md)",
		},
		{
			name: "fragment is preserved",
			body: "[x](https://adr.example.com/adr/" + uuidA + ".html#decision)",
			want: "[x](current-title_" + uuidA + ".md#decision)",
		},
		{
			name: "adr reference fragment is preserved",
			body: "[x](adr://" + uuidA + "/stale.md#decision)",
			want: "[x](current-title_" + uuidA + ".md#decision)",
		},
		{
			name: "foreign uuid is unchanged",
			body: "[x](https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign)",
			want: "[x](https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign)",
		},
		{
			name: "attachment is unchanged",
			body: "![d](https://adr.example.com/adr/attachments/diagram_" + uuidA + ".png)",
			want: "![d](https://adr.example.com/adr/attachments/diagram_" + uuidA + ".png)",
		},
		{
			name: "two corpus uuids are unchanged",
			body: "[x](https://example.com/compare?left=" + uuidA + "&right=" + uuidB + ")",
			want: "[x](https://example.com/compare?left=" + uuidA + "&right=" + uuidB + ")",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Relativize(tt.body, lookup); got != tt.want {
				t.Errorf("Relativize() = %q, want %q", got, tt.want)
			}
		})
	}
}
