# DecisionForge demo video

Short marketing cut for architects and senior developers. The story is
architecture memory: decisions stay in the repository, the reasoning stays
answerable, and when a decision is missing the assistant helps write it.

- Runtime: about 92 seconds
- Voice: Kokoro-82M `af_sarah` (Apache 2.0), generated locally at speed 0.95
- Music: “Pleasant Porridge” by Kevin MacLeod (incompetech.com), CC BY 4.0
- Format: 1920×1080, 25 fps, H.264/AAC
- Recording: Playwright against a seeded local project; deterministic fake AI
  provider for repeatable takes

## Voiceover script

1. **Intro** — DecisionForge. The reasoning behind your architecture.
2. **Hook** — You just introduced an in-memory cache. Six months from now, will
   anyone remember why?
3. **Plain files** — DecisionForge keeps every architecture decision as plain
   Markdown in your repository, next to the code it explains.
4. **Ask the decisions** — Ask in your own words. Get an answer grounded in
   the decisions themselves.
5. **Open the record** — Open the record. The AI summary, the context, and the
   reasoning are all there.
6. **Create the next one** — A short interview. A few questions. Your
   template’s structure. The assistant turns the answers into a complete,
   review-ready ADR: context, alternatives, consequences. And you can change the
   template and the interview prompt.
7. **Review the change** — Every AI edit is recorded. See the exact words that
   changed. Keep it, or undo it.
8. **Share it** — Then share it as a print-ready PDF, or publish all your
   decisions as a static site.
9. **And there is more** — And there is more! Linting in CI, multiple AI
   providers with optional per-project API keys, the Windows launcher, and a
   CLI for the nerds among us.
10. **Tagline** — DecisionForge. Architecture memory, built in.

## Beats

| Beat | Visual |
| --- | --- |
| Intro | Logo fades in, wordmark, “The reasoning behind your architecture.” |
| Hook | 10-ADR list; slow cursor movement, “You just introduced an in-memory cache…” |
| Plain files | Mermaid ADR Markdown source and rendered diagram (the only Mermaid view) |
| Ask the decisions | “Why does DecisionForge use the filesystem as the only source of truth?” — AI Answer card with match chips |
| Open the record | Filesystem ADR read view: AI preview, then the layout code block |
| Create | Assistant drawer, two question cards, the developer visibly typing the access-pattern answer, the created in-memory HTTP cache ADR |
| Review | `/changes` with three blocks: two single-line word-level edits, then one added consequence; hold, then **Keep** |
| Share | Print view of the created ADR (3.5s), then the export page (3.5s) |
| More | Dark 5×2 feature grid: all ten tiles; the voiceover calls out linting, providers + per-project keys, the Windows launcher, and the CLI, and the matching tile(s) highlight |
| Tagline | Logo fades out with “Architecture memory, built in.” and the music credit |

The created decision is deliberately technical: use an in-memory HTTP response
cache instead of a Redis-backed cache, prioritizing architectural simplicity.
Roman Kreisel is always listed as a decision maker; the demo also adds Star
Trek characters as additional decision makers, consulted people, and informed
people.

## Locked creative decisions

These apply to every future cut, including the next re-render:

- **No ADR template edit dialog.** The template capability can be mentioned,
  but the dialog itself stays off camera.
- **The interviewed developer must visibly type.** At least one free-text
  answer is typed on camera with real key events; selecting radios or
  checkboxes alone is not enough.
- **Do not reuse the old taglines.** “Ask your architecture” and “Less effort.
  More trust. More value.” are retired.
- **Selected taglines:** intro “The reasoning behind your architecture.”;
  outro “Architecture memory, built in.”
- **Keep the spoken template/prompt line.** The create voiceover says
  “And you can change the template and the interview prompt.” The template
  dialog stays off camera.
- **Avoid “corpus” in narration.** Use “decisions”, “decision records”, or
  “decision history”; the term is not clear to every non-native speaker.
- **Review diff: at least three blocks.** The first two blocks are single-line
  replacements with only a few words changed per line; the third adds a
  consequence. The review shot shows all three before the keep action.
- **Hook:** “You just introduced an in-memory cache. Six months from now, will
  anyone remember why?”
- **Interview:** two questions. The first asks about the access pattern
  (“Many reads, few changes”, “Write-heavy”, “Mixed”); the developer selects
  the read-heavy option and visibly types “We see many reads on a small set of
  objects that change infrequently.”; the second question asks what rules out
  Redis.
- **Close features (ten tiles, no numbers):** linting in CI, git-friendly
  caches, custom system prompts, stable links, AI labels, multiple AI
  providers, per-project API keys, Windows launcher, Mermaid diagrams, CLI.
  Tiles carry no index numeral.
- **Close voiceover calls out only four groups:** linting in CI; multiple AI
  providers with optional per-project API keys as one phrase; the Windows
  launcher; the CLI. The other tiles stay on screen but are not narrated.
- **Highlight the current callout.** The spoken group’s tile (or the provider
  and key tiles together) gets an accent border and lifts while the others
  dim; the highlight follows the word timings from the TTS metadata. After
  the last callout, the full grid returns to normal for the hold.
- **Soft close-to-tagline transition.** The grid fades out and the tagline
  fades in over 0.6s each; no hard cut.
- **Scene labels.** Each feature beat carries a short lower-third naming what
  is on screen (plain Markdown, semantic search, AI summary, interview,
  review, print PDF, static site export). Labels fade in and out; they are
  burned in during assembly, not recorded in the app.
- **Share beat timing.** The print view and the export page each hold for 3.5
  seconds, so neither reads as an afterthought.

## Artifact

The video, captions, and poster are generated artifacts and are intentionally
not committed. Render them with the demo harness into `tmp/demo-video/`:

- Video: `tmp/demo-video/decision-forge-demo.mp4`
- Published copy: [Watch the demo on YouTube](https://youtu.be/n3R9uOvf2kI)
- Captions: `tmp/demo-video/decision-forge-demo.srt`
- Poster: `tmp/demo-video/decision-forge-demo-poster.png`
- Credits: [`CREDITS.md`](CREDITS.md)

## Rebuild

The recording harness lives in `apps/e2e/demo`. See
`apps/e2e/demo/README.md`. The rendered video is written to
`tmp/demo-video/decision-forge-demo.mp4`.
