---
id: b86227f4-4f78-44bd-9c29-1d6159f61973
status: accepted
supersededBy: ""
date: 2026-11-09
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Records the web UI visual foundation introduced by the UI/UX visual refresh (phases A, B, C, F, G, H).
labels:
  - UX
  - Technology
  - Data
---

# Material 3 design system for the web UI

## Context

DecisionForge's Angular web UI shipped with Angular Material's stock Material 2 `indigo-pink` prebuilt theme, and no text font was installed. At runtime the body rendered in `Times New Roman`. Material 3 system tokens (`--mat-sys-*`) were empty. More than 60 hard-coded color literals bypassed the theme. Status pills had contrast as low as 2.26:1. The shell had no `<main>` landmark and no skip link. Loading states used ad hoc skeleton markup.

The UI is a local single-page application served by `dfcli web`. It must work offline, keep Angular Material as its component library, and stay within the ADR domain (browsing, searching, creating, editing and reviewing ADRs). Project configuration lives in `.decision-forge/config.yml`. That file must remain the source of truth for project settings, not for per-user display choices.

## Decision

Adopt a **Material 3 design system** for the DecisionForge web UI with these rules:

- **Theming.** Remove the Material 2 prebuilt theme and define the theme once in SCSS with `@angular/material`'s `mat.theme()` API. Use `mat.$azure-palette` as the primary (forge blue) palette and `mat.$orange-palette` as the tertiary (ember) palette at density `0`.
- **Light and dark.** Use `color-scheme: light dark` / `theme-type: color-scheme` so one token set supports both schemes. The default follows the operating system; users can override it to light or dark. Theme state is applied to the document (`color-scheme` and a `data-df-theme` attribute) before the first render so the page does not flash.
- **Typography.** Self-host **Inter Variable** via `@fontsource-variable/inter` and set it through the Material typography map (`plain-family` and `brand-family` use `'Inter Variable'` with a system sans-serif fallback). Use `body { font: var(--mat-sys-body-medium); }`. Use a system monospace stack for code and metadata. Do not load fonts from an external CDN.
- **Token contract.** Components consume Material system tokens (`--mat-sys-*`) and a small set of app tokens for spacing (`--df-space-*`), radius (`--df-radius-*`), content width (`--df-content-max`), and motion (`--df-motion-*`, `--df-ease-standard`). Component styles do not contain raw hex color literals except in the dedicated status-palette module (`shared/adr-status.ts`) and documented editor overrides. The editor overrides are out of scope for the visual refresh.
- **Accessible status colors.** ADR status meanings keep their established hues (proposed blue, accepted green, deprecated amber, superseded violet, rejected red). Role labels use neutral surface colors. The palette is defined as light/dark foreground/background pairs with WCAG AA contrast (≥ 4.5:1 for text) and used through shared helpers, not inline hex values in components.
- **User preferences.** Theme (`system|light|dark`), language (`auto|en|de`), editor surface (`markdown|wysiwyg`), editor tab (`write|preview`), chat mode (`read|edit`), review mode (`blocks|file`), and the collapsed state of the two AI reading surfaces are stored through `GET/PATCH /api/ui-state`. The file is in the OS user config directory, keyed by `project_id` (`<user config dir>/decision-forge/settings/<project_id>/ui-state.yml`, or `DecisionForge` on Windows). These preferences are never stored in browser storage. They are never written to `.decision-forge/config.yml` and never placed inside the repository. The SPA loads them before the first render and writes each change through the API. Language changes update Transloco's active language and `<html lang>`. The editor keys are restored on every editor mount. So the last Write/Preview and Markdown/WYSIWYG state survives navigation, reloads and a new `dfcli web` session. Browser storage cannot be the preference store: by default, `dfcli web` uses an ephemeral port, so every run starts on a new origin. A configured fixed port keeps the origin stable, but the server-side file remains the source of truth either way.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep the Material 2 prebuilt `indigo-pink` theme and patch component colors | Minimal migration work; familiar starting point | Leaves Material 3 system tokens unavailable to the existing token-based code. Keeps the default starter look and makes light/dark and typography inconsistent with the product direction. |
| Adopt a non-Material design system or component library | Maximum visual freedom | Violates the accepted Angular Material ADR; increases migration risk; adds a second component ecosystem to maintain |
| Store theme/language in `.decision-forge/config.yml` | Preferences travel with the project | Appearance preferences are app-owned state, not project content. `config.yml` is tracked and hand-edited, so per-user choices would create surprising shared state and merge noise. Their place is the per-project user config dir. |
| Store preferences in browser `localStorage` | No server round-trip | By default, `dfcli web` uses an ephemeral port, so every run is a new origin and the store appears empty; a fixed port keeps the origin stable, but the server file remains the source of truth. |
| Load Inter from a remote font CDN | Simple setup | Needs network access and adds an external dependency to a local, offline-capable application |

## Consequences

### Positive

- The web UI gets a consistent, branded Material 3 foundation with working system tokens, self-hosted typography, and built-in light/dark support.
- Hard-coded color usage is constrained to a small, testable surface, making contrast and theme behavior easier to verify.
- Per-user appearance preferences stay local to the project and survive ephemeral ports, reloads, and restarts without polluting the tracked project configuration.

### Negative

- The Material 3 token migration and tokenization work touch many UI files and require coordinated test and E2E updates.
- Inter Variable adds font assets to the web UI bundle/output.
- Preferences are not committed with the project; clones/worktrees on the same machine share them through the keyed user config directory, while other machines do not.
- Components that still need local color exceptions (status palette, editor overrides) require discipline to keep the exception list small.

### Neutral

- The decision uses Material 3 APIs available in the current Angular Material version; future Material upgrades remain aligned with the Angular team's release cadence.
- The editor internals (Milkdown/Crepe and CodeMirror) remain governed by existing editor decisions and are only themed at their integration boundary.

## Relations

- [angular-material-as-ui-component-library](angular-material-as-ui-component-library_a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d.md) – implements the deliberate Material theming effort anticipated by that ADR
- [angular-with-signals-for-frontend](angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md) – theme and language preferences are modeled with Signals
- [markdown-source-with-live-preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) – constrains the visual refresh to keep the editor stack and the H1-as-title rule
- [filesystem-as-the-only-storage-and-configuration-source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) – explains why app-owned preferences live in a git-ignored state file, not project config
- [app-owned-state-lives-under-decision-forge-never-in-the-adr-directory](app-owned-state-lives-under-decision-forge-never-in-the-adr-directory_5fc1a55e-a58e-4a2e-8146-1f7704452424.md) – puts per-user preferences in the OS user config dir and keeps `config.yml` for shared project config
- [temporary-web-ui-sessions-and-windows-desktop-launch](temporary-web-ui-sessions-and-windows-desktop-launch_8a81ae74-fa0d-459b-a5cb-c000db91cf21.md) – why the origin changes between runs and browser storage cannot hold preferences
- [the-domain-boundary-is-architectural-decision-records](the-domain-boundary-is-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) – limits the refresh to ADR browsing, searching, creating, editing, and reviewing surfaces
