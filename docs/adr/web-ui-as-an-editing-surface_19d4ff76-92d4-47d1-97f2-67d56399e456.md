---
id: 19d4ff76-92d4-47d1-97f2-67d56399e456
status: superseded
supersededBy: cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md
date: 2026-08-05
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: This record reworks the earlier 'Web UI Features and AI Workflows' proposal under the same UUID. That ADR included AI workflows in the Web UI scope. This ADR narrows the scope to the Web UI as an editing surface for ADRs and explicitly keeps AI features out of scope.
labels:
  - UX
  - Technology
  - Operations
---

# Web UI as an Editing Surface

## Context

The DecisionForge Web UI is a single Angular application served in three contexts: by the Cloud backend in Cloud mode, and by the CLI-spawned local server in Standalone and Synced modes (see [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md)). Until now, no architectural decision defined the Web UI's role compared with the CLI and a text editor for authoring ADRs. The broader "Web UI Features and AI Workflows" proposal also mixed editing-surface scope with AI workflow scope in one ADR.

Several factors shaped this decision:

- **ADRs are plain Markdown files on disk.** They can be authored with any tool; the CLI and a text editor are the established authoring path.
- **The Web UI is served by the CLI in Standalone/Synced modes.** A browser authoring surface is cheap to provide on top of that local server, so the Web UI should be an equal alternative to the terminal workflow, not a replacement for it.
- **Capabilities differ by operational mode.** The served backend must drive what the Web UI can do (write locally in Standalone, view-only in the Synced deployed backend, full CRUD in Cloud).
- **AI is optional and opt-in.** AI-assisted authoring is tracked separately (see [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)) and must not block or define the editing surface.

## Decision

The Web UI is an **alternative** to editing ADRs with the CLI and a text editor. It is not the primary interface, and it is not a secondary or subordinate one. It is an equal path to the same Git-tracked ADR corpus.

- **Scope.** The Web UI supports **browse (read), create, edit, and review** of ADRs. Approval workflows are a Cloud-only concern and are **out of scope of this ADR**.
- **Mode-aware behavior.** Capabilities follow the operational mode reported by the serving backend:
  - **Standalone** — full read, create, and edit through the CLI-spawned local server.
  - **Synced** — the deployed Cloud backend serves the Web UI **view-only**; editing happens through the CLI-spawned local server against the local Git repository (the sync API is the sole write path into the database, see [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md)).
  - **Cloud** — full CRUD natively through the Cloud backend.
- **AI features are explicitly out of scope of this ADR.** AI-assisted workflows are covered separately by [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) and may receive their own ADR if the feature set justifies it. Their presence or absence must not change the editing-surface behavior defined here.
- **Writes are whole-resource operations** over the date-versioned REST API (see [adr-api-representation-format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md)), gated by the `writeEnabled` capability. ADRs are immutable — never deleted, only rejected or superseded.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| Web UI as the primary editing surface | Single obvious authoring path; best graphical UX | Replaces the CLI/text-editor workflow; conflicts with CLI-first tooling and Git-based review; forces every user to use a browser |
| Web UI as a read-only secondary surface | Simplest to build; CLI remains the only writer | No graphical create/edit; few users who prefer a UI will adopt it |
| CLI-only editing, no Web UI editing | Terminal-friendly; no browser needed | Rejects a cheap browser-based alternative on the already-served local server; leaves users who prefer not to use a terminal without graphical authoring |
| Keep the bundled "features + AI" proposal | One ADR for the whole surface | Too broad; AI is optional and opt-in and versioned separately. Coupling editing decisions to AI decisions would block the editing surface on AI work |

## Consequences

### Positive

- The decision is explicit: the Web UI is an equal editing surface, not a replacement for CLI/text-editor authoring.
- Narrow scope (browse/create/edit/review) keeps the ADR small enough to review and separates it from optional AI features.
- Mode-aware gating (Standalone write via the local server, Synced view-only backend, Cloud CRUD) matches the operational-modes architecture.

### Negative

- Two authoring surfaces (CLI/text editor and Web UI) must behave the same way — same file format, same linter contract, same filename rules.
- Browser-based editing is unavailable in the Synced deployed backend (view-only). This can surprise users who expect to edit in the browser.

### Neutral

- The Web UI remains a single Angular application served by different hosts.
- AI-assisted workflows, when enabled, layer on top of this surface rather than changing it.

## Relations

- [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – The CLI spawns the local server that serves this Web UI in Standalone and Synced modes; the Web UI is an alternative to CLI/text-editor authoring.
- [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) – The mode-aware editing behavior (Standalone write, Synced view-only backend, Cloud CRUD) follows this ADR.
- [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md) – In Synced mode the deployed Web UI is view-only because the sync API is the sole write path into the database.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – AI-assisted workflows are optional, opt-in, and explicitly out of scope of this ADR.
- [adr-api-representation-format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md) – Create/Update are whole-resource writes over the date-versioned REST API.
- [api-versioning-date-based-per-endpoint](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – The Web UI editing surface communicates over date-versioned REST API endpoints.
- [angular-with-signals-for-frontend](angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md) – The Web UI editing surface is built with Angular using Signals.
- [toast-ui-editor-for-markdown-view-and-edit](toast-ui-editor-for-markdown-view-and-edit_ff6c39fc-39c9-4631-ac85-51f79984ae5d.md) – The Markdown view/edit library that powers the Web UI's editing surface.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) – This decision is also superseded by this record.
