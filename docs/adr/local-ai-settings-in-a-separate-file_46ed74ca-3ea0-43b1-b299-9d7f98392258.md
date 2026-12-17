---
id: 46ed74ca-3ea0-43b1-b299-9d7f98392258
status: accepted
supersededBy: ""
date: 2026-12-03
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  AI settings are local developer state, not shared project configuration. The file is created automatically, is editable by hand, and is validated against the selected provider catalog before settings can be saved or chat can start with an unavailable model.
labels:
  - Data
  - AI
  - Process
---

# Local AI Settings in a Separate File

## Context

DecisionForge stores project-wide settings in `.decision-forge/config.yml`: the
ADR directory and the template registry. That file is intended to be committed
and shared, so every collaborator works against the same corpus layout.

AI settings are different. The provider, plan, model IDs, prompts, cost cap, and
run timeout describe how one developer runs AI on this machine. A teammate may
use a different provider, a different model, or no AI at all. Committing those
choices leaks personal preferences, causes pointless merge conflicts, and can
silently send project content through a provider the user did not choose.
Credentials already live in the OS keychain for the same reason.

The existing alternatives are unsuitable. Keeping AI settings in `config.yml`
shares them. Moving them to `.decision-forge/ui-state.yml` hides them from the
CLI and misclassifies them as browser presentation state. Browser storage is
origin-scoped and resets because `dfcli web` uses an ephemeral port.

Selected models also age: a provider retires a model, or the user switches
provider, and a saved model no longer exists. A configuration that names a
missing model must be repairable rather than silently falling back to another
model or failing later inside a chat run.

## Decision

AI settings live in the project-local, gitignored
`.decision-forge/ai-settings.yml`.

- The file contains the AI switch, provider, OpenCode plan, chat/summary/search/
  embedding models, editable prompts, cost cap, run timeout, web-search provider,
  and the automatic undo-retention policy. Project-wide settings (`adr_dir`,
  templates, attachments, watcher) stay in `config.yml`.
- It is created automatically with defaults by `dfcli init` and by any
  configuration load when it is missing. A CLI command therefore leaves a valid
  local file behind even when the web UI has never run.
- Existing `ai_*` keys in `config.yml` are migrated into the new file and removed
  from the shared file on the first load. The migration preserves custom values
  and unknown `config.yml` keys.
- The file can be edited in Settings, through `PUT /api/config`, or by hand. The
  API reads both files and uses a combined ETag so a manual edit invalidates a
  stale form. Unknown keys and comments in either file survive a save.
- `.decision-forge/ai-settings.yml` is added to the project `.gitignore`
  automatically; it is never committed.
- Before Settings persist a selection, every selected role (chat, summary,
  search, embedding) is checked against the selected provider's catalog when
  that catalog can be read. Missing or `available: false` models reject the save
  with a stable message. The UI expands the Advanced panel, scrolls to the first
  affected box, and shows the error there. A catalog transport failure does not
  block an offline save; the connection tests report reachability separately.
- When the chat drawer opens, it refreshes the chat catalog. If the saved chat
  model is missing or unavailable, sending is blocked, the picker opens, and the
  composer stays disabled until an available model is chosen. Persisting that
  one choice validates only the roles whose effective model changed, so chat can
  be repaired even while another role still needs attention.
- The scripted `fake` provider is exempt from catalog availability checks because
  it has no external catalog and is used for deterministic tests and demos.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Keep AI settings in `config.yml` | One file; existing contract | Commits personal provider/model choices; merge conflicts; sends content through a teammate's provider |
| Move AI settings to `ui-state.yml` | Already gitignored | Misclassifies runtime AI configuration as browser presentation state; hides it from CLI semantics |
| Browser `localStorage` | No file | Origin-scoped; resets on every `dfcli web` port; unavailable to the CLI |
| Global user config outside the project | Truly personal | Does not travel with a project checkout; cannot be inspected or repaired beside the project |
| Separate AI file (chosen) | Personal, gitignored, CLI-visible, hand-editable, migratable | Two configuration files and a combined ETag to maintain |

## Consequences

### Positive

- Teammates can share a project without sharing provider choices, models, or run
  limits.
- The CLI creates and reads the same local settings the web UI uses.
- Manual edits are supported, and a stale settings form is detected through the
  combined ETag.
- Retired models fail visibly at save or at chat start instead of producing a
  confusing provider error later.

### Negative

- Configuration code must load, merge, validate, and save two files.
- A project can have a valid `config.yml` and an invalid local AI file; the
  settings page must explain and repair that state.
- Catalog-based save validation adds a provider request; offline saves are
  intentionally allowed, so an unavailable model can still be written by hand
  until the catalog is reachable.

### Neutral

- AI settings remain project-scoped even though they are not shared.
- The file joins `ui-state.yml` and the chat/undo journal as local state; unlike
  them it is also consumed by non-UI CLI paths.

## Relations

- [OpenCode as a Second AI Provider](opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md) — the provider, plan, and model defaults this file stores.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — credentials stay in the keychain; this file holds no secrets.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — local opt-in and fail-closed behavior.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the runtime that consumes these settings.
