# Static ADR site export

`dfcli export site` turns the ADR corpus into a self-contained static website.
The same generator backs the `/export` page in the local web UI.

## Before you publish

The export is public and unauthenticated. It contains the selected ADRs,
including frontmatter notes, project-defined labels, role names, emails, and
optional decision-maker stances. Treat it like any other public documentation: review it for internal
architecture details, credentials or tokens, personal data, and material that
could help an attack or a social-engineering attempt. Serving the files behind
your own authentication is the only access control.

## CLI

```bash
# Accepted ADRs only (the default)
dfcli export site --out public/adr

# Every status
dfcli export site --out public/adr --status all

# Accepted plus one proposed ADR
dfcli export site --out public/adr --include <proposed-uuid>

# Exactly these ADRs (plus their reference closure)
dfcli export site --out public/adr --only --include <a> --include <b>

# Reproducible release output without AI summaries
dfcli export site --out public/adr --summaries off
```

Useful options:

| Flag | Meaning |
| --- | --- |
| `--out` | Output directory (required) |
| `--status` | Status seeds: `accepted` (default), `all`, or a comma list |
| `--include` / `--exclude` | Add or remove individual seeds; a referenced ADR cannot be excluded |
| `--only` | Use exactly the `--include` set |
| `--summaries` | `off`, `auto` (default), or `require` |
| `--no-summary-cache` | Generate summaries without writing sidecar cache files |
| `--title`, `--lang` | Site title and chrome language (`en`/`de`) |
| `--no-javascript` | Omit all JavaScript (search, permalink copy button); the site remains fully readable |
| `--base-url` | Absolute URL for `sitemap.xml` and `robots.txt` |
| `--force` | Replace a previous managed export |
| `--dry-run`, `--json` | Print the selection or a machine-readable result |

`--strict` is not an exporter flag. Validate the corpus separately with
`dfcli adr lint --strict`.

### AI summaries

- `off` never reads or generates summaries.
- `auto` uses current cached sidecars for all selected ADRs; otherwise it
  generates missing ones when a provider is available. If generation fails it
  publishes without summaries and records a warning. It never publishes a
  partial set.
- `require` fails unless every selected ADR has a current summary.

Output is byte-identical for the same corpus, options, and `SOURCE_DATE_EPOCH`
when summaries are off, and when identical cached sidecars are reused. Generated
summaries are model-dependent and are not claimed reproducible. Release CI can
choose `off` for pure reproducibility or `require` with a pre-generated cache or
key; both are supported.

## Output

```text
index.html
adr/<uuid>.html          # stable when an ADR title changes
adr/<uuid>.md
adr/attachments/<adr-uuid>/<file>
assets/site.css
assets/site.js            # when JavaScript is enabled
assets/search-index.js    # when JavaScript is enabled
index.json
llms.txt
llms-full.txt
export-manifest.json
sitemap.xml                 # with --base-url
robots.txt                  # with --base-url
```

All URLs are relative. The site works from `file://`, a subpath, or a static
host. `index.json`, the per-ADR Markdown, and `llms.txt` are readable without
JavaScript. Project-defined labels are rendered as colored chips on the index
and ADR pages; `index.json` and the site search include them.

## Print

The `/export` page also offers a **Print** format next to the ZIP. It produces
one self-contained, print-ready HTML document instead of a site:

- for a multi-ADR selection, a cover page with the site title, date, count, and
  an index of the included ADRs (status, date, title);
- one section per included ADR in export order, each starting on a new page;
- the same header, metadata, notes, AI summary, and sanitized body as the
  static site;
- no site navigation, breadcrumbs, permalinks, copy controls, page table of
  contents, Markdown source link, scripts, or machine-readable footer.

The browser's Print dialog produces the output. Use the document's **Print**
command (`Ctrl+P` / `Cmd+P`); browsers that support it also offer **Save as
PDF** there. DecisionForge does not run a headless browser, bundle a PDF
library, or control page size, margins, headers, footers, or page numbers;
those remain browser settings. The opened document shows the same instruction.

The ADR detail page has a single-ADR **Print** action. It starts the same job
with exactly that ADR (the `exact` selection flag skips the reference closure),
opens the resulting document in a new tab, and triggers the browser print
dialog once the document loads. A single-ADR document has no cover/index page;
it starts directly with the ADR. It is not a separate layout. The detail action
uses the normal `auto` summary rule: it uses a current cached summary,
generates a missing summary when AI is available, and otherwise omits
summaries with the existing warning. Because the selection is exact, summary
work is limited to the one viewed ADR. Links to ADRs that are not part of the
single-ADR document become text with a warning.

Internal ADR links become in-document anchors, so a merged document can jump
between included decisions. Heading, author, fragment, and Mermaid IDs are
prefixed per ADR. Image attachments are inlined as data URIs (up to 8 MiB per
image and 32 MiB total); non-image attachments are shown as their link text
plus an `(attachment: <filename>)` note because the browser cannot embed
arbitrary linked files. Images over the limits fall back to alt text with a
warning.

The print document is capped at 64 MiB. It is an ephemeral, session-owned job
artifact, written to the OS temp directory and deleted with the job on cancel,
expiry, or process restart. It is never written into the project tree. The
publishing-risk warning above applies unchanged, and the CLI remains
`dfcli export site`; there is no `dfcli export pdf`.

## Permalinks

Every ADR page shows a **Permalink** row with its stable
`adr/<uuid>.html?adr=<slug>` URL, so the link itself hints at the decision,
plus a Copy button. The link itself is selectable and copyable without
JavaScript; the copy button is revealed by `assets/site.js` and uses the
clipboard when available, falling back to a temporary text selection. With
`--base-url`, the copied permalink is absolute; otherwise it resolves against
the page location.

## Restyling

Replace `assets/site.css` (or override its custom properties). HTML structure
and the documented `df-*` class hooks are stable. Keep focus visibility,
contrast, the skip link, 24×24 target sizes, and print behavior when replacing
the stylesheet.

## API

The SPA uses an asynchronous job:

1. `GET /api/export/catalog` for the ADR graph.
2. `POST /api/export/site` returns `202` with `{jobId, statusUrl}`. Send
   `format: "print"` for the print document; omit it or send `"zip"` for the
   site archive. Send `exact: true` with `include` to use only those ADRs and
   skip reference closure (the single-ADR PDF action does this).
3. Poll `GET /api/export/jobs/{jobId}` for state and progress. A succeeded job
   exposes `downloadUrl` for ZIP jobs and `printUrl` for print jobs.
4. `GET /api/export/jobs/{jobId}/download` for the ZIP, or
   `GET /api/export/jobs/{jobId}/print` for the print document. Each endpoint
   answers `409` for the other format.
5. `DELETE /api/export/jobs/{jobId}` to cancel.

Jobs are session-owned, in-memory, and expire after 15 minutes. The plan
endpoint (`POST /api/export/plan`) remains available for integrations and may
return an empty plan.
