---
id: d315dae6-64f2-4bc2-8792-3c59de480764
status: superseded
supersededBy: single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Operations
  - Technology
---

# Serverless-First Backend Architecture

## Context

The backend must run in cloud environments and stay portable across hyperscalers (AWS, Azure, GCP). It should also run locally during development, and optionally in Kubernetes. The project expects low-to-medium traffic, so a serverless model fits without too much spare capacity.

## Decision

Adopt a **serverless-first** architecture (AWS Lambda / Azure Functions / GCP Cloud Functions) for the backend API. The Go implementation lets the same code run as Lambda functions, in Docker containers, or directly as a local HTTP server through standard `net/http` handlers. Use cloud-agnostic abstractions (e.g. standard HTTP middleware, repository interfaces) so the handler code does not depend on one vendor.

Local development runs via `go run` with a local HTTP server, or through function emulators (e.g. `sam local`, `func start`). Container deployment uses the same handler code wrapped in a minimal HTTP server.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Traditional monolithic deployment (VM/EC2) | Simple operational model | Too much spare capacity; higher base cost; manual scaling |
| Kubernetes-native | Portability; rich ecosystem | Heavy operations work that does not suit a solo project; too much for the expected scale |
| Long-running API server only | Simplest local dev | No serverless benefit; vendor-dependent scaling |

## Consequences

### Positive

- Scale-to-zero reduces cost during low-usage periods
- Go's low startup time (< 10 ms) means cold starts are not a problem
- Same code can run as Lambda, in a container, or as a local server
- Cloud-agnostic handlers make migration between hyperscalers simpler

### Negative

- Serverless constraints (execution time limits, payload size limits) shape API design
- Local debugging is slightly more complex than a long-running server (but Go's `net/http` compatibility makes it easier)

### Neutral

- Requires infrastructure-as-code (Terraform / Pulumi / CDK) for environment management
- Logging and observability must be integrated at the platform level (CloudWatch, Azure Monitor, etc.)

## Relations

- [go-for-backend-and-cli](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – Go language decision enabling fast Lambda cold starts
- [openid-connect-authentication-with-bff-pattern](openid-connect-authentication-with-bff-pattern_af5489ce-918b-43cd-ad23-869b2e9bb7d3.md) – BFF session handling alongside serverless backend
