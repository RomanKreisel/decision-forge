---
id: 7ba2e4ec-6224-4649-9758-b1edd3c30db7
status: accepted
supersededBy: ""
date: 2026-06-12
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - UX
  - Data
  - Technology
---

# Transloco for Web UI Translations

## Context

The SPA has German-speaking users, including its author, and the product is documented in English. The first system started with German and English and then accumulated hardcoded strings and inconsistent stances. Retrofitting localization is expensive and usually leaves half-translated error states.

The corpus itself is English. The CLI is used in scripts and logs, where one language is simpler and safer. The SPA is the only surface that needs translation.

## Decision

The SPA uses **Transloco** for localization from day one.

- Supported locales: **German (`de`)** and **English (`en`)**. English is the fallback.
- Translation keys live in JSON files under the SPA's assets, organized by feature. Components use the Transloco directive or service; no user-visible string is hardcoded.
- All UI states are translated: navigation, forms, validation messages, empty states, errors, confirmation dialogs, and the AI diff/confirmation flow.
- The selected language persists in local storage and is applied on startup. The default follows the browser language if supported, otherwise English.
- Domain values (`proposed`, `accepted`, `superseded`, `rejected`, `deprecated`) are translated for display but never stored translated.
- Dates are formatted with the locale; the stored date remains ISO 8601.
- Plural and interpolation use Transloco's ICU support.
- The CLI and its output are **English only**. The CLI has no i18n layer.
- ADRs, code comments, and project documentation are **English only**, as decided for the reboot.
- Error messages that originate in the service are stable codes plus an English fallback; the SPA maps codes to localized text.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Transloco in the SPA, English CLI (chosen) | Runtime language switch; simple JSON keys; good Angular fit | One more dependency; discipline required to avoid hardcoded strings |
| Angular built-in i18n | Official; compile-time safety | One build per locale; poor fit for runtime switching; awkward for a local app |
| ngx-translate | Mature | Transloco is the more actively maintained Angular-native choice and was already evaluated |
| English only | Least work | Excludes the German-speaking user base and the author's own preference |
| Machine translation at runtime | No translation files | Unreliable for UI and error text; network dependency; privacy |

## Consequences

### Positive

- German and English are equal from the first release.
- A language switch does not require a rebuild.
- Stable service error codes make localization reliable.
- The CLI remains script-friendly and log-friendly.

### Negative

- Every new string needs two entries; the build should fail on a missing key.
- Transloco's runtime lookup is slightly slower than compiled strings (irrelevant at this scale).
- Translation quality still needs a human review.

### Neutral

- The corpus is English; translated UI labels do not change the documents.
- Locale selection is a UI preference, not project configuration.

## Relations

- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the English-only surface.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the English corpus.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) — the main localized surface.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) — a flow whose states must all be translated.