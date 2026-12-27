---
id: 5fc1a55e-a58e-4a2e-8146-1f7704452424
status: accepted
supersededBy: ""
date: 2026-11-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
  - Process
  - Security
---

# App-owned state lives under .decision-forge/, never in the ADR directory

## Context

The app keeps state that is not user content and not a derived cache. This includes the undo journal with its pending change sets. It also includes future server-side bookkeeping that a run needs to survive a reload or a restart.

Browser storage is the wrong home. `dfcli web` starts the local service on an ephemeral port unless one is configured. Browser storage is tied to an origin, so every start gives a new origin and a store that looks empty. Durable state must live on the server.

Where that state lives is still open. There are two temptations: inside the ADR directory, where the tool already writes, or in Git, because it is just another file.
[Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)
already puts the undo store under `.decision-forge/chat/changes/`, and
[Immediate Agent Writes with an App-Owned Undo Journal](immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md)
defines what it holds. What is missing is the rule that covers both.

## Decision

### Placement

App-owned, project-local state lives under the project's `.decision-forge/` directory. It never lives inside the ADR directory. Personal settings that must never enter a repository live in the OS user config directory (see below). The ADR directory holds what a human authors — ADRs, attachments, templates — plus the derived caches of
[Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md).
Nothing that exists only for the running app may appear there.

State is therefore invisible to the corpus: it is not listed, searched, linted, exported, or counted as an ADR.

### Not part of the repository

App-owned state is never tracked by Git. `.decision-forge/.gitignore` ignores project-local runtime state (chat transcript, undo journal). The writing app makes sure this rule exists, so nobody commits it by accident.

Personal preferences and AI/runtime settings are not project-local state. They live outside every repository in the OS user config directory, keyed by the project's stable `project_id` (`ui-state.yml`, `ai-settings.yml`). Clones and worktrees with the same project ID share them on that machine. They are never committed, and no project `.gitignore` rule protects them because there is nothing in the repository to ignore.

**One exception:** `.decision-forge/config.yml` is shared, hand-editable, tracked project configuration only — corpus layout, templates, labels, attachments, and the project ID. Personal settings live outside the repository.

### Lifetime and safety

- State is **bounded** by count, size, and age. Unbounded growth is a bug, not a setting.
- **Deleting `.decision-forge/` never loses a decision.** Only convenience is lost: pending changes cannot be reviewed and must be redone.
- The server is the only writer. The browser may ask for changes but never stores durable state.
- A store that is missing, empty, or unreadable counts as empty. It never blocks startup or a corpus read.

Transient browser values — a bootstrap token, unsent composer text — are out of scope.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Browser storage only | No server files; simple | Limited to one origin, so an ephemeral port rules out durable state |
| State inside the ADR directory | One directory | Adds non-ADR files to the corpus; risks listing, linting, exporting, and accidental commits |
| Git-tracked state file | Shareable across clones; history | Merge conflicts on every run; state is not a decision and its history adds noise |
| In-memory state only | Simple lifecycle | Lost on restart; pending changes cannot be reviewed after a crash |

## Consequences

### Positive

- Pending changes survive a reload and a restart. This makes review after a write trustworthy.
- The corpus holds exactly what a human authored plus disposable caches.
- Removing all app state is one directory delete and never costs a decision.
- A new kind of state has a known home instead of inventing its own.

### Negative

- State is not shared with other clones, so pending changes do not follow the user between machines.
- Bounding and pruning must be implemented and tested, or the store grows without limit.
- Two `.gitignore` files matter now — one for caches, one for app state — and both must be created for older projects.

### Neutral

- `.decision-forge/` is mixed: ignored state next to a deliberate configuration file.

## Relations

- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the configuration file that is the exception here.
- [Immediate Agent Writes with an App-Owned Undo Journal](immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md) — the state this rule was written for.
- [Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md) — the other category of non-content files.
- [Temporary Web UI Sessions and Windows Desktop Launch](temporary-web-ui-sessions-and-windows-desktop-launch_8a81ae74-fa0d-459b-a5cb-c000db91cf21.md) — why the origin is not stable across starts.
- [External-writer-safe corpus writes](external-writer-safe-corpus-writes_287a088d-7b11-4f3b-ac14-93ac65536b6f.md) — why state must stay outside the corpus.