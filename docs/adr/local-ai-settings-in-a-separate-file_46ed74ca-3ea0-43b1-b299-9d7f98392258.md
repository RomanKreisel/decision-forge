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
  Personal settings are local developer state, not shared project configuration.
  They live in the OS user config directory keyed by project_id, are created
  automatically with in-code defaults, and are validated against the selected
  provider catalog before settings can be saved or chat can start with an
  unavailable model.
labels:
  - Data
  - AI
  - Process
---

# Local AI Settings in a Separate File

## Context

DecisionForge stores shared project settings in `.decision-forge/config.yml`:
the ADR directory, template registry, labels, attachment policy, and the stable
`project_id`. That file is committed and shared, so every collaborator works
against the same corpus layout.

AI and personal runtime settings are different. The provider, plan, model IDs,
prompts, cost cap, run timeout, watcher behavior, and undo-retention policy
describe how one developer runs DecisionForge on this machine. A teammate may
use a different provider, a different model, or no AI at all. Committing those
choices leaks personal preferences, causes pointless merge conflicts, and can
silently send project content through a provider the user did not choose.

A project-local gitignored file is not a trust boundary. `.gitignore` prevents
accidental commits, not deliberate ones: a cloned or extracted repository can
contain `.decision-forge/ai-settings.yml` outside `.gitignore`, or an attacker
can change `.gitignore` to include it. Because the app read that file from the
project directory, a planted file could alter another user's provider, models,
prompts, and cost caps. App-owned personal state must therefore never live
inside a git-trackable project directory.

Credentials already live in the OS keychain for the same reason. Browser
storage is wrong too: `dfcli web` uses an ephemeral port by default, so every
run starts on a new origin and resets origin-scoped storage. The launcher
already uses the OS user config directory, so its location is established.

Selected models also age: a provider retires a model, or the user switches
provider, and a saved model no longer exists. A configuration that names a
missing model must be repairable rather than silently falling back to another
model or failing later inside a chat run.

## Decision

Personal AI and runtime settings live in the **OS user config directory**, one
directory per project keyed by the stable `project_id` from `config.yml`:

- Windows: `%APPDATA%\DecisionForge\settings\<project_id>\ai-settings.yml`
- Linux/macOS: `<os.UserConfigDir()>/decision-forge/settings/<project_id>/ai-settings.yml`
  (e.g. `~/.config/decision-forge/settings/<project_id>/ai-settings.yml` on Linux)

`clone` and worktree copies with the same `project_id` share these settings on
the same machine, while the file can be deleted or moved to break sharing.
`project_id` is a sharing key for clones and worktrees, not a security boundary.

- The file contains the AI switch, provider, OpenCode plan, chat/summary/search/
  embedding models, editable prompts, cost cap, run timeout, web-search
  provider, automatic undo-retention policy, sidecar auto-update toggle, and
  corpus watcher settings (`watcher_enabled`, `watcher_debounce_ms`).
  Shared project settings (`adr_dir`, templates, labels, attachments, project
  ID) stay in `config.yml`.
- It is created automatically with defaults from code by `dfcli init` and by any
  configuration load when it is missing. A CLI-only project therefore leaves a
  valid personal file behind even when the web UI has never run.
- Legacy repo-local `.decision-forge/ai-settings.yml` files and legacy `ai_*` /
  watcher keys embedded in `config.yml` are **not read or migrated** (pre-1.0).
  Missing personal settings start from the in-code defaults; saving
  `config.yml` removes legacy personal keys from the shared file.
- No project `.gitignore` entry is written for `ai-settings.yml`. The file
  lives outside the repository and is never committed.
- The file can be edited in Settings, through `PUT /api/config`, or by hand. The
  API reads `config.yml` and the personal file and uses a combined ETag so a
  manual edit invalidates a stale form. Unknown keys and comments survive a
  save.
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
| Keep a project-local gitignored `ai-settings.yml` | Beside the project; easy to inspect | `.gitignore` is not a trust boundary: a clone can plant the file and alter the victim's provider, models, prompts, and caps |
| Move AI settings to `ui-state.yml` | Same user-local location | Misclassifies runtime AI configuration as browser presentation state; couples config ETags to UI preference writes |
| Browser `localStorage` | No file | Origin-scoped; resets on every `dfcli web` port; unavailable to the CLI |
| OS user config keyed by `project_id` (chosen) | Personal, outside Git, shared across clones/worktrees, CLI-visible, hand-editable | Path depends on the OS user config directory; no migration from legacy files |

## Consequences

### Positive

- Teammates can share a project without sharing provider choices, models, or run
  limits.
- A planted repository file cannot alter personal settings; app-owned state
  lives outside any git-trackable directory.
- The CLI and web UI read and write the same per-project personal settings.
- Manual edits are supported, and a stale settings form is detected through the
  combined ETag.
- Retired models fail visibly at save or at chat start instead of producing a
  confusing provider error later.

### Negative

- Configuration code loads and saves two locations: shared `config.yml` and the
  OS user config file.
- A project can have a valid `config.yml` and an invalid personal settings file;
  the settings page must explain and repair that state.
- Catalog-based save validation adds a provider request; offline saves are
  intentionally allowed, so an unavailable model can still be written by hand
  until the catalog is reachable.
- Users upgrading pre-1.0 re-enter personal settings; no legacy migration is
  attempted.

### Neutral

- Personal settings remain project-scoped even though they are not shared.
- The file joins `ui-state.yml` in the OS user config directory; unlike
  `config.yml`, neither is ever tracked by Git.

## Relations

- [OpenCode as a Second AI Provider](opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md) — the provider, plan, and model defaults this file stores.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — credentials stay in the keychain; this file holds no secrets.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — local opt-in and fail-closed behavior.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the runtime that consumes these settings.
- [App-owned state lives under .decision-forge/, never in the ADR directory](app-owned-state-lives-under-decision-forge-never-in-the-adr-directory_5fc1a55e-a58e-4a2e-8146-1f7704452424.md) — personal settings live outside the repository in the OS user config dir; `config.yml` remains shared project config only.
