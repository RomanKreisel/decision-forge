---
id: 95a502f2-d1af-4fd0-893e-5b02a561b193
status: superseded
supersededBy: one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md
date: 2026-07-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Data
  - Product
---

# ADR API Representation Format

<!-- All ADRs must be written in american english -->

## Context

The CLI-spawned local web server (see [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md)) must expose a CRUD API over Architecture Decision Records. This API is identity-of-behavior with the SaaS backend, follows date-based per-endpoint versioning (see [api-versioning-date-based-per-endpoint](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md)), and is the contract from which the OpenAPI spec and the Angular typed client are generated (see [api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation](api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation_77ccfdea-e6c1-4cdb-8c12-472765000aca.md)).

ADRs are stored as Markdown files with YAML frontmatter (see [adr-structure-definition-legacy](adr-structure-definition-legacy_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md)). The HTTP representation must be chosen before handlers and types are written, because it shapes the OpenAPI contract, every client, and the optimistic-locking semantics defined in [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md). Optimistic locking requires an ETag that is a strong validator over the canonical stored bytes; if the API representation diverges from what is stored, naive re-serialization would mint spurious ETag collisions on byte-equal re-serialization.

## Decision

The ADR CRUD API speaks **structured JSON** (`application/json`), not raw Markdown.

### Resource Model

An ADR is a single REST resource addressed by organization UUID and ADR UUID:

```
/api/20260730/orgs/{orgUuid}/adrs          (List, Create)
/api/20260730/orgs/{orgUuid}/adrs/{adrUuid} (Get, Update, Delete)
/api/20260730/orgs/{orgUuid}/capabilities   (read-only capability metadata)
```

Organization-scoped paths follow [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md). In Standalone mode only the configured default organization UUID is accepted; any other `{orgUuid}` yields `404 Not Found`.

### Wire Payload

The JSON body for a full ADR (Get response, Create/Update request) is:

```json
{
  "id": "<uuid v4>",
  "title": "<string>",
  "status": "proposed|accepted|deprecated|superseded|rejected",
  "supersededBy": "<string>",
  "date": "YYYY-MM-DD",
  "decision-makers": [{ "name": "<string>", "email": "<string>", "stance": "agree|disagree|neutral (optional)" }],
  "consulted": [{ "name": "<string>", "email": "<string>" }],
  "informed": [{ "name": "<string>", "email": "<string>" }],
  "notes": "<string>",
  "body": "<markdown body without frontmatter>"
}
```

The frontmatter fields map one-to-one to the schema in [adr-structure-definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md); `body` is the Markdown content after the closing `---`. Create/Update are **whole-resource** operations (PUT semantics): the client supplies the entire ADR. Partial field updates are not supported in this iteration.

List responses return a compact item per ADR (id, title, status, date) without the body, to keep listing cheap and typed for clients.

### ETag Semantics

The ETag is a **strong validator over the canonical on-disk Markdown bytes**, not over the JSON projection. Concretely, for the `FSAdrRepository` the ETag is the hex-encoded SHA-256 of the file bytes, exactly as defined in [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md).

On Get, the server emits:

```
ETag: "<sha256-hex>"
```

(Strong, quoted, RFC 7232.) On Update and Delete, the client must supply:

```
If-Match: "<sha256-hex>"
```

A mismatch yields `412 Precondition Failed`. The server recomputes the canonical-bytes ETag after writing, so the Update response carries the new ETag. Because the wire format is JSON, the server must round-trip Markdown ↔ JSON losslessly on every write; the ETag remains defined over the stored bytes so that repository implementations (filesystem or DB) stay free to choose their own scheme per the ETag ADR.

### Capabilities Endpoint

`GET /api/20260730/orgs/{orgUuid}/capabilities` returns:

```json
{
  "multiOrg": false,
  "approvals": false,
  "writeEnabled": true,
  "aiEnabled": false
}
```

In this Standalone-only iteration, `multiOrg` and `approvals` are always `false`, `writeEnabled` is always `true`, and `aiEnabled` reflects the per-org `ai.enabled` flag (absent ⇒ `false`) per [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md). This seam lets the Angular Web UI adjust surfaces per mode without hard-coding mode checks.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Raw Markdown only (`text/markdown`) | Mirrors the filesystem 1:1; ETag = SHA-256 of exactly what is stored, zero translation; trivial to align with `adr edit` and the SPOT-bytes invariant | No structured field querying/filtering at the API level; OpenAPI schema is a string blob; weak typed-client benefit that the code-first ADR explicitly wants |
| Hybrid / content-negotiated (JSON metadata + Markdown body) | Best of both: typed metadata for listing UI, byte-faithful Markdown for the editor round-trip | Two representations to maintain and document; Get-by-UUID must negotiate or be split; more complex OpenAPI surface |
| JSON with ETag computed over the serialized JSON | ETag reflects what the client actually saw | Violates the ETag ADR: repository ETag must be opaque and implementation-defined over canonical storage; JSON re-serialization is not stable across encoders, causing spurious conflicts |

## Consequences

### Positive

- Strongly typed OpenAPI contract; the Angular client is generated from Go types per [api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation](api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation_77ccfdea-e6c1-4cdb-8c12-472765000aca.md)
- List endpoints can expose and filter on frontmatter fields idiomatically
- ETag stays a strong validator over canonical storage bytes, preserving the [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) invariant and remaining portable across repository implementations
- Whole-resource PUT keeps update semantics simple and stateless

### Negative

- The server must round-trip Markdown ↔ JSON losslessly on every write; YAML frontmatter marshaling must stay byte-stable to avoid spurious ETag churn
- Clients that want the raw file (e.g. a future `adr edit` over HTTP) have no native endpoint; they must reconstruct the file from the JSON
- Partial field updates require a future PATCH design or a full re-PUT

### Neutral

- The `body` field is a plain string; consumers render it as Markdown themselves
- Org-scoped paths are already mandated by [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md); this ADR only fixes the representation choice

## Relations

- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) – Defines the ETag as a strong, opaque, implementation-defined validator; this ADR pins the wire format and confirms the canonical-bytes definition for the JSON-over-the-wire case.
- [api-versioning-date-based-per-endpoint](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – Endpoint path versioning scheme (`/api/20260730/...`).
- [api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation](api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation_77ccfdea-e6c1-4cdb-8c12-472765000aca.md) – Go types are the Single Point of Truth; JSON struct tags feed the generated spec and Angular client.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Org-scoped path prefix and the Standalone single-org limitation.
- [adr-structure-definition-legacy](adr-structure-definition-legacy_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md) – Frontmatter schema the JSON fields map to.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – Source of the per-org `ai.enabled` flag surfaced by the capabilities endpoint.
- [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) – Determines the capability values per mode; this iteration is Standalone-only.
- [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – The local API must be behaviorally identical to the SaaS backend; this ADR's representation choice therefore carries over to the deployed backend.
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) – This decision is also superseded by this record.