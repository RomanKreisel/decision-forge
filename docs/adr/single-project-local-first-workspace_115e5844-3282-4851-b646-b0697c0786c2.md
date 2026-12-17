---
id: 115e5844-3282-4851-b646-b0697c0786c2
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Reboot decision. Supersedes the organization isolation, operational modes, serverless backend, and sync API records. Multi-organization support is deferred, not forbidden: the file format and reference grammar must not assume a global organization layer.
labels:
  - Technology
  - Product
  - Data
---

# Single-Project, Local-First Workspace

## Context

The first system accumulated organization isolation, operational modes (standalone, synced, cloud), a remote backend, and a sync API before it had a single external user. Each layer added identity, routing, configuration, and conflict concepts that the actual job — understanding and changing the decisions of one project — never needed. The pre-mortem identified this as the second-system failure mode: architecture built for imagined scale instead of observed use.

The reboot starts from the opposite assumption. The user is one architect on one repository. The data is already in that repository. The network is not required except for AI calls.

## Decision

DecisionForge is a **local-first, single-project workspace**.

- One setup serves exactly **one project root**. The root is the repository that contains the ADR corpus.
- There are **no organizations, workspaces, tenants, accounts, or user identities** in the domain model, the API, the file format, or the reference grammar.
- The service binds to **loopback only** and is started explicitly by the user. It is not a hosted service and has no remote deployment mode.
- The **filesystem is the authority**. Git (or any other VCS) provides history, review, and recovery. There is no server-side source of truth.
- There is **one writer per working copy** for v1. Concurrent edits are handled by optimistic locking, not by a sync protocol.
- The following are explicitly out of scope: sync engines, cloud backends, approval workflows, real-time collaboration, and multi-tenant isolation.

### What "deferred" means here

Multi-organization support may be added later. To keep that possible without a rewrite, the core obeys three constraints:

1. The ADR format contains no organization identifier.
2. `adr://` references contain no organization segment.
3. The API is a normal HTTP API with a single configured corpus; a future workspace layer can route requests without changing the domain.

These are constraints on shape, not abstractions to build now. No workspace interface, tenant context, or mode enum is introduced in v1.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Multi-organization from day one | Ready for teams and enterprises | Adds identity, routing, migration, and conflict concepts with no current user; the dominant cost of the first system |
| Hosted SaaS | Access from anywhere; central updates | Contradicts the local-only promise; requires operations, accounts, and a backend; ADR content leaves the repository |
| Desktop application | Native file access and OS integration | Per-OS packaging and UI frameworks; duplicates the browser surface; slower first run |
| Local service plus browser SPA (chosen) | One binary; familiar editing surface; no install beyond the binary | Requires local access protection and a browser |
| Sync engine between machines | Multi-machine convenience | Second source of truth, conflict resolution, and a backend; explicitly deferred |

## Consequences

### Positive

- The domain, API, and file format stay small enough to understand completely.
- No account, deployment, or network is needed to read or edit decisions.
- Git remains the audit trail and the recovery mechanism.
- The product can be installed and used on a plane.

### Negative

- A team cannot share one live workspace; they share the repository instead.
- Multi-machine use requires Git or another file sync, with the usual caveats.
- Remote reading is not possible in v1.

### Neutral

- The single-writer assumption is enforced socially and by ETags, not by a lock server.
- Adding organizations later is a product decision with a real migration, but the file format will not have to change.

## Relations

- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the storage consequence.
- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — how the service is started.
- [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — protecting the loopback service.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — references without an organization segment.