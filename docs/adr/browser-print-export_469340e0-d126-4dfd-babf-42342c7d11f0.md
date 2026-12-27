---
id: 469340e0-d126-4dfd-babf-42342c7d11f0
status: accepted
supersededBy: ""
date: 2026-12-02
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Accepted 2026-12-02.

  This is a secondary export format, not a replacement for the static site
  output chosen by
  [Static ADR Site Export](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md).
labels:
  - UX
  - Data
  - Technology
---

# Browser Print Export

## Context

The static ADR site is the canonical published artifact, but readers also need a single file. They can attach it to an email, send it to a decision review, or archive it without a web host. Producing that file on the server would add a headless browser, a PDF library, and a new runtime dependency.

The browser's Print dialog renders a print-ready HTML document. In many browsers, it can also save the document as PDF. DecisionForge already renders sanitized, self-contained HTML from the same `adrPage` model and `site.css` that the static site uses.

[Static ADR Site Export](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md)
rejected "render in the browser from a JSON corpus" as the **site output** because it would lose no-JavaScript and machine-readable forms. This decision does not replace the site. It adds a secondary, on-demand print document that uses the existing Go renderer. The rejection still stands: the site is still pre-rendered Go HTML, and the browser is only the rendering and print engine for a derived artifact.

[Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)
means the print artifact is ephemeral. It is generated in the OS temp directory, owned by one API session, and deleted with the export job.

## Decision

Add a **Print** format alongside the static-site ZIP.

- One merged, self-contained HTML document contains every selected ADR. A multi-ADR document starts with a cover index; a single-ADR document starts directly with the ADR. Each ADR after the first starts on a new page. The browser's Print dialog produces the output; browsers that support it also offer Save as PDF there.
- The document is rendered by `pkg/export` from the same page model, sanitized Markdown, templates, and `site.css` as the static site. There is no second renderer and no client-side HTML-to-canvas pipeline.
- No headless browser, no PDF library, no CLI command, and no server-side PDF generation.
- The print artifact is an ephemeral export-job artifact owned by one session. It is never written into the project tree.
- `/export` gains a format picker (ZIP default, Print). The ADR detail page gains a single-ADR **Print** action that starts the same job with one included ADR.
- Heading, author, fragment, and Mermaid IDs get a per-ADR prefix so a merged document stays valid. Internal ADR links become in-document anchors.
- Image attachments referenced by included ADRs are inlined as data URIs, with per-image and total size caps. Non-image attachments are rendered as text because the browser cannot embed arbitrary linked files.
- The print stylesheet hides parts that are not for print: site navigation, breadcrumbs, permalinks, copy controls, page tables of contents, source links, AI-summary disclosure controls, and the machine-readable footer. It forces a light palette and sets page margins and break rules.
- The print HTML is capped at 64 MiB. Exceeding it fails the job with `print_too_large`.

## Alternatives Considered

| Alternative | Pros | Cons |
| ----------- | ---- | ---- |
| Headless Chromium (`chromedp`) | Exact, automated PDF bytes | Ships or finds a browser; a new runtime dependency and platform support matrix |
| Pure-Go PDF library | No browser dependency | Reimplements layout, fonts, pagination, and sanitization; differs from the site |
| Client-side canvas/HTML-to-PDF | Runs in the SPA | Large client dependency, weak text selection and accessibility, duplicate renderer |
| ZIP of per-ADR PDFs | One file per decision | Multi-file bundle, no cover, still needs a PDF engine |
| Keep only the static site | No new surface | Readers must host or open a site; no easy single-file artifact |

## Consequences

### Positive

- One renderer and one stylesheet continue to define how an ADR looks.
- No new server runtime, PDF library, or browser automation to install.
- The printed output lets users select text and is accessible because the source is semantic HTML.
- A single-ADR print is the same document with one included ADR and no cover/index page. So there is no separate small layout to maintain.

### Negative

- Print page size, margins, headers, footers, and pagination stay under browser control. DecisionForge cannot guarantee them.
- Saving as PDF depends on the browser's Print dialog.
- Non-image attachments cannot be embedded in the print output.
- The user must confirm the browser Print dialog.

### Neutral

- The static site stays the canonical export. Its CLI and ZIP behavior are unchanged.
- The print artifact is ephemeral and disappears with the export job.
