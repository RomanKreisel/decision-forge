---
id: dc086a5b-c580-4f15-9e76-0e42f8fbce3c
status: accepted
supersededBy: ""
date: 2026-12-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: Name check performed 2026-12-16 by fetching the candidate domains and reading decisionforge.net's sitemap; decisionforge.com was verified manually in a browser (blank page). No trademark search was done. The decisionforge.dev and .app entries could not be classified conclusively.
labels:
  - Product
---

# Keep DecisionForge despite the decisionforge.net name collision

## Context

DecisionForge has been the working name of this project since its first records, and the name was never formally checked. A name check in December 2026 found that `decisionforge.net` is in use by an unrelated project, and that other TLDs of the same word are partly taken as well. The question was whether to rename the product (and, in a wider variant, to invent an organization name that could carry several products) or to keep the name.

### What is at decisionforge.net

- A consumer-facing portal of small, single-purpose AI tools. Its `sitemap.xml` lists 29 URLs, among them a deal finder, a morel hunter, a hail-impact tracker, a storm tracker, a wildfire tool, food intelligence, an event scout, a relocation tool, a garden guide, a learning tool and a truth archive, plus `/request-a-tool` and `/vendor-visibility`.
- None of the tested tools returns any usable result, even though they appear to be freely accessible. So far the site looks like a mock.
- There is no ADR, documentation, architecture, Git or CLI capability anywhere in that product list. The overlap is the word mark, not the product.

### Domain survey (2026-12-16)

Surveyed to record how crowded the name is in other TLDs. The result is background information only.

| Domain | Status | Finding |
| --- | --- | --- |
| `decisionforge.net` | taken | AI-powered consumer tools portal (see above) |
| `decisionforge.org` | taken | Serves "DomSmidr — Structured decision analysis"; a topically adjacent decision tool |
| `decisionforge.com` | taken | Checked manually in a browser: the page stays blank |
| `decisionforge.dev` | ambiguous | Host answers, TLS handshake fails |
| `decisionforge.app` | ambiguous | Host answers, TLS handshake fails |
| `decisionforge.de`, `.io`, `.ai`, `.eu`, `.cloud` | no host | No DNS record at check time |

### Forces

- The name describes the domain exactly, and it is already baked into the artifacts: the module path, the `dfcli` binary and the `DecisionForge.exe` desktop launcher, the `.decision-forge/` state directory, `config.yml`, and the `adr://` reference form.
- Every rename candidate evaluated in this round collided with something: forge-class words (Anvil, Smithy, Crucible), character and glyph names (Interrobang, Asterism, Octothorpe, Pilcrow, Fleuron), German tool words (Werkzeugkasten, Werkzeugkiste, Werkzeug), record and archival words (Cartulary, Chancery, Colophon, Waystone), and short product names (Datum, Recital, Ratify, Touchstone). Free names were consistently dictionary words in a crowded namespace.
- Keeping the name costs search visibility and leaves a legal tail; renaming costs a full rebrand and buys a name nobody liked.

## Decision

Keep **DecisionForge** as the product name and accept the collision as a known, documented risk.

- **The collision is tolerated, not resolved.** The two products do not share a market: consumer AI utility pages versus a local-first ADR tool for developers. Confusion in the trade sense is unlikely, and no ADR, documentation or developer-tool overlap exists today.
- **Mitigations instead of a rename.** The project keeps `dfcli` and `DecisionForge.exe` as binary names, keeps the canonical `adr://` reference form, and positions itself in the README and the documentation by domain (architecture decision records), not by name.
- **No trademark claim on the bare word.** "DecisionForge" is used as a project and product name, not as a registered mark; no legal action is planned against the other site.
- **The name can become the umbrella for a product family.** `DecisionForge` stays the name of the ADR product. The same `-Forge` scheme leaves room for sibling names of separate products: **EstimationForge** (planning poker), **TicketForge** (Git-based, offline ticket system), and further `<Topic>Forge` names as they arise (for example a container-based CI/CD system). Whether such sibling products are ever built is left open.
- **Sibling products are separate products, not features.** The domain boundary in [Domain Boundary for this project are architectural decision records](domain-boundary-for-this-project-are-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) continues to apply unchanged to DecisionForge itself: planning poker, issue trackers and CI/CD remain out of scope for this product and would live in their own product under the shared name. The neutral consequence recorded there — that the name aligns with the domain and no rebranding is needed — still holds.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Rename to an invented organization name plus generic product names (`<Org> Decisions`, `<Org> Estimations`, …) | No collision; a clean umbrella for a product family; product names stay descriptive | No candidate survived checking — GitHub handles, npm names and existing products collided everywhere; generic product names are not searchable or protectable on their own; full rebrand of module path, binaries, directories and docs |
| Rename to a forge-class word (Anvil, Smithy, Crucible, …) | Keeps the established metaphor and the `-Forge` reading | All evaluated candidates are taken by existing software (anvil.works, the AWS Smithy IDL, Crucible) or are heavily used |
| Rename to a glyph or character name (Interrobang, Asterism, Octothorpe, …) | Distinctive, short, no metaphor baggage | Every exact GitHub handle checked is taken; the words are dictionary entries in a crowded namespace |
| Rename to a German tool or craft word (Werkzeugkasten, Werkzeugkiste, …) | Low English dictionary collision | Generic words, weak as marks, poor searchability; `Werkzeugkiste` is an existing developer-tooling organization and `Werkzeug` a well-known Python library |
| Rename to a record or archival word (Cartulary, Chancery, Colophon, Waystone, …) | Semantically close to what an ADR is | None convinced; several handles and products already in use; no clear win over the current name |
| Rename to a short verb or noun for the act (Datum, Recital, Ratify, Touchstone) | Strong CLI verb reading (`ratify new "…"`) | Rejected on taste; also generic words with noisy search results |

## Consequences

### Positive

- No rebrand: module path, `dfcli`, `DecisionForge.exe`, `.decision-forge/`, the configuration files and the `adr://` references stay as they are.
- The name still states what the product does, and it leaves room for a product family (`EstimationForge`, `TicketForge`, …) without a second naming exercise.
- The collision is on record with the evidence behind it, so the question does not have to be re-litigated from scratch.

### Negative

- Search results for "DecisionForge" are shared with a consumer AI portal; the project wins no search monopoly on its own name.
- The bare word is weak as a mark, and the `.com`, `.net` and `.org` forms are held by others.
- There is a residual risk that the other site grows into developer tooling or that a third party registers confusingly similar names.

### Neutral

- The `.org` domain hosts a decision-analysis product, so the name space is crowded beyond the one site that triggered this decision.
- The `-Forge` suffix can serve as a naming convention for sibling products rather than only describing one product.
- Sibling products such as EstimationForge and TicketForge are named here as possible names only; none of them is decided and none is in scope for this product.

## Relations

- [Domain Boundary for this project are architectural decision records](domain-boundary-for-this-project-are-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) – Defines what DecisionForge the product covers; this ADR keeps that boundary intact while separating the product name from the product family name.