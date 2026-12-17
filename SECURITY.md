# Security Policy

## Supported versions

DecisionForge is pre-1.0. Security fixes are applied to the latest `main`
branch; older versions are not maintained.

## Reporting a vulnerability

Please do not open a public issue for a security vulnerability. Report it
privately through GitHub Security Advisories: open the repository's **Security**
tab and choose **Report a vulnerability**.

Please include:

- the affected version or commit,
- a description of the issue and its impact,
- reproduction steps or a minimal proof of concept,
- any suggested fix or mitigation.

## Scope

In scope:

- the local web service and its HTTP API (loopback binding, host/origin
  handling, request routing, path confinement),
- ADR parsing, linting, and reference rewriting,
- secrets handling, including the OS-keychain integration,
- the embedded web UI.

Out of scope:

- issues that require an already-compromised local machine or user account,
- attacks that rely on browser extensions with local access,
- vulnerabilities in third-party dependencies that are already reported
  upstream (please report those to the upstream project).

## Static site export

`dfcli export site` and the `/export` page produce a public, unauthenticated
copy of the selected ADRs. The export includes body text, frontmatter notes,
role names and emails, and optional decision-maker stances. Review the selection
before publishing:
internal architecture details, credentials or tokens, personal data, and
material that could support an attack or social-engineering attempt can all be
exposed. Serving the files behind your own authentication is the only access
control; the exporter is not one.

The **Print** format produces a merged, print-ready HTML document with the
same published content. The browser's Print dialog produces the output; some
browsers can also save it as PDF there. The document is written to the OS temp
directory, is owned by one local API session, and is deleted with the export
job on cancel, expiry, or restart; it is never placed in the project tree. It
is not a public route or a shareable link. The same review and publishing-risk
guidance applies to printed or saved output.

## Disclosure

Reports are investigated and a fix is coordinated with the reporter. Please
allow reasonable time for a fix before public disclosure. No bug bounty is
offered.
