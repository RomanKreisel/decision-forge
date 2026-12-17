# Authoring demo packs

Demo packs are curated ADR corpora that `dfcli init --demo=<pack>` copies into a
new project. They are content, but they are also a test fixture: every pack must
pass the product's own validation and lint rules with zero findings.

## Layout

```
pkg/demopacks/
  demopacks.go        loader, manifest validation, status summary
  packs/<pack-id>/
    pack.yml          manifest (not copied into projects)
    <slug>_<uuid>.md  ADR files (copied verbatim)
```

`//go:embed packs` embeds the whole tree. `pack.yml` is never written to a
project; `Files()` returns only `*.md` and rejects any other file.

## Manifest

```yaml
schema: 1
id: recipe-box
product: Recipe and meal-planning web app
stack: PHP / Laravel
summary: One sentence shown in the pack table and the ADR.
focus: pricing, GDPR, growth
size: small # small | small-plus | medium | large
adr_count: 8
status_counts:
  accepted: 6
  superseded: 1
  rejected: 1
  deprecated: 0
  proposed: 0
date_range:
  - 2024-09-02
  - 2025-06-20
```

`adr_count` and the status histogram must match the files exactly;
`pkg/demopacks/demopacks_test.go` and `Pack.Check` enforce it.

## ADR rules

- Filename is `<kebab-case-of-H1>_<uuid-v4>.md`. The slug rules match
  `toKebab` in `pkg/adr/fs_adr_repository.go`: lowercase ASCII letters and
  digits are kept, everything else becomes `-`, runs collapse, edges trim.
- `id` is UUID v4 and must equal the filename UUID.
- `date` is `YYYY-MM-DD`, never in the future. Packs use fixed dates so output
  is deterministic.
- `status` is one of `accepted`, `superseded`, `rejected`, `deprecated`,
  `proposed`.
- `supersededBy` is the exact relative filename of the successor and is only
  set on `superseded` ADRs.
- Roles follow MADR 4.0. Every ADR has at least one `decision-makers` entry;
  `consulted` and `informed` are optional. Each entry has a name and an email
  address. Decision-makers may carry an optional `stance`
  (`agree`, `disagree`, or `neutral`); consulted and informed entries must not.
  Use fictional characters from well-known science-fiction series, never real
  people, and populate more than one role across each pack.
  Addresses live under themed fictional organizations (`union.example`,
  `new-republic.example`, `schnelle-raumverbände.example`,
  `united-federation-of-plants.example`). `.example` is reserved by RFC 2606
  and can never be registered or delegated, so these addresses stay fictional
  forever.
- Bodies hold exactly one H1 and use the default template sections:
  Context, Decision, Alternatives Considered, Consequences (Positive /
  Negative / Neutral), Relations.
- Every body starts with the marker
  `<!-- DEMO CONTENT (<pack-id>): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->`
  directly below the H1. The renderer hides it; readers and agents see it.
- Every `rejected`, `proposed`, `deprecated`, and `superseded` ADR lists the
  alternatives that were considered. Accepted quick calls may omit the section
  when there genuinely was no alternative; larger decisions should include it.
- The Alternatives Considered table lists only options that were **not**
  chosen. Never list the selected approach: the Decision and Consequences
  sections already cover it, and repeating it makes the record circular.
- Decisions link to the decisions they depend on. Supersession links are
  generated automatically; add explicit `## Relations` entries for key
  dependencies and rely on the keyword concepts for the rest. Never link from
  an accepted ADR to a superseded one.
- Markdown styling is deliberately limited: bold one key constraint, use
  inline code for technical terms, link to an official specification or
  documentation page when it helps, and add a fenced code example only when it
  explains the decision better than prose. No extra headings, tables, or HTML
  beyond the demo-content comment.
- Leave the template's instruction comments out; seeded files are finished
  records.

## Content rules

- 35-45% of the ADRs are business, product, legal, or organizational
  decisions; the rest are technical.
- Mix lengths: many quick calls (roughly 15-25 body lines), some standard
  decisions (40-60), and at least one long debate (100+ lines) in packs of 50
  or more. Real corpora are mostly small calls.
- Every pack tells one story over time: a founding decision, a constraint that
  forces a technical choice, a rejected obvious option, and a trade-off that
  was later superseded. Dates must make the supersession chain readable.
- Superseded ADRs keep their original body; the successor is a new file. Never
  rewrite history.
- Accepted ADRs must not link to superseded ADRs. Superseded ADRs link forward
  to their successor; the successor does not link back.
- Titles are unique within a pack, contain no further-mangled punctuation, and
  read as decisions ("Use X", "Reject Y"), not topics.

## Adding a pack

1. Create `packs/<id>/pack.yml` and the ADR files.
2. Run `go test ./pkg/demopacks/...`; the test installs every pack into a
   scratch project, loads it through `adr.NewFSAdrRepository`, runs
   `Corpus.LintAll`, checks the manifest histogram, dates, length tiers, and
   supersession chains.
3. Run `dfcli init --demo=<id>` in an empty directory, then `dfcli lint`, and
   browse the corpus with `dfcli web`.
4. Update the packs table in `README.md`.

Authoring is allowed to use a throwaway generator (for example under `tmp/`,
which is gitignored). The committed result is normal Markdown; nothing is
generated at runtime and no AI call is involved. `dfcli init --demo` adds the
corpus `README.md` and the console warning; those are written by the CLI, not
stored in the pack.
