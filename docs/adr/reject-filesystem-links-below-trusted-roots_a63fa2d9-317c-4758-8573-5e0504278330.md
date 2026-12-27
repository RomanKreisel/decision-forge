---
id: a63fa2d9-317c-4758-8573-5e0504278330
status: accepted
supersededBy: ""
date: 2026-12-20
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Security
  - Data
  - Technology
---

# Reject filesystem links below trusted roots

## Context

A cloned repository, extracted archive, or shared folder is untrusted input. It
can contain symlinks on Unix and directory junctions on Windows without
administrator rights. Earlier hardening rejected links below some roots, but
each call site applied the rule itself. These paths still bypassed it: the
`.decision-forge` state root, chat and change stores, `.gitignore` helpers,
corpus and cache readers, and export output validation. Each subsystem also
wrote its own path check.

Checking that a path is "inside the project directory" does not protect the
project. `.git/config`, `.github/workflows`, `package.json`, `.env`, and
`.decision-forge/` all live inside it, so a committed link to `../.git/config`
passes an in-project check. Check-then-open is also racy, because another process
can replace a directory with a link between validation and use.

## Decision

- **Rule: no symlink or Windows junction component at or below a trusted root.**
  The trusted roots are the project root, `adr_dir` (resolved), `.decision-forge`,
  `attachments/`, `.embeddings/`, `.summaries/`, `templates/`, and export output.
  The root itself may be a symlink or junction (a symlinked home, a temp dir
  under `/var` → `/private/var`, or a junctioned project path). The code resolves
  it internally without changing the caller's path identity. Missing tail
  components are allowed only for create and mkdir paths, after the existing
  parent chain validates. Directories are created one component at a time.
- **One confined primitive.** `pkg/fsutil` owns the helpers for read,
  read-with-limit, atomic write, exclusive write, open, read-dir, mkdir-all,
  remove, remove-all, stat, rename, and stable-read, all rooted at a trusted
  root. Remove and remove-all check the path again right before deletion and
  never descend into a link. Every runtime filesystem access in `pkg/` and
  `apps/cli/` uses these helpers.
- **Mechanical enforcement.** `pkg/fsutil/guard_test.go` parses every non-test Go
  file under `pkg/`, `apps/cli/`, and `apps/launcher/`. It fails the gate on raw
  `os.*`, `ioutil.*`, `filepath.Walk*`, `filepath.Glob`, `fs.WalkDir`, or
  `http.Dir`/`http.FileServer` calls outside `pkg/fsutil`. A short reviewed
  allowlist covers build generators, OS config/local app data, OS temp export
  artifacts, and the export output sink.
- **Fail closed at startup for the state root.** A linked `.decision-forge` or
  `config.yml` makes every load/init/save path fail. The error names the
  offending path; the code does not walk past it or write through it. The same
  confinement applies below the OS user config directory used for personal
  settings. Per-request operations check again as defense in depth.
- **Opt-in for a shared linked corpus.** By default, a linked `adr_dir` is
  rejected. `allow_linked_adr_dir: true` in `config.yml` accepts it, resolves and
  pins the target at load, and still rejects links inside the resolved corpus.
  The flag is config-file only (`json:"-"`) and the API does not expose it.
- **AI `read_project_file` boundary.** The tool refuses link components below
  the resolved project root, in addition to its dot-directory and secret-name
  checks. Reading foreign project files is the tool's purpose.
- **`.gitignore` handling.** Existing ignore files are resolved as regular files
  before reading. Missing files are validated before an atomic write. A
  symlinked or junctioned ignore file is never read or written through.
- **Export output safety.** `export.ValidateOutputDir` resolves the project,
  corpus, state, and output paths (including junctions). It refuses an output
  equal to the project root, inside the ADR corpus or state directory, an
  ancestor of a protected path, or a filesystem root. An output inside the
  project tree is allowed only when the path has no symlink or junction component
  below the resolved project root. `export.ValidateOutputTarget` also requires an
  empty or not-yet-existing directory. `--force` may replace a previous managed
  export. The directory sink stages inside a validated root. It refuses linked
  entries, unknown files, and linked roots during swap/removal.
- **Residual limit.** Rejecting links removes the class of attacks that place a
  link once and then use it later. It does not remove every TOCTOU race. A local
  writer with access to the project can still swap a validated path before
  open/rename. Closing that gap needs `openat`/`O_NOFOLLOW` per component, which
  is out of scope.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| Keep per-subsystem "inside the project" checks | Smaller change | Leaves `.git`, `.decision-forge`, and `.github` reachable; one wrong resolve/compare per subsystem |
| Resolve with `EvalSymlinks` and compare prefixes | Simple for existing paths | Racy check-then-open; cannot reliably detect Windows junctions; allows links that point inside the root |
| Reject links including the root itself | One rule | Breaks symlinked homes/projects and macOS temp dirs |
| Enforce with a revive rule | Existing lint pipeline | Needs custom linter code; the AST test is simpler and reviewable in the gate |

## Consequences

- A project whose `adr_dir` is a symlink or junction now fails to load until
  `allow_linked_adr_dir: true` is set. This is documented in `SECURITY.md`.
- All runtime file access goes through one auditable package. Adding a raw
  `os.*` call outside the allowlist fails `go test ./pkg/fsutil`.
- The policy is tested with symlinks and Windows junctions, including linked
  roots, missing tails, state-root links, corpus/cache links, export output
  validation, and the AI project-file reader.
