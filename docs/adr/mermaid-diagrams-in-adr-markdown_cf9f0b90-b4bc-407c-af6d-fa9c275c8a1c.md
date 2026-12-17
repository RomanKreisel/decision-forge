---
id: cf9f0b90-b4bc-407c-af6d-fa9c275c8a1c
status: accepted
supersededBy: ""
date: 2026-11-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Implemented with the plan at plans/20261129-mermaid-diagrams-in-adrs.md.
  The browser uses the official Mermaid package; the static exporter uses a
  pure Go renderer so exported sites stay JavaScript-free.
labels:
  - UX
  - Technology
  - Data
---

# Mermaid Diagrams in ADR Markdown

## Context

ADR bodies frequently describe flows, boundaries, and state machines that are
clearer as a diagram than as prose or a table. Authors already write Markdown
and expect the repository copy to stay readable in Git and in ordinary
editors. A diagram format that stores a rendered binary or an editor-specific
document would make the source drift from the picture, add binary diffs, and
break the one-stored-format rule in
[Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md).

The two rendering surfaces have different constraints:

* The SPA can load JavaScript and needs diagrams in the read view, the
  CodeMirror preview, and the WYSIWYG editor.
* The [static site](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md)
  must work without JavaScript and must not ship third-party scripts or CDN
  references, so it needs a pre-rendered result.

```mermaid
flowchart TB
  Fence["Mermaid fenced code block in ADR Markdown"] --> SPA["SPA Mermaid renderer"]
  Fence --> Export["Static exporter"]
  SPA --> Read["Read view SVG"]
  SPA --> Preview["CodeMirror and WYSIWYG previews"]
  Export --> Site["Exported SVG figure"]
```

## Decision

Mermaid diagrams are authored as an ordinary fenced code block whose info
string is `mermaid`:

````markdown
```mermaid
flowchart LR
  Start --> Finish
```
````

The block is stored byte-for-byte in the ADR Markdown. There is no separate
diagram document, attachment, or database record. Text mode therefore shows
the fence as text, and the Markdown companion files in a static export keep
the source.

### SPA rendering

* The SPA uses the official `mermaid` JavaScript package, loaded lazily so a
  document without a diagram does not download the renderer.
* The shared Markdown component post-processes the rendered HTML: each
  `pre > code.language-mermaid` is rendered to SVG and replaced by a
  `<figure class="df-mermaid">`. The same helper serves the read view and the
  CodeMirror live preview.
* The WYSIWYG editor uses Crepe's `codeBlockConfig.renderPreview` hook, the
  same mechanism Crepe's LaTeX feature uses. The code block keeps its editable
  source and gains a rendered preview below it.
* Mermaid runs with `securityLevel: 'strict'`. A diagram that cannot be parsed
  stays visible as a code block and shows a localized error message.
* The renderer follows the app's light/dark preference. Visible diagrams are
  rendered again when the preference changes; the light and dark Mermaid
  themes are used respectively.

### Static export rendering

* The exporter renders diagrams with the pure Go
  `github.com/zkrebbekx/go-mermaid` package after the HTML sanitizer has run.
  It inserts only SVG produced by that renderer into a
  `<figure class="df-mermaid">`; author-supplied HTML or SVG is never
  promoted to trusted output.
* The renderer output is checked for script, embedded content, event
  attributes, and unsafe link schemes before insertion. A rejected diagram
  keeps its fenced source and produces a `mermaidRenderFailed` export warning,
  so one bad diagram cannot fail an export.
* SVG is chosen over PNG: it stays vector and scalable, remains deterministic,
  and needs no rasterizer dependency.
* The exported page uses a light diagram surface so the fixed SVG palette
  stays legible in both the light and dark site themes.

### Boundaries

* Rendering Mermaid is a presentation concern. The ADR schema, frontmatter,
  lint rules, API payloads, and machine-readable exports do not change.
* Mermaid syntax is not validated by `dfcli adr lint`; errors surface at
  render time and fall back to the source.
* Author-supplied inline SVG remains untrusted and is still removed by the
  existing sanitizers. Only generated Mermaid output is inserted.

## Alternatives Considered

| Alternative                                                            | Pros                                            | Cons                                                                                                                                  |
| ---------------------------------------------------------------------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| Store a rendered SVG or PNG attachment next to the ADR                 | Every viewer shows exactly the exported picture | Duplicates the source, drifts when the diagram changes, binary diffs, and authors need a separate rendering step                      |
| Render static exports with the official Mermaid CLI or headless Chrome | Closest visual match to the SPA                 | Requires Node and a browser at export time, breaks the standalone exporter, and adds a large external runtime to CI and user machines |
| Ship the Mermaid JavaScript bundle with the static site                | One renderer for both surfaces                  | Violates the no-JavaScript and no-third-party-scripts contract; the site would render diagrams only after scripts run                 |
| Use a custom HTML container such as `<pre class="mermaid">`            | Easy to detect in a browser                     | Not standard Markdown, awkward in text mode and Git, and bypasses the fenced-code model                                               |
| Use a WYSIWYG-only diagram node                                        | Rich editing                                    | The stored format would no longer be the Markdown the repository promises                                                             |

## Consequences

### Positive

* Authors get diagrams without leaving Markdown or adding binary files.
* The read view, both editor previews, and the static export show the same
  source, so the picture cannot silently drift from the document.
* The static site keeps its no-JavaScript, no-third-party-script, and
  deterministic-output guarantees.
* A broken or unsupported diagram degrades to readable source instead of
  blanking the page or failing the export.

### Negative

* The SPA and the static exporter use different Mermaid implementations, so a
  diagram may look slightly different in an exported site than in the app.
* The SPA bundle grows by the lazily loaded Mermaid renderer.
* The pure Go renderer is a pre-1.0 third-party implementation and must be
  updated and regression-tested as Mermaid evolves.
* Authors still have to know Mermaid syntax; there is no graphical editor.

### Neutral

* Diagram source remains part of the Markdown and is searchable, copyable, and
  diffable like any other fenced code block.
* The feature is opt-in per document; existing ADRs are unchanged.
* Mermaid syntax errors are a render-time concern, not a lint-time error.

## Relations

* [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md)
  – the fenced block is ordinary Markdown; no schema change.
* [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md)
  – one stored Markdown format, shared read/preview rendering, Crepe code
  blocks, and sanitization.
* [Static ADR Site Export](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md)
  – no-JavaScript, self-contained output and the export warning model.
