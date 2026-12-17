---
id: 4b8d2f1a-9c3e-4a6b-8f7d-2e5c1a9b3d40
status: accepted
supersededBy: ""
date: 2026-11-19
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
  - Reliability
---

# ADR identity is the frontmatter UUID

## Context

An ADR lives in a Markdown file named `<kebab-case-title>_<uuid>.md`. Both parts
are visible and both have been treated as identity: a title change renamed the
file on write and rewrote every reference to it, which made a one-field edit a
multi-file, destructive operation. External writers (IDEs, scripts, agents) can
retitle a file or move it at any time, and the app cannot win that race by
rewriting harder.

## Decision

- **The frontmatter `id` is the only identity.** Reads, updates, reverts, and
  reference resolution all target the UUID. Two files claiming one UUID are an
  ambiguity error, never a silent pick.
- **The filename slug and reference slugs are derived caches.** They exist for
  humans and plain Markdown viewers. They may be stale without breaking an
  identity lookup, and they are never part of a write's compare-and-swap.
- **Every write path writes content in place.** Create, update, apply, and
  revert never rename a file. An update resolves the target by UUID at its
  current path and replaces the bytes there.
- **`adr lint --fix` is the only rename path.** The corpus fixer renames every
  file whose slug no longer matches its title and rewrites inbound body links
  and `supersededBy` values by UUID in the same run. A rename therefore happens
  as an explicit maintenance action, not as a side effect of editing a title.
- **A filename UUID mismatch is never auto-fixed.** When the UUID in the
  filename contradicts the frontmatter `id`, either value could be the intended
  identity; rewriting one would guess. The corpus is refused for writes with an
  `ErrIdentityDamaged` conflict naming both values and the manual resolutions,
  and lint reports it as an error until a human resolves it.
- **A stale title slug is a normal, repairable state.** Lint reports it, the UI
  shows a filename banner, and the fixer owns the repair. It never blocks a
  save.

## Consequences

### Positive

- A title edit is one file and one atomic write.
- The destructive window of the old rename path (new file written, old file
  removed, references rewritten) disappears from every normal write.
- External writers can move or retitle a file without corrupting identity;
  the fixer reconciles names and links afterwards.

### Negative

- A retitled ADR keeps its old filename until the fixer runs, so the corpus can
  show a filename finding in the meantime.
- Reference repair is an explicit second step, not automatic on save.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| UUID identity with a deferred fixer (chosen) | One atomic write; external-writer safe; one repair surface | A visible pending-rename state |
| Filename as identity | Human-obvious | Any retitle rewrites the corpus and races every writer |
| UUID plus an index file | Fast lookups | A second source of truth that can drift and needs its own repair |
| Rename on every title change with a journal | Transparent filenames | The destructive multi-file window and recovery state return |

## Related

- [External-writer-safe corpus writes](external-writer-safe-corpus-writes_287a088d-7b11-4f3b-ac14-93ac65536b6f.md)
- [Canonical ADR references](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md)
