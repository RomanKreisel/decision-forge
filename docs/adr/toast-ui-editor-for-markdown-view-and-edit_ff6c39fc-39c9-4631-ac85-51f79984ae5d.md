---
id: ff6c39fc-39c9-4631-ac85-51f79984ae5d
status: superseded
supersededBy: markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md
date: 2026-08-01
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - UX
  - Technology
  - Operations
---

# TOAST UI Editor for Markdown View and Edit

## Context

DecisionForge's web UI displays ADR bodies as plain text (a monospaced `<pre>`-style block) in `adr-detail`, and there is no way to create or edit ADRs from the browser. ADRs are Markdown documents — the body is a Markdown string (see [adr-api-representation-format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md)) — so reading and writing them demands Markdown rendering and a Markdown-capable editor.

The UI component library ADR ([angular-material-as-ui-component-library](angular-material-as-ui-component-library_a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d.md)) explicitly notes that Angular Material ships **no markdown viewer** and anticipates "a standalone markdown rendering library" to fill the gap. The Web UI is an editing surface for ADRs (see [web-ui-as-an-editing-surface](web-ui-as-an-editing-surface_19d4ff76-92d4-47d1-97f2-67d56399e456.md)), so the library must cover both read and write.

Several forces shaped this decision:

- **One library for view and edit** — Using the same library (and the same wrapper component) for both the read-only viewer and the editor keeps rendering consistent and avoids maintaining two Markdown engines.
- **Bundle size** — The web UI is served from the CLI's local server and the Cloud backend. A Markdown editor is heavy; it should be lazy-loaded and never part of the initial bundle.
- **Angular Signals architecture** — The wrapper must fit the app's Signals-first, standalone-component architecture and integrate with reactive forms.
- **Maintenance** — The chosen library must be actively maintained and true open-source, avoiding the licensing churn seen with PrimeNG.

## Decision

Adopt **`@toast-ui/editor`** (the vanilla TypeScript package, v3.x) as the Markdown rendering and editing library, wrapped in a **single** shared standalone Angular component — `MarkdownComponent` — that runs in two modes:

- **`viewer`** — read-only rendering via `Editor.Factory({ viewer: true })`, used by `adr-detail`.
- **`editor`** — writable editor (WYSIWYG + Markdown split by default) implementing `ControlValueAccessor` for reactive forms, used by the ADR create/edit form.

The wrapper component is **lazy-loaded** through a dynamic `import()` so the TOAST UI bundle splits into a separate chunk and stays out of the initial bundle.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| `@toast-ui/angular-editor` (official Angular wrapper) | Official-looking wrapper, typed bindings | Unmaintained — the repo is effectively abandoned and lags Angular majors; pulls in a binding layer that adds risk without benefit. Rejected in favor of a thin hand-written wrapper around the actively maintained vanilla package. |
| ngx-markdown | Viewer + editor support, Angular-native, active maintenance | Heavier Angular coupling and a different rendering pipeline than the editor we would pair it with; one of the full-alternative stacks considered and rejected in favor of a single dual-mode component. |
| NG-ZORRO markdown / PrimeNG markdown | Component-library-native markdown components | NG-ZORRO tracks Angular majors on its own cadence (see the Material ADR); PrimeNG is no longer true open-source. Rejected for the same reasons those libraries were rejected as the UI component library. |
| Custom renderer (e.g. `marked` + `dompurify`) | Small, full control | No editing surface; would still need a separate editor. Only a fallback if TOAST UI failed to bundle (verified it does not). |

## Consequences

### Positive

- **Single source of truth for Markdown.** View and edit go through one library and one `MarkdownComponent`, so what you see when reading is what the editor produces when writing.
- **Small initial bundle.** TOAST UI Editor is lazy-loaded into its own chunk (`npm run build` splits an ~557 kB `index` chunk out of the initial bundle), keeping the app boot fast.
- **Signals-native integration.** The wrapper is a standalone OnPush component; editor mode implements `ControlValueAccessor` and plugs directly into the app's reactive forms without zone-heavy workarounds.
- **Actively maintained, MIT-licensed** vanilla library; no licensing churn and no unmaintained Angular-binding layer.

### Negative

- **jsdom incompatibility.** TOAST UI's DOM/canvas surface does not run under jsdom, so `MarkdownComponent` cannot be covered by Vitest unit specs and must be verified manually (all surrounding code — services, routes, the form component — keeps its specs).
- **Ambient type declaration needed.** The package's `exports` map lacks a `types` condition, so a focused module declaration (`src/types/toast-ui-editor.d.ts`) is required for TypeScript resolution.
- **No native disabled API.** v3 has no `setDisabled()`/read-only method on the editor instance; `setDisabledState` is implemented by gating the host element.

### Neutral

- The library renders to its own DOM inside a host element; the Angular component's markup stays a thin `<div>` shell.
- The editor is the main consumer of the write path; the CLI and a text editor remain alternatives for editing ADRs per the editing-surface ADR.

## Relations

- [angular-material-as-ui-component-library](angular-material-as-ui-component-library_a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d.md) – Fills the "no markdown viewer" gap the Material ADR anticipated, as a standalone markdown rendering/editing library.
- [adr-api-representation-format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md) – The ADR `body` is a Markdown string; this library renders and edits that string.
- [web-ui-as-an-editing-surface](web-ui-as-an-editing-surface_19d4ff76-92d4-47d1-97f2-67d56399e456.md) – The Web UI is an editing surface for ADRs; this library powers the view/edit portion of that surface.
