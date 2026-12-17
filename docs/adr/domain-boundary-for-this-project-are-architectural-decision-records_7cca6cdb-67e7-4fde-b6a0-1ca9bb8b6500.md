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

# Domain Boundary for this project are architectural decision records

<!-- All ADRs must be written in american english -->

## Context

DecisionForge is a single-developer project. As the product began to take shape, there was a natural temptation to add adjacent features — issue trackers, estimation tools (poker), and more — that would broaden its appeal. However, building a multitool would dilute the product's focus, require disproportionate maintenance effort for a small team, and compromise the quality of the core functionality.

The decision was made to clearly define the domain boundary: DecisionForge serves the creation, maintenance, and administration of Architecture Decision Records (ADRs) — nothing more, nothing less. This boundary ensures that development effort remains concentrated on delivering an excellent ADR experience rather than spreading thinly across unrelated tool categories.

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

This boundary applies regardless of how useful or complementary such features might seem. Integration with external tools that provide these capabilities is preferred over building them in-house.

## Alternatives Considered

| Alternative                  | Pros                                                          | Cons                                                                                                          |
| ---------------------------- | ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Full project management tool | Wider appeal; all-in-one solution for teams                   | Massive scope; unsustainable maintenance for a single developer; dilutes ADR quality                          |
| Pure CLI solution            | Minimal development effort; no frontend or backend complexity | Poor user experience for editing, reviewing, and exploring ADRs; limits adoption to terminal-savvy users only |

## Consequences

### Positive

- **Focused product identity** — DecisionForge is clearly positioned as an ADR tool, making it easy to communicate its purpose to users.
- **Higher quality per feature** — Development effort is not dispersed across unrelated tool categories, so each ADR feature (CLI, web UI, linting, backend) can be polished and reliable.
- **Sustainable maintenance** — As a single-developer project, a narrow scope keeps the maintenance burden manageable and reduces the risk of burnout or abandonment.
- **Stronger user trust** — Users know exactly what the tool does and can rely on it excelling at its core mission rather than being mediocre at many things.

### Negative

- **Not an all-in-one solution** — Teams looking for a combined ADR + project management platform will need to integrate DecisionForge with other tools.
- **Potential feature requests will need to be declined** — Users may ask for adjacent features (documentation wiki, requirements management, etc.) that fall outside the domain boundary, requiring clear communication about scope.
- **Smaller addressable market** — The tool appeals specifically to teams practicing ADRs, rather than the broader market of all software teams.

### Neutral

- **The name "DecisionForge" aligns with the domain** — The product name already reflects the ADR focus, so no rebranding is needed.
- **Future SaaS plans fit within the boundary** — Hosting ADRs as a service is still within scope, so the boundary does not preclude a hosted offering.
- **Integration over expansion** — Instead of building features like issue tracking, the tool may need to integrate with platforms that provide those capabilities (GitHub, Jira, etc.).

## Relations

- [document-architecture-decisions-as-adrs](document-architecture-decisions-as-adrs_abce46a2-9d5b-4121-a64b-286260e63fa0.md) – Establishes the practice of using ADRs in the DecisionForge project; this ADR defines the domain boundary within which those ADRs operate.
