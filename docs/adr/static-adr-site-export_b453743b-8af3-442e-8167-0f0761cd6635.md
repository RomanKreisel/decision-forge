---
id: b453743b-8af3-442e-8167-0f0761cd6635
status: accepted
supersededBy: ""
date: 2026-11-23
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Accepted 2026-11-23.
labels:
  - Data
  - UX
  - Technology
---

# Static ADR Site Export

## Context

DecisionForge owns the ADR corpus but cannot publish it as a standalone artifact.

- Publishing happens in CI from a release branch, without the SPA or a backend.
- Readers need navigation, search, accessibility, and stable links.
- AI agents need a fetchable representation without JavaScript.
- AI summaries are optional and only produced through the gated provider.

Constraints come from existing decisions:

- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md)
  – Markdown files with YAML frontmatter and a single H1.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md)
  – relative filenames on disk, canonical `adr://` references.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md)
  – attachments live under `<adr-dir>/attachments/`.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)
  – provider access is gated and optional.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)
  – all durable state is project files.

The export is a derived, read-only artifact of the corpus. It is not an editing surface, not a hosted service, and not a new source of truth.

## Decision

DecisionForge generates a **frontend-only static ADR site**. One shared generator builds it for the CLI, the local API, and the SPA export page.

### Output

- Pre-rendered, semantic HTML with relative URLs, so the site works from `file://`, a subpath, or any static host.
- One replaceable stylesheet, no inline styles or presentational markup; structural hooks and generated IDs use reserved prefixes so ADR content cannot collide with them.
- Published URLs are UUID-stable (`adr/<uuid>.html`, `adr/<uuid>.md`) so a
  title change never breaks a published link. Each ADR page exposes that stable URL plus
  a `?adr=<slug>` query as a copyable permalink. The link then hints at
  the decision, while the UUID keeps it stable. Besides HTML there are Markdown copies
  with rewritten internal links, a JSON index, `llms.txt`/`llms-full.txt`, and
  a manifest. Sitemap and robots files come only with a configured base URL.
- The site works without JavaScript. Search and other enhancements are progressive.
- WCAG 2.2 AA is the accessibility target. One language for the site chrome; ADR bodies are not translated.

### Selection

- The export is a graph closure over body links and `supersededBy`, so it never contains a dangling internal link.
- `accepted` is the default seed; other statuses are included by status, explicit include, or reference closure.
- A referenced ADR cannot be excluded while its referrer is included.

### AI summaries

- Modes `off`, `auto` (default), and `require`. `auto` publishes all summaries or none, and records a warning on fallback. It never publishes a partial set.
- Summaries are labeled AI-generated with a note that they may be inaccurate. The site does not name the model. The manifest records what was used.
- Generation may write disposable gitignored sidecars, never ADR files or attachments.

### Determinism and publishing safety

- With summaries off and a fixed output timestamp, the same corpus and options produce byte-identical output. Generated summaries depend on the model and are not claimed to be reproducible.
- Everything selected is public: body text, notes, role names, and emails. Removing private data (redaction) is out of v1.
- The CLI and SPA show a publishing-risk warning; the SPA requires an acknowledgment. The exporter is not an access-control mechanism.
- The exporter refuses to write into the corpus, the config directory, or the project root itself. It only writes into an empty or not-yet-existing output directory (or replaces a previous managed export with `--force`).
- Strict corpus checks stay in `dfcli adr lint --strict`. Export warnings are always reported.

### API

- Export runs as an asynchronous job (start, poll, download, cancel) rather than a blocking request, so large corpora do not hit request timeouts. Jobs are in-memory and expire.
- The SPA computes selection locally for feedback. The server recomputes the final selection as the authority.

### Attachments

- v1 copies only attachments referenced by included ADRs and keeps the existing on-disk convention. Missing files produce a warning and fall back to text without a link.

**2026-12-05 — per-ADR folder.** The exporter copies referenced attachments to
`adr/attachments/<adr-uuid>/<name>.<ext>`, and the exported HTML and Markdown
use that relative path. The referenced-only rule is unchanged. See
[Attachments Per ADR Folder](attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md).

## Example Export

[Download the example site bundle](attachments/b453743b-8af3-442e-8167-0f0761cd6635/example-site.zip)

The bundle is an illustrative export with `index.html`, one ADR page, `assets/site.css`, `index.json`, and `llms.txt`.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Ship the Angular SPA with the corpus | Reuses the existing UI and Markdown pipeline | Needs JavaScript, hard to `curl`, ships the full app bundle |
| External static-site generator (Hugo, MkDocs, Docusaurus) | Mature themes, search, hosting | Needs a second toolchain, duplicates reference and attachment logic, falls out of sync with the app |
| Render in the browser from a JSON corpus | One small template | Needs JavaScript, no no-JS or machine-readable core, weaker a11y and stable URLs |
| Generate on demand from a hosted server | Always fresh, can enforce access control | Not frontend-only, needs a runtime and hosting |
| Inline everything into one HTML file | Works anywhere | Poor caching, huge pages, hard to restyle, awkward deep links |
| Keep the export synchronous over HTTP | Simplest API shape | Blocks requests, hits timeouts, no progress or cancel |

## Consequences

### Positive

- Publish from CI or a release branch without a running backend.
- Readers get a navigable, accessible, printable site with ToC and search.
- AI agents read the machine-readable companions over plain HTTP.
- Closure guarantees that published internal links resolve.
- One generator keeps CLI, API, and SPA output consistent.

### Negative

- A second Markdown renderer (Go) must keep up with the SPA's rendering and sanitizing behavior.
- AI summaries are not deterministic and cost money. `auto` can silently fall back to none.
- Publishing all metadata (notes, emails) is a disclosure risk. The warning only tells the user about it.
- Attachment handling stays minimal until a dedicated redesign.
- No access control, comments, analytics, or editing in the artifact.

### Neutral

- `accepted` is the default seed; other statuses need an explicit choice or a reference.
- One chrome language; mixed-language corpora are not annotated per ADR.
- The API gains an asynchronous job lifecycle.
- No external fonts, CDNs, analytics, or third-party scripts.

## Relations

- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) – Reference forms and rewriting for the graph and renderer.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) – Byte-faithful copies and source preservation.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) – Current convention; the redesign is tracked separately.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – Provider availability and disclosure rules.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) – The corpus stays the source of truth.
- [The Domain Boundary Is Architectural Decision Records](the-domain-boundary-is-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) – Publishing ADRs is in the product domain.