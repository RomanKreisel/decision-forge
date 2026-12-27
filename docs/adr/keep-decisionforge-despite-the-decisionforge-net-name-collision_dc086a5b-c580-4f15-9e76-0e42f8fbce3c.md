---
id: dc086a5b-c580-4f15-9e76-0e42f8fbce3c
status: accepted
supersededBy: ""
date: 2026-12-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: The name check was done on 2026-12-16 by fetching the candidate domains and reading the decisionforge.net sitemap. decisionforge.com was verified manually in a browser (blank page). No trademark search was done. The decisionforge.dev and .app entries could not be classified conclusively.
labels:
  - Product
---

# Keep DecisionForge despite the decisionforge.net name collision

## Context

DecisionForge has been the working name of this project since its first records. Nobody formally checked the name before. A name check in December 2026 found that an unrelated project uses `decisionforge.net`. Some other TLDs of the same word are also taken. The question was whether to rename the product or keep the name. A wider variant of the rename question was to invent an organization name that could carry several products.

### What is at decisionforge.net

- A public portal of small AI tools, each with one purpose. Its `sitemap.xml` lists 29 URLs. These include a deal finder, a morel hunter, a hail-impact tracker, a storm tracker, a wildfire tool, food intelligence, an event scout, a relocation tool, a garden guide, a learning tool and a truth archive, plus `/request-a-tool` and `/vendor-visibility`.
- None of the tested tools returns a usable result, even though they seem to be free to use. So far the site looks like a mock.
- None of the tools in that list involves ADRs, documentation, architecture, Git or a CLI. The overlap is the word mark, not the product.

### Domain survey (2026-12-16)

These domains were checked to record how crowded the name is in other TLDs. The result is background information only.

| Domain | Status | Finding |
| --- | --- | --- |
| `decisionforge.net` | taken | AI-powered consumer tools portal (see above) |
| `decisionforge.org` | taken | Serves "DomSmidr — Structured decision analysis"; a decision tool in a related field |
| `decisionforge.com` | taken | Checked manually in a browser: the page stays blank |
| `decisionforge.dev` | ambiguous | Host answers, TLS handshake fails |
| `decisionforge.app` | ambiguous | Host answers, TLS handshake fails |
| `decisionforge.de`, `.io`, `.ai`, `.eu`, `.cloud` | no host | No DNS record at check time |

### Forces

- The name describes the domain exactly. It is also already part of the artifacts: the module path, the `dfcli` binary and the `DecisionForge.exe` desktop launcher, the `.decision-forge/` state directory, `config.yml`, and the `adr://` reference form.
- Every rename candidate checked in this round collided with something: forge-class words (Anvil, Smithy, Crucible), character and glyph names (Interrobang, Asterism, Octothorpe, Pilcrow, Fleuron), German tool words (Werkzeugkasten, Werkzeugkiste, Werkzeug), record and archival words (Cartulary, Chancery, Colophon, Waystone), and short product names (Datum, Recital, Ratify, Touchstone). Free names were always dictionary words in a crowded namespace.
- Keeping the name costs search visibility and leaves a legal risk. Renaming costs a full rebrand and buys a name nobody liked.

## Decision

Keep **DecisionForge** as the product name and accept the collision as a known, documented risk.

- **The collision is accepted, not resolved.** The two products do not share a market: consumer AI utility pages compared with a local-first ADR tool for developers. Confusion in the trade sense is unlikely. Today there is no overlap in ADRs, documentation or developer tools.
- **Reduce the risk instead of renaming.** The project keeps `dfcli` and `DecisionForge.exe` as binary names. It keeps the canonical `adr://` reference form. In the README and the documentation, it presents itself by domain (architecture decision records), not by name.
- **No trademark claim on the bare word.** "DecisionForge" is used as a project and product name, not as a registered mark. No legal action is planned against the other site.
- **The name can cover a product family.** `DecisionForge` stays the name of the ADR product. The same `-Forge` scheme leaves room for names of related, separate products: **EstimationForge** (planning poker), **TicketForge** (Git-based, offline ticket system), and more `<Topic>Forge` names as they come up (for example a container-based CI/CD system). Whether these related products are ever built is left open.
- **Related products are separate products, not features.** The domain boundary in [The Domain Boundary Is Architectural Decision Records](the-domain-boundary-is-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) still applies unchanged to DecisionForge itself. Planning poker, issue trackers and CI/CD stay out of scope for this product. They would live in their own product under the shared name. The neutral consequence recorded there still holds: the name aligns with the domain, and no rebranding is needed.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Rename to an invented organization name plus generic product names (`<Org> Decisions`, `<Org> Estimations`, …) | No collision; a clean name for a product family; product names stay descriptive | No candidate passed the checks: GitHub handles, npm names and existing products collided everywhere. Generic product names cannot be searched or protected on their own. It needs a full rebrand of module path, binaries, directories and docs. |
| Rename to a forge-class word (Anvil, Smithy, Crucible, …) | Keeps the established forge metaphor and the `-Forge` reading | Existing software already uses all checked candidates (anvil.works, the AWS Smithy IDL, Crucible), or they are heavily used |
| Rename to a glyph or character name (Interrobang, Asterism, Octothorpe, …) | Distinctive, short, no extra meaning attached | Every exact GitHub handle checked is taken. The words are dictionary entries in a crowded namespace. |
| Rename to a German tool or craft word (Werkzeugkasten, Werkzeugkiste, …) | Few collisions with English dictionary words | Generic words, weak as marks, hard to search; `Werkzeugkiste` is an existing developer-tooling organization and `Werkzeug` a well-known Python library |
| Rename to a record or archival word (Cartulary, Chancery, Colophon, Waystone, …) | Close in meaning to what an ADR is | None convinced us. Several handles and products are already in use. No clear gain over the current name. |
| Rename to a short verb or noun for the act (Datum, Recital, Ratify, Touchstone) | Reads well as a CLI verb (`ratify new "…"`) | Rejected on taste. They are also generic words with noisy search results. |

## Consequences

### Positive

- No rebrand: module path, `dfcli`, `DecisionForge.exe`, `.decision-forge/`, the configuration files and the `adr://` references stay as they are.
- The name still states what the product does. It leaves room for a product family (`EstimationForge`, `TicketForge`, …) without a second naming round.
- The collision is documented with the evidence behind it. The question does not have to be discussed from scratch again.

### Negative

- Search results for "DecisionForge" are shared with a consumer AI portal. The project does not own search results for its own name.
- The bare word is weak as a mark. Others hold the `.com`, `.net` and `.org` forms.
- There is still some risk that the other site grows into developer tooling, or that a third party registers a name that is easy to confuse with it.

### Neutral

- The `.org` domain hosts a decision-analysis product. The name space is therefore crowded beyond the one site that caused this decision.
- The `-Forge` suffix can be a naming convention for related products, not only a description of one product.
- EstimationForge and TicketForge are named here only as possible names. None of them is decided, and none is in scope for this product.

## Relations

- [The Domain Boundary Is Architectural Decision Records](the-domain-boundary-is-architectural-decision-records_7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500.md) – Defines what the DecisionForge product covers. This ADR keeps that boundary intact and separates the product name from the product family name.
