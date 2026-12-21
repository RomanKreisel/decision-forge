---
id: def41877-6837-4d16-b345-efc909742307
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Supersedes the TOAST UI record. TOAST UI is archived and its WYSIWYG path could not resolve adr:// images without extra work. WYSIWYG is not required; live rendering is.
labels:
  - UX
  - Data
  - Quality
---

# Markdown Source with Live Preview

## Context

ADRs are Markdown files. The editing surface must let the user write that Markdown, resolve `adr://` links and attachments while writing, and see the rendered result. The earlier system used a WYSIWYG-capable editor whose custom renderer did not apply in WYSIWYG mode, requiring the editor to be locked to Markdown mode anyway. The library was then archived.

The requirement is therefore narrower than a rich-text editor: reliable source editing plus live rendering of the same Markdown the repository stores.

## Decision

DecisionForge uses a **hybrid editor**: structured controls for the metadata and a Markdown editor for the body. The body has one stored representation — the Markdown document — and two interchangeable writing surfaces over it: **CodeMirror 6** for Markdown source with a live preview, and **Milkdown/Crepe** for WYSIWYG. The writing surface is a per-user preference, not a document property, and there is no separate rich-text document model. Reading, editing, and chat share one static remark/rehype renderer.

### Read view and edit view

- Reading lives at `/adrs/<uuid>_<slug>`; it renders the title, status, date, role-member count, the Markdown body, and a collapsed metadata block with notes, role groups, and the ID. Editing lives at `/adrs/<uuid>_<slug>/edit`; creation lives at `/adrs/new`. There are no legacy `/edit/...` routes.
- The read view is the destination after saving and the target of `adr://` links and AI chat citations, so a link always opens the document rather than an editor.
- The edit view summarizes metadata in a compact bar and moves the metadata controls into a right-side details drawer, giving the editor the full width instead of a permanent sidebar.

### Frontmatter form

- Frontmatter fields are edited through structured controls, not raw YAML: status, date, superseded-by, notes, and the three MADR role lists.
- The **title lives in the Markdown document**. The editor edits the complete document after the frontmatter, beginning with the single H1 line (`# <title>`); the form derives the title from that H1 on save. There is no separate title control.
- Structured controls keep types honest: the date picker emits `YYYY-MM-DD`, the status select offers only valid statuses, and the superseded-by autocomplete inserts a canonical `adr://` reference.
- Role members are edited as a list, so the YAML shape cannot be broken by hand.
- Every field maps to a lint finding; findings are shown next to the control that caused them.

### Body editor

- The document is edited as Markdown. The form never shows the frontmatter YAML; the editable document begins with the H1 title line.
- The read view and chat render Markdown through the same shared remark/rehype pipeline as the editor preview.
- The writing surface is chosen by one explicit preference (`editorMode` in the project UI state): **Markdown** uses CodeMirror 6 with a live preview, **WYSIWYG** uses Milkdown/Crepe. The default is WYSIWYG. The preference is set only by the editor's surface toggle; Settings does not expose it, and there is no library-internal mode switch. Both surfaces edit the same Markdown and are serialized back to it.
- The Markdown surface shows CodeMirror and the preview side by side at `>=1200px`. Below that it uses Write/Preview tabs, persisted as `editorTab` in the project UI state. Both preferences live in `ui-state.yml` in the OS user config directory keyed by `project_id` and are read and written through `/api/ui-state`; they are per-user, not document state, and survive navigation, reloads, and a new `dfcli web` session.
- Crepe keeps its toolbar, slash menu, block-edit handles, link tooltip, tables, and image block. The full UI is themed with the app's Material 3 tokens in light and dark.
- Milkdown/Crepe uses the same CommonMark/GFM schema as the static renderer. Raw HTML and `<!-- ... -->` comments round-trip through WYSIWYG editing, including the ADR template's guidance comments.
- An untouched save writes the original Markdown bytes. The editor emits changes only after real user interaction; edited documents may be normalized by the serializer.
- The preview and read view resolve `adr://` links and relative attachment paths exactly like the editor.
- Saving stores plain Markdown with relative attachment paths and relative ADR links. Editor-specific artifacts are never written; a `blob:` URL is never serialized.
- Crepe's image block, paste, and drop upload through the attachment API and insert the canonical relative path. The renderer resolves it to an object URL with `proxyDomURL`; object URLs are revoked when the document unmounts or the image is replaced.
- `adr://` links are canonical in the stored Markdown. The renderers rewrite them to their SPA reading destination for display, copy-link, and open-in-new-tab; clicks are intercepted by the router.
- HTML is sanitized with DOMPurify where raw HTML reaches the DOM, including the read view, preview, and chat. `blob:` is allowed only for URLs produced by the attachment resolver. Inline SVG is never rendered.

**2026-12-05 — attachment links and folders.** The preview and read view
resolve both `attachments/<adr-uuid>/<name>` and
`adr://attachment/<adr-uuid>/<name>`. Images render inline; non-image
attachments download through the authenticated client. The attachments panel
inserts the relative path, and a rename rewrites existing body references. See
[Attachments Per ADR Folder](attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md).

### What is deliberately absent

- No rich-text document model: WYSIWYG is a view over Markdown, not a stored format. Switching surfaces never changes the file.
- No collaborative editing, comments, or track changes.
- No scroll synchronization requirement in v1; add it only if it is cheap.
- No editor-specific templates or macros.

## Editor Surfaces

![The ADR read view rendered by the same pipeline the editor preview uses](attachments/def41877-6837-4d16-b345-efc909742307/editor-surfaces.png)

The read view and the editor preview share one renderer, so attachment images and `adr://` links behave identically in both.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Structured metadata form plus CodeMirror source and Milkdown/Crepe WYSIWYG over stored Markdown (chosen) | Valid YAML by construction; precise field validation; one stored format; source and rendered editing; raw HTML/comments preserved | Two editor libraries; serializer normalization on edited saves; custom nodes for HTML and attachment image URLs |
| Markdown-source-only editor with live preview | Zero risk of WYSIWYG data loss; explicit Markdown | Word-like authors must read source while writing; preview is separate from the cursor |
| Toast UI editor | One library supplied source and WYSIWYG | Same old toolbar/UX; archived upstream; weak HTML round-trip and theming |
| CodeMirror 6 source editor alone | Small, maintained, excellent Markdown mode | No rendered editing surface |
| Milkdown/Crepe WYSIWYG as the storage model | Rich editing | A rich model contradicts the stored Markdown; data-loss risk; Markdown becomes an export format |
| TipTap | Popular rich-text toolkit | Rich-text first; Markdown is an extension; wrong shape |
| Render only on save | Simplest | Loses live rendering, which is the actual requirement |

## Consequences

### Positive

- The stored document is always the Markdown the user sees in Git, regardless of the writing surface.
- The structured form cannot produce invalid frontmatter, so YAML syntax errors are not a user-facing failure mode.
- The title and H1 cannot drift apart because there is only one heading: the one in the document.
- `adr://` and attachment resolution happen in one renderer used by read view, preview, and AI output.
- There is no rich-text document model, so switching surfaces cannot change or lose the file's content.
- Reading and editing are separate: links and citations open a document, and metadata never crowds the editor.
- Authors who prefer rendered text get Crepe's full WYSIWYG UI by default; CodeMirror source and its preview are one toggle away and are the same file.
- Raw HTML and comments survive WYSIWYG editing, so the ADR template's guidance and existing comments are not destroyed.
- The core attachment pipeline is usable from the editor and read view in the same change.

### Negative

- Two editing surfaces (metadata form and body editor) must be kept consistent.
- Two editor libraries add bundle size and maintenance; Crepe, CodeMirror, and Milkdown each need upgrades.
- The WYSIWYG surface depends on the editor library serializing to the same Markdown the repository stores; edited documents may be normalized.
- Raw HTML and attachment images require custom Milkdown nodes/URL proxying, which must be tested on every library upgrade.
- Metadata and body live in one form but are visually split, so a change in the drawer may be less obvious than one in the body.
- Users who expect a permanent sidebar for metadata will need the drawer instead.

### Neutral

- Untouched saves keep the original bytes; normalization is limited to documents the author actually edited.
- The writing surface is a per-browser preference; it is not synced across devices.
- Scroll sync is a nice-to-have, not a requirement.
- CodeMirror is an implementation detail, not an architectural commitment.
- Renaming happens by editing the H1 in the document; the save path derives the title and keeps filename and heading consistent.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the Markdown being edited.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — link resolution in the renderer.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — paste/drop and object URLs.
- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — why authoring is a browser concern.
