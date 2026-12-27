---
id: 208591fc-0ee5-4c2a-9552-707dacfc864f
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  The keychain is the default; provider environment variables are the headless/CI fallback. Plaintext configuration is not supported.
labels:
  - Security
  - Data
  - AI
---

# Secrets in the OS Keychain

## Context

The AI provider and the optional Tavily web-search provider need an API key. If either key goes into `config.yml`, the credential ends up in Git, backups, screenshots, and support bundles. An environment variable alone is safe, but it makes the first run hard. The user must set up a shell or an IDE before the product works.

The user already logs in to the operating system. The OS credential store is protected by that login. It is the natural place for a per-user secret.

## Decision

Provider credentials are stored in the **OS credential store** through `github.com/zalando/go-keyring`.

- **Windows:** Credential Manager.
- **macOS:** Keychain.
- **Linux:** Secret Service over D-Bus (GNOME Keyring, KWallet with a Secret Service provider, KeePassXC, or equivalent), unlocked by the OS login.
- The keychain service name is `decisionforge`.
- The default **global** account is the configured provider (`ai_provider`). So different providers do not overwrite each other, and existing per-user keys remain valid.
- A project may opt into `ai_key_scope: project` in the personal `ai-settings.yml` in the OS user config directory. Its account is `project:<project_id>:<provider>`, where `project_id` is a stable UUID in the shared `config.yml`. This lets one project appear separately in the provider's billing and statistics. Global stays the default. Project scope never falls back to the global key.
- The Tavily web-search key is stored per project under the same project-scoped layout, with the account `project:<project_id>:tavily`. The project's `ai_web_search_provider` selection lives in its personal `ai-settings.yml`. The key itself never does. Wikipedia needs no key.
- The config stores the provider, key scope, and project ID, and no secret. The API exposes only `{provider, scope, configured}` to the SPA for the AI key, and `{provider, configured}` for the Tavily web-search key.
- The secret is never returned by an API endpoint, never written to a log, and never placed in a URL.
- For CI, containers, and headless Linux, the CLI and local service read `OPENROUTER_API_KEY` for OpenRouter and `OPENCODE_API_KEY` for OpenCode when the scoped keychain entry is absent. `TAVILY_API_KEY` is the equivalent fallback for the Tavily web-search key. It is process-wide and carries no project ID, so it applies to every project on the host when that project has no stored Tavily key. A stored project key takes precedence.
- The Settings page links from the AI key and web-search key sections to the provider pages where users create or manage keys: OpenRouter (`https://openrouter.ai/keys`), OpenCode (`https://opencode.ai/auth`), and Tavily (`https://app.tavily.com/home`). Provider metadata exposes those URLs to the SPA as read-only descriptor fields.

### Resolution

1. The settings slice saves the provider as the flat `ai_provider` key and the scope as `ai_key_scope`. It stores the credential in the OS keychain under the account selected by that scope.
2. Global scope reads the account named by the provider. Project scope reads `project:<project_id>:<provider>`. A missing project key is an error, not a fallback to the global keychain account.
3. When the scoped keychain entry is absent, `OPENROUTER_API_KEY` (OpenRouter) or `OPENCODE_API_KEY` (OpenCode) supplies the provider key. These conventional environment variables are the documented path for CI, containers, and headless Linux. The keychain stays the default. The environment is a fallback.
4. When the saved `ai_web_search_provider` is `tavily`, the chat's `web_search` tool reads `project:<project_id>:tavily` first and then `TAVILY_API_KEY`. Without either key, search is unavailable and `web_fetch` stays available. The key is managed through `GET|PUT|DELETE /api/config/web-search-key`. The response reports only `{provider, configured}`, where `configured` is true when a project key is stored or the environment fallback is set. The status read never creates a missing project ID. Storing or deleting a project key creates one first.
5. `dfcli web` accepts `DF_SECRET_STORE=memory` to run with a volatile in-memory store instead of the keychain. It exists for automated end-to-end tests and sandboxed runs that must not touch the user's real keychain. The keychain stays the default.
6. If nothing resolves, AI features are disabled with a message that says what to do. There is no silent fallback to a plaintext file.

### Setup and rotation

- `dfcli init` generates `project_id`. The first config or AI-settings write adds it to projects created before this decision. A malformed stored UUID is rejected instead of regenerated, because a new UUID would orphan the project-scoped entry.
- The SPA settings page collects the key and sends it once to the local service over the authenticated loopback connection. When Tavily is selected as the web-search provider, the same settings page shows a separate write-only Tavily key field. The field is available whenever Tavily is selected, not only after saving the provider.
- The service writes the key to the keychain and stores only the provider and scope in config.
- The AI and web-search key sections link to the selected provider's key-management page, using the provider descriptor URL exposed by the API.
- Rotation overwrites the entry. There is no key history.
- The UI shows whether a key is configured. It never shows the key itself, and it never shows a masked prefix that could leak length or characters. The AI and Tavily key controls share this write-only pattern.
- Cloning a project copies `project_id`. On the same OS user, the clone shares the same project-scoped keychain account.

### When no keychain is available

Headless Linux, containers, and WSL without a Secret Service have no store. In that case:

- the service returns a clear error naming the missing D-Bus service;
- the settings page offers a **session-only key** held in memory until restart;
- the environment reference remains the durable option.

This is a documented limitation, not a reason to write the key to disk.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| OS keychain via go-keyring (chosen) | Protected by OS login; no new password; per-user | Linux needs a running Secret Service; small platform differences |
| Environment variable only | Simple; CI-friendly | Hard first run; easy to leak through process listings and shell history |
| Plaintext in `config.yml` | Simplest | The key ends up in Git and backups; not acceptable for a trust product |
| Encrypted file with a master password | Portable | One more password to manage; key derivation and recovery become part of the product |
| Keychain only, no fallback | Strongest default | Breaks headless environments completely |

## Consequences

### Positive

- The key is protected by the same login the user already trusts.
- No secret is stored in the repository.
- Setup happens in the product, not in shell configuration.
- The reference model keeps CI and headless use possible.
- Project-scoped keys let users separate provider billing and statistics without putting a credential in the project.

### Negative

- Linux requires a Secret Service; minimal systems need the env fallback.
- macOS may prompt for keychain access after a restart.
- A small platform abstraction and an in-memory fake are needed for tests.

### Neutral

- The key is a per-user secret, not a project artifact; it is not versioned. The project UUID is versioned, so a clone keeps the same billing identity for that OS user.
- Losing the key means re-entering it; no recovery flow is needed.
- Changing a project's UUID is a manual, deliberate operation because it changes which project-scoped key the project reads; this applies to AI keys and the Tavily web-search key alike.
- `TAVILY_API_KEY` has no project ID and is shared by every project on the host; use the project-scoped keychain entry when per-project billing or separation matters.

## Relations

- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — why config holds a reference, not a secret.
- [Filesystem Configuration Layout](filesystem-configuration-layout_33bfe3e1-b282-4eb7-a440-ac2fed52c192.md) — `config.yml` carries the stable `project_id`; local AI settings carry the key scope.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the consumer of the key.
- [OpenCode as a Second AI Provider](opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md) — the `opencode` account and the rule that an empty provider reads no key.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the separate embedding credential.
- [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — a different secret with a different lifetime.
