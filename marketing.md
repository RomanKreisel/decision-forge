<div align="center">

<img src="docs/assets/decision-forge.png" width="112" alt="DecisionForge logo">

# DecisionForge

**Architecture decisions, documented where they belong — and kept usable.**

*An ADR workspace that lives in your repo, reviews like code, and answers questions like the teammate who was in the room.*

<p><a href="https://github.com/RomanKreisel/decision-forge#install"><strong>Install DecisionForge →</strong></a> · <a href="https://github.com/RomanKreisel/decision-forge">View source on GitHub →</a></p>

</div>

> **In one breath:** plain Markdown ADRs in Git, a Go CLI and a local web UI over the same corpus, stable decision links, a lint gate you can put in CI, and an AI assistant that reads and edits the records with a reviewable undo journal.

**Works without AI. Gets sharper with it.** The files, search, lint, and review flow are fully local. AI adds semantic answers and editing when you enable it.

[![Watch the DecisionForge demo on YouTube](https://img.youtube.com/vi/n3R9uOvf2kI/maxresdefault.jpg)](https://youtu.be/n3R9uOvf2kI)

<p align="center"><sub><a href="https://youtu.be/n3R9uOvf2kI">Watch the 90-second demo on YouTube</a> — plain Markdown records, semantic answers, a guided ADR interview, reviewable AI edits, export, and the CLI.</sub></p>

---

## ADRs are agent context

Coding agents are fast, but they don't know why the system looks the way it does. A stable corpus of Architecture Decision Records (ADRs) gives them a reference to stay close to the decided architecture — and gives you a way to find where the code has drifted from it before it ships.

![A decision in the read view](docs/assets/adr-read.png)

<p align="center"><sub>The read view: context, alternatives, consequences, and the people who agreed. This is why decisions are worth writing down.</sub></p>

## Code tells you what. ADRs tell you why.

The reasoning behind a system usually lives in PR threads, incident calls, and the heads of people who eventually leave. ADRs put it next to the code, where it can be reviewed, versioned, and found again.

ADRs are the cheapest institutional memory you can commit to a repository. DecisionForge makes them hold up over time.

> **A wiki is where decisions go to be forgotten. A repository is where they go to be reviewed.**

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/icons/branch.svg" width="22" alt="">
      <strong>Git-native</strong><br>
      One decision, one Markdown file. Diff it, blame it, review it like code. No export, no proprietary store.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/icons/link.svg" width="22" alt="">
      <strong>Links that travel</strong><br>
      Links are converted automatically, so they work locally, in the web app, and in a published static deployment. Renaming a record doesn't break them.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/icons/conveyor.svg" width="22" alt="">
      <strong>CI-ready</strong><br>
      A deterministic lint gate catches broken links, duplicates, and drift. Exit codes for CI; JSON for machines.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/icons/terminal.svg" width="22" alt="">
      <strong>Local-first</strong><br>
      No hosted service, database, or account. Your corpus in your repo, secrets in the OS keychain.
    </td>
  </tr>
</table>

---

## <img src="docs/assets/icons/chat.svg" width="22" alt=""> Talk to your decisions

Keyword search always works. With AI enabled, ask in your own words and get a grounded answer with citations — then open the decisions behind it.

![A question in the AI semantic search](docs/assets/ai-search.png)

<p align="center"><sub>A question in the list search. The answer is grounded in the matching decisions, with citations and match ratings.</sub></p>

The assistant goes further: it reads the actual records, answers with links, and edits them with a reviewable trail.

- **Onboarding:** *"Which five decisions should I read first?"*
- **Memory:** *"Why did we choose this in 2016?"*
- **Review:** *"Does this change contradict an earlier decision?"*

---

## <img src="docs/assets/icons/shield.svg" width="22" alt=""> AI with a paper trail

Read mode has no write tools. Edit mode writes immediately, and every change is captured as a readable diff. Keep what you want; undo the rest.

**The model writes. You decide what survives.**

![Reviewing an AI-written change with the chat that led to it](docs/assets/ai-changes-chat.png)

<p align="center"><sub>The review and the chat that led to it, side by side. Keep what you want; undo the rest.</sub></p>

---

## Why it matters

- **Onboarding without archaeology.** New engineers ask the corpus, not the same senior engineer.
- **Decisions that survive turnover.** The reasoning outlives the person who made it.
- **AI you can audit.** Every write has a diff; every change has an undo record.

For engineers: a searchable *why* next to the code. For the people who sign the checks: an audit trail, a higher bus factor, and no per-seat SaaS bill.

**Your architecture already has a history. Make it reviewable.**

<p align="center"><sub><a href="LICENSE.txt">MIT</a> · <a href="https://github.com/RomanKreisel/decision-forge#install">Install</a> · <a href="https://github.com/RomanKreisel/decision-forge">GitHub</a> · local-first · pre-1.0</sub></p>
