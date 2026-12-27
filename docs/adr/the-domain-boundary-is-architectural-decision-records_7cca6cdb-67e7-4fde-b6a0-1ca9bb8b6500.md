---
id: 7cca6cdb-67e7-4fde-b6a0-1ca9bb8b6500
status: accepted
supersededBy: ""
date: 2026-06-14
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  This ADR formalizes the product scope of DecisionForge to prevent scope creep and maintain focus on ADR quality.
labels:
  - Product
  - Process
  - Operations
---

# The Domain Boundary Is Architectural Decision Records

<!-- All ADRs must be written in american english -->

## Context

DecisionForge is a single-developer project. As the product took shape, it was tempting to add adjacent features that would broaden its appeal. Examples are issue trackers and estimation tools (poker). However, a multi-tool would weaken the product's focus. It would also need too much maintenance for a small team and would harm the quality of the core features.

So we defined the domain boundary clearly. DecisionForge serves the creation, maintenance, and administration of Architecture Decision Records (ADRs), nothing more and nothing less. This boundary keeps development effort on an excellent ADR experience. It stops effort from spreading across unrelated tool categories.

## Decision

**In scope** are all features directly related to Architecture Decision Records:

- CLI tooling for ADR creation, listing, linting, and local web server spawning
- Web UI for browsing, searching, creating, editing, and reviewing ADRs
- Backend / API for synced and cloud operational modes
- Future SaaS offering for hosted ADR management
- AI-assisted workflows (ADR creation interviews, AI review, AI search, ADR Chat)

**Out of scope** are any tools or features that do not directly serve the ADR domain, including but not limited to:

- Scrum planning poker
- Issue / bug trackers
- etc.

This boundary applies no matter how useful or complementary such features might seem. We prefer integration with external tools that provide these capabilities over building them in-house.

## Alternatives Considered

| Alternative                  | Pros                                                          | Cons                                                                                                          |
| ---------------------------- | ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Full project management tool | Wider appeal; all-in-one solution for teams                   | Massive scope; unsustainable maintenance for a single developer; dilutes ADR quality                          |
| Pure CLI solution            | Minimal development effort; no frontend or backend complexity | Poor user experience for editing, reviewing, and exploring ADRs; limits adoption to terminal-savvy users only |

## Consequences

### Positive

- **Focused product identity** — DecisionForge has a clear position as an ADR tool. Its purpose is easy to communicate to users.
- **Higher quality per feature** — Development effort is not spread across unrelated tool categories. Each ADR feature (CLI, web UI, linting, backend) can be polished and reliable.
- **Sustainable maintenance** — As a single-developer project, a narrow scope keeps the maintenance load manageable and lowers the risk of burnout or abandonment.
- **Stronger user trust** — Users know exactly what the tool does. They can rely on it being excellent at its core job instead of mediocre at many things.

### Negative

- **Not an all-in-one solution** — Teams looking for a combined ADR + project management platform will need to integrate DecisionForge with other tools.
- **Potential feature requests will need to be declined** — Users may ask for adjacent features (documentation wiki, requirements management, etc.) that fall outside the domain boundary. We will need to decline them and communicate the scope clearly.
- **Smaller addressable market** — The tool appeals to teams that practice ADRs, not to all software teams.

### Neutral

- **The name "DecisionForge" aligns with the domain** — The product name already reflects the ADR focus, so we do not need to rebrand.
- **Future SaaS plans fit within the boundary** — Hosting ADRs as a service is still in scope, so the boundary does not rule out a hosted offering.
- **Integration over expansion** — Instead of building features like issue tracking, the tool may need to integrate with platforms that provide them (GitHub, Jira, etc.).

## Relations

- [document-architecture-decisions-as-adrs](document-architecture-decisions-as-adrs_abce46a2-9d5b-4121-a64b-286260e63fa0.md) – Establishes the practice of using ADRs in the DecisionForge project. This ADR defines the domain boundary in which those ADRs operate.
