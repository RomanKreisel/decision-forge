---
id: 11dce489-0a93-4f58-bf40-cb7986b6fa84
status: accepted
supersededBy: ""
date: 2026-11-28
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Data
  - Quality
---

# Demo corpora ship as static embedded packs

## Context

A new DecisionForge project has configuration, a template, and no ADRs. Many features stay hidden until the user has written a dozen records: cross-links and backlinks, supersession chains, status filters, search, lint output, and export. So evaluating the tool means inventing content first. Every demo or screenshot must also recreate that content by hand.

The corpus must look like a real project. It needs business and technical decisions, accepted and rejected ones, and decisions that were later replaced. It also needs small, ordinary decisions next to a few long debates. It must exercise the app at different scales. Generating that content at runtime from a model would be non-deterministic and would cost tokens on first run. It could also produce corpora that fail the product's own lint rules. Downloading it would add a network dependency to a local-first tool.

## Decision

### Seeding entry point

`dfcli init` accepts `--demo=<pack>`. When the flag is set, init creates the project as before. Then it writes the pack's ADRs into the configured ADR directory. `--demo=list` prints the available packs and writes nothing. It also works in an already initialized project. An unknown id fails before any file is written.

Seeding is refused when the project is already initialized or when the ADR directory already contains Markdown files. A demo corpus is never merged into a real one.

### Packs are static, embedded Markdown

Each pack is a directory under `pkg/demopacks/packs/<id>/`. It contains a `pack.yml` manifest and finished `*.md` ADRs. The files are embedded with `//go:embed`. There is no generation, no AI call, and no download. Files are written to `.decision-forge/local/demo-staging/` and then renamed into the ADR directory. On failure, the moved files and the staging directory are removed.

The manifest declares the id, product, stack, summary, size class, expected ADR count, status histogram, and date range. A pack must match its manifest.

### Pack ids are product names

Four packs ship, deliberately different in scale and problem:

| Pack | Product | Stack | ADRs |
| --- | --- | --- | --- |
| `recipe-box` | Recipe and meal-planning web app | PHP / Laravel | 8 |
| `expenses` | Employee expense and travel reimbursement, Android only | Java 21 / Spring Boot backend, Kotlin Android app | 18 |
| `livescores` | Live sports scores and push alerts | Go | 50 |
| `marketplace` | E-commerce marketplace | .NET 10, Python for ranking | 160 |

Ids name the product, not the stack. Every pack tells a different business story. A stack-named id would promise "same product, different technology," and that is not what ships. Stack-name aliases are not provided.

### Content rules

- Roughly 35–45% of the ADRs are business, product, legal, or organizational decisions; the rest are technical.
- Each pack mixes short decisions (15–25 lines), standard decisions (40–60 lines), and a few long debates (100–140 lines).
- Statuses cover the full enum where the size allows it: `accepted`, `superseded` (with the successor present), `deprecated`, `rejected`, and `proposed`.
- Each pack assigns people to more than one MADR role (`decision-makers`, `consulted`, or `informed`). No stance field exists.
- Fictional companies, people, and `.example` email addresses only. Dates are fixed in the past, so seeded output is deterministic.
- Every pack must pass `Validate`, the filename rules, and `LintAll` with zero findings, warnings included. Content that cannot pass the product's own checks does not ship.

### No persisted demo state

The chosen pack is not written to `.decision-forge/config.yml`. There is no config field and no migration. There is also no way to run seeding again against the same project. From the moment the content lands, the corpus is ordinary ADR content.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Generate the corpus at init time with the configured model | Unlimited variety; tiny binary | Non-deterministic; costs tokens on first run; may fail lint; needs a key before the first run |
| Download packs from a registry | No binary growth; packs updatable | Network dependency in a local-first tool; supply-chain and version surface; offline first run fails |
| One pack per stack under stack ids (`--demo=php`) | Matches how users pick a stack | Implies the same product in four stacks; hides the business dimension; needs an alias table |
| Bundle the corpus in the web UI only | No CLI change | Not real files; no lint, search, export, or Git visibility |
| Seed into any existing project on demand | Flexible | Mixes fiction into real corpora; invites accidental commits |
| Commit Go fixtures instead of Markdown | Cheap to assert | Content is not browsable or reviewable as ADRs |

## Consequences

### Positive

- A first run shows links, backlinks, supersession, filters, lint, search, and export immediately.
- The corpus is ordinary Markdown under Git: reviewable, greppable, and editable by the user after seeding.
- Deterministic content gives E2E tests and screenshots a stable baseline, including a 160-ADR stress case.
- Packs must pass lint, so the demo also serves as a regression corpus for validation rules.

### Negative

- The repository carries roughly 240 curated ADR files. They need editorial maintenance when rules or templates change.
- The `dfcli` binary grows by the embedded pack tree (well under 1 MB).
- Demo content can become out of date with the product's current terminology. Nothing forces a refresh.

### Neutral

- The flag adds a second init outcome to document and test.
- Packs are not localized. ADR text stays English even where the UI is translated.
- Because of the refusal rules, a user cannot add a second pack later without a new project.

## Relations

- [ADR structure definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — every seeded file must satisfy the frontmatter, filename, and supersession rules defined there.
- [Filesystem as the only storage and configuration source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — packs materialize as plain files; no index or database is introduced.
- [Domain boundary](the-domain-boundary-is-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) — demo corpora are ADR content, not a new product category.
