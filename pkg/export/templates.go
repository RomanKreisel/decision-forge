package export

const layoutTemplate = `
{{define "head"}}<!doctype html>
<html lang="{{.Language}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'self' file:; script-src 'self' file:; img-src 'self' data: file:; font-src 'self' file:; base-uri 'none'; form-action 'none'; object-src 'none'">
  <title>{{if .Page}}{{.Page.Title}} · {{.Title}}{{else}}{{.Title}}{{end}}</title>
  {{if .Page}}<meta name="description" content="{{.Page.Meta}}">{{end}}
  <link rel="stylesheet" href="{{.Root}}assets/site.css">
  <link rel="icon" href="{{.Root}}assets/decision-forge.png" type="image/png">
  <link rel="alternate" type="application/json" href="{{.Root}}index.json">
  <link rel="alternate" type="text/plain" href="{{.Root}}llms.txt">
  {{if .Page}}<link rel="alternate" type="text/markdown" href="{{.Page.MarkdownName}}">
  {{if .BaseURL}}<link rel="canonical" href="{{.BaseURL}}/adr/{{.Page.HTMLName}}">{{end}}{{end}}
  {{if .Search}}<script defer src="{{.Root}}assets/site.js"></script>{{end}}
  <!-- Restyle: replace assets/site.css; class names are stable. -->
</head>
<body>
<a class="df-skip" href="#main">{{index .L "skip"}}</a>
{{end}}
{{define "header"}}<header class="df-site-header">
  <a class="df-brand" href="{{.Root}}index.html"><span class="df-brand-icon" aria-hidden="true"></span><span>DecisionForge</span></a>
  {{if .Page}}<nav class="df-site-nav" aria-label="{{index .L "all"}}">
    <a href="{{.Root}}index.html">{{index .L "all"}}</a>
  </nav>{{end}}
</header>{{end}}
{{define "footer"}}<footer class="df-site-footer">
  <p><span class="df-brand-icon df-brand-icon--footer" aria-hidden="true"></span> {{index .L "generatedBy"}} {{.Generated}}.</p>
  <p class="df-footer-machine"><span class="df-footer-label">{{index .L "machineReadable"}}:</span>
    <a href="{{.Root}}index.json">index.json</a> ·
    <a href="{{.Root}}llms.txt">llms.txt</a> ·
    <a href="{{.Root}}llms-full.txt">llms-full.txt</a>
    {{if .BaseURL}} · <a href="{{.Root}}sitemap.xml">sitemap.xml</a>{{end}}
  </p>
</footer>{{end}}
`

const indexTemplate = `
{{define "index"}}{{template "head" .}}
{{template "header" .}}
<main id="main" class="df-index">
  <header class="df-index-head">
    <h1>{{.Title}}</h1>
    <p>{{len .Included}} {{index .L "decisions"}}</p>
  </header>
  {{if .Search}}
  <form class="df-search" role="search" hidden>
    <label for="df-search-input">{{index .L "search"}}</label>
    <input id="df-search-input" type="search" autocomplete="off" placeholder="{{index .L "searchPlaceholder"}}">
    <p class="df-search-status" aria-live="polite"></p>
    <ul class="df-search-results" aria-live="polite"></ul>
  </form>
  <p class="df-search-fallback">{{index .L "searchFallback"}}</p>
  {{end}}
  <nav class="df-jump" aria-label="{{index .L "all"}}">
    {{range .Groups}}<a href="#status-{{.Status}}">{{.Label}} ({{len .Items}})</a>{{end}}
  </nav>
  {{range .Groups}}
  <section class="df-status-group" id="status-{{.Status}}" aria-labelledby="status-{{.Status}}-heading">
    <h2 id="status-{{.Status}}-heading">{{.Label}} <span class="df-count">{{len .Items}}</span></h2>
    <ol class="df-card-list">
      {{range .Items}}
      <li><article class="df-adr-card">
        <h3><a href="adr/{{.HTMLName}}?adr={{.Slug}}">{{.Title}}</a></h3>
        <p class="df-card-meta"><span class="df-status df-status-{{.Status}}">{{.StatusLabel}}</span> <time datetime="{{.Date}}">{{.Date}}</time> <code>{{.ID}}</code></p>
        {{if .HasSummary}}<p class="df-card-summary"><span class="df-badge">{{index $.L "aiBadge"}}</span> {{.Summary}}</p>{{end}}
        {{if .Labels}}<p class="df-labels">{{range .Labels}}<span class="df-label df-label--c{{.Slot}}">{{.Name}}</span>{{end}}</p>{{end}}
      </article></li>
      {{end}}
    </ol>
  </section>
  {{end}}
</main>
{{template "footer" .}}
</body>
</html>{{end}}
`

// printTemplate is one self-contained, print-ready document. It deliberately
// omits site navigation, breadcrumbs, permalinks, page tables of contents,
// source links, scripts, and the machine-readable footer.
const printTemplate = `<!doctype html>
<html lang="{{.Language}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; object-src 'none'; script-src 'none'">
  <title>{{.Title}}</title>
  <style>{{.CSS}}</style>
</head>
<body class="df-print">
<div class="df-print-toolbar" role="note">{{index .L "printHint"}}</div>
<main class="df-print-document">
  {{if gt (len .Included) 1}}<section class="df-print-cover">
    <h1>{{.Title}}</h1>
    <p>{{.Generated}} · {{len .Included}} {{index .L "decisions"}}</p>
    <h2>{{index .L "printCoverIndex"}}</h2>
    <ol class="df-print-index">
      {{range .Included}}<li><span class="df-status df-status-{{.Status}}">{{.StatusLabel}}</span> <time datetime="{{.Date}}">{{.Date}}</time> {{.Title}}</li>{{end}}
    </ol>
  </section>{{end}}
  {{range .Included}}
  <section class="df-print-adr" id="print-{{.ID}}">
    <article>
      <header class="df-adr-header">
        <h1>{{.Title}}</h1>
        <dl class="df-meta">
          <dt>{{index $.L "date"}}</dt><dd><time datetime="{{.Date}}">{{.Date}}</time></dd>
          <dt>{{index $.L "id"}}</dt><dd><code>{{.ID}}</code></dd>
          {{if .DecisionMakers}}<dt>{{index $.L "decision-makers"}}</dt><dd>{{range $i, $m := .DecisionMakers}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{if $m.Stance}} ({{index $.L (printf "stance.%s" $m.Stance)}}){{end}}{{end}}</dd>{{end}}
          {{if .Consulted}}<dt>{{index $.L "consulted"}}</dt><dd>{{range $i, $m := .Consulted}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{end}}</dd>{{end}}
          {{if .Informed}}<dt>{{index $.L "informed"}}</dt><dd>{{range $i, $m := .Informed}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{end}}</dd>{{end}}
          {{if .Notes}}<dt>{{index $.L "notes"}}</dt><dd>{{.Notes}}</dd>{{end}}
        </dl>
        {{if .Labels}}<p class="df-labels">{{range .Labels}}<span class="df-label df-label--c{{.Slot}}">{{.Name}}</span>{{end}}</p>{{end}}
        {{if .SupersededBy}}<p class="df-notice">{{index $.L "supersededBy"}} {{.SupersededBy.Title}}</p>{{end}}
      </header>
      {{if .HasSummary}}<aside class="df-ai-summary">
        <h2>{{index $.L "aiSummary"}} <span class="df-badge">{{index $.L "aiBadge"}}</span></h2>
        <p>{{.Summary}}</p>
        <p class="df-disclaimer">{{index $.L "aiDisclaimer"}}</p>
      </aside>{{end}}
      <div class="df-adr-body">{{.Body}}</div>
    </article>
  </section>
  {{end}}
</main>
<footer class="df-site-footer">
  <p>{{index .L "generatedBy"}} {{.Generated}}.</p>
</footer>
</body>
</html>
`

const adrTemplate = `
{{define "adr"}}{{template "head" .}}
{{template "header" .}}
<main id="main" class="df-adr">
  <nav class="df-breadcrumb" aria-label="Breadcrumb"><a href="{{.Root}}index.html">{{index .L "all"}}</a> / <span>{{.Page.Title}}</span></nav>
  <article>
    <header class="df-adr-header">
      <h1>{{.Page.Title}}</h1>
      <dl class="df-meta">
        <dt>{{index .L "date"}}</dt><dd><time datetime="{{.Page.Date}}">{{.Page.Date}}</time></dd>
        <dt>{{index .L "id"}}</dt><dd><code>{{.Page.ID}}</code></dd>
        {{if .Page.DecisionMakers}}<dt>{{index .L "decision-makers"}}</dt><dd>{{range $i, $m := .Page.DecisionMakers}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{if $m.Stance}} ({{index $.L (printf "stance.%s" $m.Stance)}}){{end}}{{end}}</dd>{{end}}
        {{if .Page.Consulted}}<dt>{{index .L "consulted"}}</dt><dd>{{range $i, $m := .Page.Consulted}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{end}}</dd>{{end}}
        {{if .Page.Informed}}<dt>{{index .L "informed"}}</dt><dd>{{range $i, $m := .Page.Informed}}{{if $i}}, {{end}}{{if $m.Email}}<a href="mailto:{{$m.Email}}">{{$m.Name}}</a>{{else}}{{$m.Name}}{{end}}{{end}}</dd>{{end}}
      </dl>
      {{if .Page.Labels}}<p class="df-labels">{{range .Page.Labels}}<span class="df-label df-label--c{{.Slot}}">{{.Name}}</span>{{end}}</p>{{end}}
      <div class="df-permalink" data-testid="adr-permalink">
        <span class="df-permalink-label">{{index .L "permalink"}}:</span>
        <a href="{{.Page.Permalink}}">{{.Page.PermalinkDisplay}}</a>
        <button type="button" class="df-copy" hidden data-df-copy="{{.Page.Permalink}}" data-df-copied="{{index .L "copied"}}">{{index .L "copy"}}</button>
        <span class="df-copy-status" aria-live="polite"></span>
      </div>
      {{if .Page.SupersededBy}}<p class="df-notice">{{index .L "supersededBy"}} <a href="{{.Page.SupersededBy.Href}}">{{.Page.SupersededBy.Title}}</a></p>{{end}}
    </header>
    {{if .Page.HasSummary}}<details class="df-ai-summary" data-testid="adr-ai-summary" open>
      <summary id="ai-summary-heading">{{index .L "aiSummary"}} <span class="df-badge"><span class="df-sparkle" aria-hidden="true">✨</span> {{index .L "aiBadge"}}</span></summary>
      <div class="df-ai-summary-body">
        <p>{{.Page.Summary}}</p>
        <p class="df-disclaimer">{{index .L "aiDisclaimer"}}</p>
      </div>
    </details>{{end}}
    {{if .Page.Headings}}<details class="df-toc" data-testid="adr-toc">
      <summary>{{index .L "onThisPage"}}</summary>
      <nav aria-label="{{index .L "onThisPage"}}">
        <ul>{{range .Page.Headings}}{{if eq .Level 2}}<li><a href="#{{.ID}}">{{.Text}}</a></li>{{else if eq .Level 3}}<li class="df-toc-sub"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}{{end}}</ul>
      </nav>
    </details>{{end}}
    <div class="df-adr-body">{{.Page.Body}}</div>
    <p class="df-source-link"><a href="{{.Page.MarkdownName}}">{{index .L "markdown"}}</a></p>
  </article>
</main>
{{template "footer" .}}
</body>
</html>{{end}}
`
