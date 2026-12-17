---
id: 3e8c1a24-5b7d-4f91-9e62-1a3b5c7d9e02
status: superseded
supersededBy: angular-material-as-ui-component-library_a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d.md
date: 2026-06-12
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - UX
  - Technology
  - Operations
---

# PrimeNG as UI Component Library

## Context

DecisionForge's web UI needs reusable, pre-built components for common UI patterns: data tables, forms, markdown rendering, tree views for ADR hierarchies, navigation, and dialogs. Building all of these from scratch is not feasible. The chosen library must work well with Angular 17+ Signals, support a modern visual design, and be easy to theme.

## Decision

Use **PrimeNG** as the UI component library.

PrimeNG offers the richest component set available for Angular, including markdown viewer, tree tables, advanced data tables, and splitter — all of which map directly to DecisionForge's UI requirements. Its recent versions have strong Signals compatibility, and its theming system (30+ built-in themes, easy palette swaps) provides design flexibility with minimal custom CSS. While PrimeNG has higher API churn than Angular Material, the component coverage and Signals alignment outweigh this risk.

## Alternatives Considered

| Alternative       | Pros | Cons |
|-------------------|------|------|
| Angular Material | Official Google team support; guaranteed compatibility per Angular release; Signals-first components; smaller baseline bundle | Fewer complex components (no tree table, no markdown viewer, no built-in splitter); theming is verbose and requires deep token overrides; all Material apps look similar |
| PrimeNG          | 100+ components including tree, markdown, splitter, rich tables; deep theming system; Signals-compatible API | API churn between major versions; heavier defaults leading to bundle bloat risk; inconsistent component internals |

## Consequences

### Positive

- Markdown viewer, tree, tree table, and advanced data table available out of the box
- Deep theming with 30+ built-in themes and easy palette customization
- Good Signals compatibility in recent PrimeNG versions
- Rich component library reduces custom UI code significantly

### Negative

- API churn between major versions requires migration effort on each upgrade
- Larger default bundle size compared to a minimal Material setup

### Neutral

- Component-specific knowledge is largely tied to PrimeNG and not directly transferable

## Relations

- [angular-with-signals-for-frontend](angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md) – PrimeNG is the component library used within the Angular frontend
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – UI components consume Go backend REST API; PrimeNG's data table and search components power the ADR exploration UI
