---
# ─────────────────────────────────────────────────────────────────────
# Architecture Decision Record (ADR) – Template
#
# IMPORTANT:
# The authoritative definition of the ADR structure (frontmatter fields,
# title and filename convention, linking rules, attachments) is the ADR at
# docs/adr/adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md.
# This template is a convenience implementation of that ADR.
# If any discrepancy arises, the ADR prevails.
#
# Instructions:
# - Replace ALL placeholder values ([...] and <...>) with concrete content.
# - Remove this instruction block and every HTML comment before saving.
# - Delete placeholder alternatives, consequences, or other sections that do
#   not apply. Keep only real content; an empty section is worse than an omitted one.
# - Write in American English.
# - The title is a single H1 noun phrase that names the decision, not a
#   frontmatter field.
# - Filename: <kebab-case-title>_<uuid>.md (kebab-case from the H1 title).
# - Decision-makers are required. Use the real people involved, including their
#   name and email; stance is optional for decision-makers. Add consulted and
#   informed people when they matter.
# - Link only ADRs that exist, using the full relative filename with its UUID.
# - ADRs must never be deleted after they reach the active development branch (default: main).
#   Only their status may be changed (e.g. accepted → superseded).
# - Body sections are optional but recommended; remove a section when it has no meaningful content.
# - You may add more sections when they help explain the decision, for example `## Diagrams` or `## Literature`.
# - Fenced ```mermaid code blocks render as diagrams in the SPA and in the
#   static site export; the Markdown source remains the stored document.
#
# ── Frontmatter Fields ──────────────────────────────────────────
# id            – UUID v4 (RFC 4122). Required. Immutable.
# status        – One of: proposed | accepted | deprecated | superseded | rejected. Required.
# supersededBy – Relative filename of the superseding ADR, e.g.
#                 `single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md`.
#                 Required only if status == "superseded"; otherwise empty.
# date          – ISO 8601 (YYYY-MM-DD). Required. Date of the decision.
# decision-makers – People who made the decision (MADR role). Required.
#                   At least one entry:
#                    name   – Full name. Required.
#                    email  – Email address. Required.
#                    stance – Optional, decision-makers only:
#                             agree | disagree | neutral.
# consulted     – People consulted before the decision (MADR role). Optional.
#                   Same name/email shape as decision-makers.
# informed      – People kept informed about the decision (MADR role). Optional.
#                   Same name/email shape as decision-makers.
# notes         – Open questions, notes, misc. Optional.
#
# ── Title ───────────────────────────────────────────────────────
# The body begins with exactly one single-line H1: `# <title>`.
#
# ── Markdown Sections ───────────────────────────────────────────
# Note: Sections are recommended, not mandatory. See the structure ADR for details.
# Context         – Situation motivating the decision.
# Decision        – What was decided and why.
# Alternatives    – Evaluated but rejected options (table).
# Consequences    – Positive, negative, and neutral effects.
# ─────────────────────────────────────────────────────────────────────

id: "<uuid-v4>"
status: "<status>"
supersededBy: ""
date: <YYYY-MM-DD>
decision-makers:
  - name: "<Full Name>"
    email: "<email@example.com>"
    # stance: agree   # optional, decision-makers only
  - name: "<Full Name>"
    email: "<email@example.com>"
consulted:
  - name: "<Full Name>"
    email: "<email@example.com>"
informed:
  - name: "<Full Name>"
    email: "<email@example.com>"
notes: |
  <optional notes, references, or links>
---

# <concise statement of what was decided>

<!-- All ADRs must be written in American English. -->

## Context

<!--
Describe the situation that motivates this decision.
What problem, opportunity, or constraint are we addressing?
What forces are at play? Keep this factual and concise.
-->

[context]

## Decision

<!--
State the decision clearly. What are we doing and why was it chosen?
-->

[decision]

## Alternatives Considered

<!--
List the alternatives that were evaluated but not selected.
Do not repeat the selected alternative here; its rationale and trade-offs belong in the Decision and Consequences sections.
Use the table below to compare the pros and cons of each alternative.
Delete unused rows. If no alternative was seriously evaluated, omit this
section and say why in the Decision section.
-->

| Alternative     | Pros   | Cons   |
| --------------- | ------ | ------ |
| [alternative A] | [pros] | [cons] |
| [alternative B] | [pros] | [cons] |
| [alternative C] | [pros] | [cons] |

## Consequences

<!--
What changes as a result of this decision?
Be honest about trade-offs. Delete unused bullets.
-->

### Positive

<!-- Benefits, improvements, things that become easier -->

- [positive consequence]
- [positive consequence]

### Negative

<!-- Drawbacks, risks, things that become harder -->

- [negative consequence]
- [negative consequence]

### Neutral

<!-- Side effects that are neither good nor bad -->

- [neutral consequence]
- [neutral consequence]

