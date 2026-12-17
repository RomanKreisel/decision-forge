---
id: 8aa3654c-485c-429b-8b1c-e4a03233e9cc
status: superseded
supersededBy: filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md
date: 2026-05-17
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Implements the ADR storage repository interface defined in the database abstraction layer ADR.
labels:
  - Data
  - Technology
  - Operations
---

# bbolt Embedded Key-Value Store as Database Provider

## Context

The database abstraction layer ADR (database-abstraction-layer-for-provider-flexibility_15e3e2e8-223d-485d-ba09-a3128442cc79.md) established repository interfaces for ADR storage but deferred the choice of concrete database provider. We need a first implementation to unblock development, CI, and local usage. The initial provider should be trivial to set up (zero external services, no CGo), support concurrent reads, and be easy to use in automated tests.

Additionally, the application needs to serve rendered ADRs with metadata (title, status, date, etc.) for the web UI. This is a data model concern, not specific to any database: each ADR document stores pre-rendered HTML alongside the raw markdown and parsed metadata so the API can serve the complete view without runtime rendering.

## Decision

Use **[bbolt](https://github.com/etcd-io/bbolt)** (`go.etcd.io/bbolt`) as the concrete implementation of the ADR storage repository. bbolt is a pure Go, ACID-compliant, embedded key-value store that stores all data in a single file on disk.

Each ADR is serialized to JSON and stored as a value keyed by its UUID:

```
Key:   <adr-uuid>
Value: {
  "metadata":    { ... parsed frontmatter ... },
  "bodyMarkdown": "# Title\n\n...",
  "bodyHtml":     "<h1>Title</h1>\n\n...",
  "createdAt":   "2026-05-17T12:00:00Z",
  "updatedAt":   "2026-05-17T12:00:00Z"
}
```

Key design choices:

- **Single bucket** (`adrs`) — ADRs fit in one namespace; no need for nested buckets at this scale
- **JSON serialization** — simple, human-readable, no schema migration needed for additive changes
- **bbolt's single-writer + N-reader model** — sufficient for local dev, CI, and single-user deployments; readers do not block each other
- **File path configurable** — defaults to `./data/decisionforge.db`, overridable via environment variable or config

This implements the `AdrRepository` interface from the database abstraction layer, making it straightforward to swap out later.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Filesystem JSON files (one file per ADR) | Zero dependencies; trivially debuggable | No ACID guarantees; no concurrency control; O(n) listing via directory read |
| SQLite | Full SQL query capability; well-known; single-file | Requires CGo (or a CGo-free driver that adds complexity); overkill for initial key-value access patterns; heavier dependency |
| In-memory store only | Fastest possible; no disk I/O | No persistence; data lost on restart; cannot be used for any real deployment |

## Consequences

### Positive

- **Single file, portable** — the entire database is one file; copy, back up, or delete it trivially
- **ACID transactions** — safe concurrent access; no partial writes or corruption on crash
- **Concurrent readers** — bbolt supports multiple simultaneous readers via mmap; the web API and CLI can read in parallel without blocking each other
- **Pure Go, zero CGo** — cross-compiles everywhere; no platform-specific build issues
- **Trivial setup** — no server process, no config; just open the file and use it
- **Ideal for tests** — open a temporary file (or `:memory:`-style with a temp dir), use it, delete it; fast and isolated
- **Low memory footprint** — bbolt uses mmap, sharing pages with the OS page cache
- **Replaceable** — the repository abstraction means no code outside the data layer depends on bbolt directly

### Negative

- **Single writer** — only one write transaction at a time; not suitable for high-concurrency write workloads (irrelevant at expected ADR scale of hundreds to low thousands)
- **No query language** — all queries are key lookups or prefix scans; filtering by status, date, or role requires loading and scanning results in Go
- **Not for multi-instance deployments** — the standard bbolt file lock allows only one process; a multi-instance setup would need a shared database (PostgreSQL, etc.)
- **File size grows monotonically** — bbolt does not reclaim disk space on delete without a manual `DB.Compact()` or copying to a new file

### Neutral

- **LSM-tree alternatives exist** (Badger, Pebble) — they offer higher write throughput at the cost of memory and complexity; bbolt's simplicity is preferred at this stage
- **The pre-rendered HTML decision lives in the data model, not in bbolt** — switching to another provider later keeps the same document schema

## Relations

- [database-abstraction-layer-for-provider-flexibility](database-abstraction-layer-for-provider-flexibility_15e3e2e8-223d-485d-ba09-a3128442cc79.md) — This ADR provides the first concrete implementation of the ADR storage repository interface defined there
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) — bbolt is compatible with single-instance serverless (Lambda, single-container); for multi-region, a network-attached database will be needed later
