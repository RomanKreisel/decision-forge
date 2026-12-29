---
id: 2d16694e-7aec-4642-9352-0ee60f625c3a
status: accepted
supersededBy: ""
date: 2026-12-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Published releases distribute third-party notices inside the binary and a Syft SBOM as a separate release asset. The allowlist lives in tools/license-policy.json.
labels:
  - Process
  - Technology
  - Operations
---

# Third-party License Compliance and Release SBOM

## Context

DecisionForge is published under the MIT license, but the shipped artifacts contain third-party code under other permissive licenses. The Go binary embeds the Angular web UI and the Inter and Material Icons fonts (OFL-1.1); debug builds also embed the Swagger UI bundle (Apache-2.0). MIT, BSD, ISC, and Apache-2.0 packages require their copyright and license notices to travel with the distribution, and OFL fonts require the license text and copyright notice as well. Before this decision, release archives and the installer included only the project's own `LICENSE.txt`, and the build stripped third-party license comments (`extractLicenses: false`).

Dependabot updates Go modules and npm packages every week. A new dependency with a copyleft or unknown license could therefore reach `main` without any person noticing. There was no single list of allowed licenses, no license check in the PR gate, and no SBOM for releases.

## Decision

- `tools/license-policy.json` is the only allowlist. It lists the SPDX ids that shipped code may use. For `OR` expressions, one allowed branch is enough (`dompurify` uses `MPL-2.0 OR Apache-2.0`, so Apache-2.0 is chosen). For `AND` expressions, every branch must be allowed. Missing or unknown licenses fail the check. Dev and E2E-only tools (for example `lightningcss` and `axe-core` under MPL-2.0, or `caniuse-lite` under CC-BY-4.0) are not shipped and are not part of the shipped scope.
- `npm run check:licenses` (`tools/licenses.mjs check`) is the PR gate. It checks:
  - Go packages imported by `./apps/cli/...` and `./apps/launcher/...` through `go-licenses csv`, using the bounded roots only, never `./...`. The scan runs for every shipped target (Windows amd64, Linux amd64, macOS amd64 and arm64) so the generated notices are identical on every host OS; packages such as `wincred` or `dbus` only appear on one platform.
  - The production dependency tree of `apps/web-ui` from `package-lock.json`.
  - The vendored `swagger-ui-dist` assets (embedded by debug builds).
  - That `pkg/licenses/NOTICES.txt` matches a fresh generation, so dependency updates must regenerate the notices.
- `npm run licenses:generate` writes `pkg/licenses/NOTICES.txt` and its gzip-compressed companion `NOTICES.txt.gz`. The file contains the project's MIT license and the license text of every shipped component, grouped as Go packages, Web UI packages, and embedded web assets (Swagger UI `LICENSE`, `NOTICE`, and `swagger-ui-bundle.js.LICENSE.txt`). Components without a license file in the package fall back to their declared license and repository URL. The output is deterministic and checked in.
- `pkg/licenses` embeds `NOTICES.txt.gz` and decompresses it lazily, saving the raw duplicate in the binary. The new command `dfcli licenses` prints the same text, so every binary and installer that contains the third-party code also contains its notices.
- `GET /api/about` serves the same notices together with the app version, the MIT license name, and the repository URL from the embedded copy. The web UI shows them in an About dialog, opened from the header and the Settings page. The dialog has an About tab with the project license text and a third-party tab with a search filter over the generated notices.
- `tools/check.mjs` runs the license check in the `unit` and `full` modes, and the CI `web` job runs the same script on pull requests. Docs-only changes stay skipped by the existing file classification.
- Releases attach a separate SBOM. A `sbom` job installs the same Node dependency trees as the build, runs Syft (pinned action) over the repository, and uploads SPDX JSON and CycloneDX JSON. The `publish` job attaches both files and their checksums to the GitHub release.
- `dependency-review-action` is not added. The allowlist check in `check:licenses` already gates every PR, and a second policy source would drift.

## Alternatives Considered

| Alternative | Pros | Cons |
| ----------- | ---- | ---- |
| `actions/dependency-review-action` in addition to the script | Blocks bad licenses at PR review time | Second allowlist to maintain; only sees changed manifests, not the shipped tree or stale notices |
| Generate notices only during releases | Smaller repository | Releases could miss notices between checks; PRs would not catch drift |
| `extractLicenses: true` in the Angular build and ship `3rdpartylicenses.txt` | Built-in Angular list | Does not cover Go modules, fonts metadata, or Swagger UI; the file is not reachable from the CLI |
| Scan only the built binaries with Syft as the gate | Closest to what ships | Syft is an inventory tool, not a policy gate; bundled JS and font detection is weak |

## Consequences

### Positive

- Every release artifact contains the required third-party notices, and `dfcli licenses` makes them readable without network access.
- PRs fail on a disallowed or unknown license or on stale notices after a dependency bump.
- Each GitHub release includes machine-readable SPDX and CycloneDX SBOMs.

### Negative

- Dependabot pull requests that change a license or package version must run `npm run licenses:generate` and commit the updated `NOTICES.txt`.
- `go-licenses` is a new pinned Go tool dependency with its own indirect modules. The binary does not include them.
- Generating notices needs the root and web-ui `node_modules` trees. The check fails with a clear message when they are missing.

### Neutral

- The repo-root SBOM covers the build inputs (Go modules and npm packages) and still includes development dependencies. `dfcli licenses` is the list of licenses shipped in the binary.
