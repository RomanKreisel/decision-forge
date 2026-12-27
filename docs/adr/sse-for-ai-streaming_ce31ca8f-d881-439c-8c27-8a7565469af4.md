---
id: ce31ca8f-d881-439c-8c27-8a7565469af4
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  The event names are part of the API contract; the exact JSON schema is defined in the contract step.
labels:
  - Technology
  - AI
  - Security
---

# SSE for AI Streaming

## Context

An agent run is not one request and one response. The model streams text, calls several tools, waits for results, and may write an ADR. A spinner for the whole run hides what is happening. It also makes a slow tool look like a hang.

The transport choices were polling, WebSockets, and Server-Sent Events (SSE). The client is a browser SPA, the stream is one-directional, and the request carries a JSON body and uses the session cookie for authentication. That rules out `EventSource` (no request body), but it does not rule out SSE as a protocol.

## Decision

AI runs stream over **SSE carried by a `POST` request**, with a non-streaming JSON fallback.

### Request

```
POST /api/ai/chat
Content-Type: application/json
Cookie: df_session=<session-id>

{ "message": "...", "stream": true }
```

The SPA sets only `Content-Type`. The browser attaches the HttpOnly
`df_session` cookie because the fetch uses `credentials: 'include'`; the cookie
comes from the one-time bootstrap token exchange. `Accept` is not part of the
contract: the `stream` body field selects the SSE response, and the server
answers with `Content-Type: text/event-stream`. The browser sends `Origin`
automatically, and the server's origin check rejects cross-site state-changing
requests.

The body carries the new user message plus run-scoped options. It never carries the conversation history. The server owns the conversation: it appends the turn to the persisted transcript and answers from that transcript. An optional `context` object carries the current UI surface (`view`: `list`, `editor`, `new-adr`, `settings`) and, in the editor, the open `adrId`. It sets the prompt for this run only and is never persisted into the transcript. The SPA sends it with every run, so the assistant always knows where the user is. The "chat about this ADR" editor action can name the ADR explicitly.

The transcript, not the connection, is the session. A second concurrent run for the same project is rejected with `409 run_active`. A client that reconnects starts a new run, while the transcript keeps what it saw.

The SPA reads the response with `fetch` and a `ReadableStream`, not with `EventSource`.

### Events

| Event | Payload | Meaning |
|-------|---------|---------|
| `run.started` | `model` | The run is accepted. |
| `message.delta` | `delta` | Incremental assistant text. |
| `tool.started` | `toolName`, `toolSummary` | A tool call began. |
| `tool.finished` | `toolName`, `toolOk`, `toolSummary`, `toolError`, `toolDetail`, `results` | A tool call completed; `toolError` explains a failure and `toolDetail` carries optional expanded detail (for example an interview question and answer). |
| `change.applied` | `groupId`, `summary`, `files`, `added`, `removed`, `revertibleIds`, `staleIds`, `autoKept` | A write already happened; non-terminal. |
| `ui.open` | `target`, `label`, `url` | A navigation request; non-terminal. |
| `change.dirty-target` | `runId`, `adrId`, `title` | The run is paused asking the user to save the open ADR. |
| `question.asked` | `runId`, `questionId`, `question`, `options`, `allowText`, `multiple` | The run is paused asking a structured user question; answer it with `POST /api/ai/chat/answer` using the same `questionId`. |
| `context.usage` | `usedTokens`, `limitTokens`, `estimated` | Current prompt size against the model window, for the chat header indicator. |
| `run.finished` | `usage`, `costUsd` | Terminal; includes token and cost accounting. |
| `run.error` | `error` (`code`, `message`) | Terminal; a normalized error, not a provider stack trace. |
| `ping` | none | Keep-alive comment; may appear at any time. |

Rules:

- Events are ordered. `run.finished` or `run.error` is terminal; nothing follows it.
- The server sends a heartbeat every 15 seconds and disables response buffering.
- A write does not end the stream. `change.applied` is non-terminal; the model
  may keep working. `tool.started`/`tool.finished` for a change tool mark the
  start and end of the editor-lock window. `change.dirty-target` pauses the run on a confirmation
  channel (`POST /api/ai/chat/decision {runId, action: "save"|"decline"}`) with a
  bounded timeout; a timeout counts as a decline. `question.asked` pauses the run on the
  same kind of answer channel (`POST /api/ai/chat/answer {runId, questionId,
  selected, text, skipped}`); the run resumes with the validated answer, and
  leaving the stream or exceeding the run timeout ends the wait without a
  write.
- Cancellation is an `AbortController` on the client; the server cancels the run context and stops the provider request.
- Every event is JSON in the `data:` field. Multi-line data is not used.
- Tool events carry names, human-readable action/result summaries, and failure details, not raw provider payloads. A failed tool (`ok: false`) keeps the action recap in `summary` and puts the reason in `error`; clients must render `error`, because an error indicator without the reason is not actionable. `toolDetail` is optional expanded context (for example an interview question and its answer); the chat transcript persists it with the tool call so the detail survives a reload.
- Errors are mapped to stable codes: `provider_error`, `key_rejected` (the provider returned 401/403, so the stored API key must be re-entered), `timeout`, `cancelled`, `budget_exceeded`, `invalid_request`, `unavailable` (the AI gate is off or no key is configured). `tool_limit` is retired: the server never emits it, but clients keep rendering a dedicated message for transcript turns persisted by earlier releases.

### Fallback

`stream: false` returns a single JSON array containing the ordered event sequence. The final text is the concatenation of the `message.delta` events, and the terminal `run.finished` event carries usage and cost. This path exists for contract tests, scripts, and clients without streaming support. It must produce the same persisted outcome as the streaming path.

### State

- The transcript **is persisted** server-side as JSONL in the project state directory (`.decision-forge/chat/`), atomic on every write. `GET /api/ai/chat/history` returns it to the SPA, `DELETE /api/ai/chat/history` clears it; both go through the OpenAPI specgen pipeline.
- Compaction keeps the transcript bounded: above a cap of 30 turns, the oldest 10 are summarized into one assistant turn with a non-streaming provider call. Long conversations stay answerable without unbounded context.
- Cancellation persists what the user saw: a cancelled run keeps its partial assistant turn in the transcript, marked `cancelled: true`.
- AI writes are immediate and app-owned: the stream reports each write as `change.applied`, and the app records a bounded undo change set per file under `.decision-forge/chat/changes/`; see the immediate-writes ADR.
- A run ID is for correlation in logs and UI only. It is not a resumable session.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| SSE over POST plus fetch streaming (chosen) | One-way; works with auth and a JSON body; simple server; terminal events | Hand-written client helper; proxies can buffer (irrelevant on loopback) |
| Polling a job endpoint | Simplest server; no long connection | Dead time between tool steps; repeated requests; the user waits longer between updates |
| WebSocket | Bidirectional; flexible | Connection lifecycle, auth handshake, reconnect logic, and a second protocol for one-way events |
| Plain JSON response | Very simple | No incremental text or tool activity; a long run looks frozen |
| `EventSource` with query parameters | Native browser API | Message and context in the URL; no JSON body; URL length and log exposure; limited error handling |

## Consequences

### Positive

- The user sees text and tool activity as it happens.
- Tool steps are visible instead of hidden behind a spinner.
- The terminal event makes it clear when the run is done.
- The JSON fallback gives deterministic contract tests.

### Negative

- The generated client cannot cover streaming; a small hand-written helper is maintained and tested.
- SSE framing and heartbeat behavior need explicit tests.
- A dropped connection ends the run; there is no resume.

### Neutral

- The endpoint is ordinary HTTP authenticated by the same `df_session` cookie as every other API request; no new auth mechanism is introduced.
- `change.applied` is non-terminal, so the stream stays an accurate activity log while the app owns keep/revert; the model may keep working after a write.

## Relations

- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the producer of these events.
- [Structured User Questions for AI Interviews](structured-user-questions-for-ai-interviews_9793e88a-3658-4f8e-89e5-e824f4556e94.md) — the `question.asked` interaction contract.
- [Immediate Agent Writes with an App-Owned Undo Journal](immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md) — the write model the stream reports.
- [One OpenAPI Contract with a Generated TypeScript Client](one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md) — the documented exception.
- [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — the session cookie used here.
