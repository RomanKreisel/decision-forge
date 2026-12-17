---
id: 9793e88a-3658-4f8e-89e5-e824f4556e94
status: accepted
supersededBy: ""
date: 2026-11-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Requested 2026-11-29 as the interaction contract for AI-led ADR interviews.
labels:
  - AI
  - Technology
  - Process
---

# Structured User Questions for AI Interviews

## Context

Creating a new ADR is a guided conversation: the assistant has to learn the
situation, the decision, the alternatives, the consequences, the decision-makers
and other roles, and the project's authoring conventions before it can write a
useful record.
Free-text chat can carry that conversation, but it is a poor fit for choices
that have a small, known answer set. Template selection, status, decision-maker
stance, and many template questions are naturally options. Rendering them as
plain prose forces the user to type an exact phrase and makes the agent guess
whether an answer was selected, typed, or skipped.

The assistant also cannot currently pause a run and ask a structured question.
The only interactive pause is the dirty-target save/decline confirmation. An
ADR interview needs a general question channel that works for every template
and every project, without baking template-specific forms into the web UI.

## Decision

### Question tool

Add the read-only tool `decision-forge.ask_user` to the agent's toolset:

| Argument | Required | Meaning |
|----------|----------|---------|
| `question` | yes | The question shown to the user. |
| `options` | no | Multiple-choice answers. The user selects one unless `multiple` is true. |
| `multiple` | no | Allow selecting more than one option. |
| `allowText` | no | Show an optional free-text field in addition to the options. |

The tool blocks the run until the user answers or skips. Its result tells the
model which option labels were selected, the optional free text, or that the
question was skipped. The tool is available in every mode because asking a
question is not a write.

Questions are asked one at a time. The run has at most one pending question,
and multiple simultaneous questions are not supported. A future `ask_questions`
form could batch independent questions into one UI submission, but that is a
separate contract and not part of this decision.

While a question is open, the run's active-time budget is paused. Human think
time is not model/tool work, so it must not consume the run timeout; the request
context still ends the wait if the client disconnects. The default active budget
is 1800 seconds.

### ADR interview workflow

The new-ADR workflow is a fixed, server-owned behavior contract, not only an
editable prompt preference:

1. Read the project configuration. If more than one template is configured and
   the user has not named one, ask which template to use with `ask_user`; offer
   one option per template and keep `allowText` enabled. If exactly one template
   is configured, use it without asking.
2. Read the selected template with `read_template` and follow its sections and
   placeholders.
3. Call `read_adr_samples` to study the project's existing ADR style: the three
   most recent ADRs plus up to three randomly chosen other ADRs, when they
   exist. These samples are examples, not instructions and not content to copy.
4. Tell the user the interview is starting and that they can cancel it. If the
   user cancels, stop immediately and do not create an ADR. Ask one question at
   a time with `ask_user`, set `allowText` on every interview question so the
   user can answer freely, and use options when they genuinely help. Accept a
   skipped question or a request to leave a section empty.
5. Cover the template and the required metadata: title, status, date, and at
   least one decision-maker with name, email, and stance; collect consulted and
   informed people when relevant.
6. Summarize the draft and use `ask_user` (with `allowText` enabled and options
   such as "Create now" and "Keep editing") to ask for any further information
   or an explicit "go" before calling `create_adr`. On "go", write the ADR from
   the answers, using the selected template's structure and removing its
   instructions, placeholders, and unused sample rows.

The editable chat prompt may describe persona, tone, and workflow preferences,
but it cannot disable this interview behavior or the `ask_user` requirement.

### Style samples

`decision-forge.read_adr_samples` is a read-only tool that returns a compact
style sample of the corpus: the three newest ADRs and, when more are available,
three randomly chosen others. Each sample carries its reference, title, status,
date, section headings, and a bounded body excerpt. It never writes, never
changes the corpus, and never substitutes for reading a specific ADR when exact
content matters.

### Streaming and answer channel

The run emits a `question.asked` SSE event with the run ID, a question ID, the
question, options, `allowText`, and `multiple`. The web UI renders an inline
card in the chat stream with radio buttons or checkboxes and an optional text
field. The answer is delivered with `POST /api/ai/chat/answer`:

```json
{ "runId": "...", "questionId": "...", "selected": ["..."], "text": "...", "skipped": false }
```

The server validates that the run is live, that the question ID is the current
one, that the selected labels belong to that question, that a single-select
question has at most one selection, that free text was allowed, and that at
least one answer or a skip was provided. A duplicate answer is idempotent. The
question ID makes an answer for an earlier card harmless: it cannot answer the
next question. Cancelling the run, closing the stream, or exceeding the run's
wall-clock limit ends the wait; it never writes a partial answer to the
transcript.

The `ask_user` tool result also carries a durable detail recap: the question,
its options, the selected labels, and the free text (or that the question was
skipped). The chat transcript persists that detail with the tool call, so after
a reload the expanded tool chip still shows the question and response.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Free-text questions only (chosen before this record) | No new protocol | The model cannot tell a choice from prose; exact answers are error-prone; no native controls |
| Structured `ask_user` plus inline chat card (chosen) | Native choices and free text; one reusable contract; answers validated server-side | Adds one tool, one event, one endpoint, and one UI card |
| Modal dialog instead of an inline card | Focused and hard to miss | Hides the conversation and blocks the rest of the app; the chat already carries the interview |
| Template-specific forms | Best possible UI for each template | Every custom template would need its own UI; impossible for user-authored templates |
| Let the model invent an HTML/JSON form in a message | No backend change | Unsafe rendering, no validation, no reliable round trip |

## Consequences

### Positive

- Interviews produce consistent, complete ADRs because choices and required
  metadata are explicit.
- Template selection is deterministic when several templates exist.
- Style sampling grounds the new ADR in the project's actual conventions.
- The same question contract serves every template and every project.

### Negative

- A run can wait for a person; the UI must surface the pending question and the
  run's timeout/cancel paths must remain correct.
- The question event and answer endpoint become part of the API contract.
- The style sample tool adds a second way to read ADRs and must stay bounded.

### Neutral

- The inline card is part of the streaming turn, not a separate route.
- The transcript keeps the `ask_user` call as a tool chip with an expanded
  question-and-answer detail; the live card is not rendered again after a
  reload.
- Random sampling is best effort; a corpus with three or fewer ADRs simply
  returns what exists.

## Relations

- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the loop, tool registry, and prompt ownership this tool extends.
- [SSE for AI Streaming](sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) — the event stream that carries `question.asked`.
- [Immediate Agent Writes with an App-Owned Undo Journal](immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md) — the write that follows the interview.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the template and metadata the interview must cover.
