---
id: a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d
status: accepted
supersededBy: ""
date: 2026-08-01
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

# Angular Material as UI Component Library

## Context

DecisionForge's web UI needs ready-made, reusable components for common UI patterns: data tables, forms, tree views for ADR hierarchies, navigation, and dialogs. Building all of these from scratch is not feasible. The chosen library must work well with Angular 17+ Signals, support a modern visual design, and be true open-source software.

The previous decision to use PrimeNG ([primeng-as-ui-component-library](primeng-as-ui-component-library_3e8c1a24-5b7d-4f91-9e62-1a3b5c7d9e02.md)) is no longer workable. PrimeNG no longer counts as true open-source software, which creates licensing uncertainty.

An earlier draft chose NG-ZORRO as the replacement, but that record was never published. This ADR replaces it and records the decision that was actually adopted: Angular Material. There is no intermediate superseded record. The line of decisions goes directly from PrimeNG to Angular Material.

## Decision

Use **Angular Material** (`@angular/material`) together with the **Angular CDK** (`@angular/cdk`) as the UI component library.

Angular Material is the component library maintained by the Angular team. It is the standard Material Design implementation for Angular. It ships at the same time as Angular releases, is MIT-licensed, and is built on the CDK. The CDK is already a dependency of DecisionForge's frontend. Its components cover DecisionForge's current needs (buttons, tables, selects, progress spinners). Its CDK base (`cdk-table`, `cdk-tree`, overlay, drag-drop, a11y) provides the building blocks for richer views as the app grows.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| NG-ZORRO (Ant Design of Angular) | 60+ components including tree, table, markdown; consistent Ant Design spec; MIT license; actively maintained by Alibaba with regular releases | Third-party project that follows Angular major releases on its own schedule and lags each Angular major; larger API surface and a fixed Ant Design visual identity |
| PrimeNG | 100+ components including tree, markdown, splitter, rich tables | No longer true open-source software — licensing concerns; frequent API changes between major versions; heavier defaults that risk bundle bloat |

## Consequences

### Positive

- **Official Angular team support, lockstep releases.** The same team that ships Angular ships Material and the CDK. Compatibility with every Angular major is therefore guaranteed on day one. There is no waiting for a third party to catch up after an Angular upgrade.
- **Signals-first, zoneless-ready.** Material's components are being rewritten to be Signals-native. They align with Angular's move toward zoneless change detection. This keeps DecisionForge's Signals-based architecture clean and avoids zone-based reactivity patterns from older libraries.
- **Less third-party churn, lower maintenance burden.** This is a solo-developer open-source project. Adopting the library that is part of the Angular project removes one independent breaking-change schedule to track. The CDK is already a dependency, so no new foundation layer is added.

### Negative

- Fewer rich components than NG-ZORRO or PrimeNG — no built-in tree table, no markdown viewer, no splitter. These are not needed today. `cdk-tree` plus a standalone markdown rendering library cover the future tree/markdown case, but some custom assembly will be required when those needs arrive.
- The Material Design look is recognizable. Apps built with the defaults tend to look similar. Theming is possible (Material 3 token system), but it takes deliberate effort to make an app look different.

### Neutral

- Component knowledge is specific to Angular Material / the CDK and is not directly transferable to other libraries.

## Relations

- [angular-with-signals-for-frontend](angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md) – Angular Material is the component library used within the Angular frontend and is aligned with the Signals-based architecture
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – UI components consume the Go backend REST API; Material's data table and select components power the ADR exploration UI
- [primeng-as-ui-component-library](primeng-as-ui-component-library_3e8c1a24-5b7d-4f91-9e62-1a3b5c7d9e02.md) – Superseded by this ADR; PrimeNG is no longer used due to licensing concerns
