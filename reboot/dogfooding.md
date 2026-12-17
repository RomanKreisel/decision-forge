# Dogfooding Log

> **Started:** 2026-10-30, with slice 1 (`schema-and-corpus-alignment`)
> **Purpose:** record friction found while using DecisionForge on its own corpus.
> **Rule:** an entry names the observation, its impact, and its disposition. Fixes that
> belong to a later slice are linked to that slice instead of being fixed ad hoc.

Dogfooding restarts with slice 1 (see `realignment.md` §4.1). The product is used on this
repository's own `docs/adr/` corpus: create, edit, rename, supersede, lint, and browse.

## Entries

### DF-001 — Filename/slug drift was invisible to lint

- **Date:** 2026-10-30
- **Slice:** 1
- **Observation:** After migrating the corpus to H1 titles, two records had a filename
  slug that no longer matched `kebab(H1)`:
  `openapi-client-codegen-with-hey-api_ad74362d-…md` (title ended in "OpenAPI TS") and
  `ai-as-optional-feature_a21aed8d-…md` (title was "AI as an Optional Feature").
  `adr lint` reported neither.
- **Impact:** Renaming an ADR in the SPA changes the file name; a corpus that drifts
  silently makes `adr://` references look correct in one place and stale in another.
  Both files had to be found and renamed by hand, including inbound link updates.
- **Cause:** `lintWithFS` only appends filename-consistency findings to ADRs that already
  have findings. A clean ADR with a mismatched name never reaches the rule.
- **Disposition:** fixed the two files in slice 1; fix the lint aggregation so the
  filename check runs for every ADR (slice 1 follow-up, tracked here).

### DF-002 — The old `supersededBy` format could not express multi-target supersession

- **Date:** 2026-10-30
- **Slice:** 1
- **Observation:** The step-6 disposition maps several obsolete records to more than one
  new record. The old `supersededBy` was a single filename, so the additional targets had
  to be expressed as Relations links during migration.
- **Impact:** One-off migration logic (D9) instead of a schema that carries the relation.
  Readers see the first target in the metadata and the rest only in the body.
- **Disposition:** accepted for v1. `supersededBy` stays single-valued; additional
  supersession targets are ordinary Relations links. Revisit only if queries need the
  full set without parsing the body.

### DF-003 — Canonical serialization needed two non-obvious fixes

- **Date:** 2026-10-30
- **Slice:** 1
- **Observation:** Byte-stable round-trips failed for two reasons: `yaml.v3` quotes
  ISO dates (requiring a post-process to keep `date: 2026-06-01` unquoted), and a
  `notes: |` block scalar loses its trailing newline unless the frontmatter string is
  decoded with one, re-serializing as `notes: |-`.
- **Impact:** A save in the SPA could rewrite a record's bytes without a semantic change,
  producing noisy diffs and breaking the ETag assumption that unchanged content is
  byte-identical.
- **Disposition:** fixed in `pkg/adr` with golden round-trip tests
  (`marshalADR`, `quotedDateRe`, trailing-newline parse fix). Corpus re-serialized once.

### DF-004 — The tool ran blind on its own new corpus

- **Date:** 2026-10-30 (observed 2026-10-29, from step 6)
- **Slice:** 1
- **Observation:** While the 18 reboot ADRs used H1 titles and no `title` frontmatter,
  the old tooling required `title`. `adr list` showed empty titles and
  `npm run lint:adr` was red on its own corpus.
- **Impact:** Dogfooding was blocked exactly when the reboot corpus was written — the
  product could not validate the records that define it.
- **Disposition:** resolved by the slice-1 schema switch. Lesson recorded: schema and
  tooling must move in the same change, never corpus-first.

### DF-005 — Supersession chains need an explicit "target is accepted" rule

- **Date:** 2026-10-30
- **Slice:** 1
- **Observation:** `api-versioning-code-first…` points at
  `openapi-client-codegen-with-hey-api-openapi-ts…`, which is itself superseded by the
  single-contract record. A naive check that "the `supersededBy` target must be accepted"
  flags this legitimate chain.
- **Impact:** The lint rule has to follow the chain to its terminal accepted record
  rather than checking only the immediate target; otherwise real history looks broken.
- **Disposition:** corpus review follows the chain manually for now; make the rule
  chain-aware when the acceptance check is automated (slice 2/4 lint catalog).

## Related

- [`realignment.md`](realignment.md) — roadmap and the decision to restart dogfooding
  with slice 1.
- [`results/06-adr-corpus.md`](results/06-adr-corpus.md) — corpus disposition used during
  the migration.
