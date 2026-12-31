# Demo video harness

Reproducible Playwright + TTS + ffmpeg pipeline for the DecisionForge marketing
video. It is separate from the E2E suite: the normal `npm test`/`npm run check`
does not pick up this directory.

## Prerequisites

- `dfcli.exe` built from the current tree (`npm run build`)
- Playwright Chromium (already installed for `apps/e2e`)
- `kokoro-js` for the local Apache-2.0 narration, installed outside the repo:
  `%LOCALAPPDATA%\Temp\opencode\df-kokoro` (the model downloads on first run)
- A full ffmpeg with libx264/AAC:
  `%LOCALAPPDATA%\Temp\opencode\df-ffmpeg\node_modules\ffmpeg-static\ffmpeg.exe`
- The music bed at `tmp/demo-video/music/pleasant-porridge.mp3`:
  “Pleasant Porridge” by Kevin MacLeod, CC BY 4.0,
  <https://incompetech.com/music/royalty-free/mp3-royaltyfree/Pleasant%20Porridge.mp3>

## Run

```bash
node apps/e2e/demo/tts.cjs        # generate Sarah's per-line audio + timeline
node apps/e2e/demo/record.cjs     # seed a project, record each shot
node apps/e2e/demo/assemble.cjs   # trim, mix music/voice, mux, write SRT + poster
node apps/e2e/demo/screenshots.cjs # refresh the committed README/marketing stills
node apps/e2e/demo/slideshow.cjs   # refresh the committed README slideshow (APNG)
```

`smoke.cjs` is a slower end-to-end sanity check of the same UI flow without
video.

The generated result is `tmp/demo-video/decision-forge-demo.mp4` with the SRT
at `tmp/demo-video/decision-forge-demo.srt` and the poster frame at
`tmp/demo-video/decision-forge-demo-poster.png`. The video, captions, and
poster are generated artifacts and are intentionally not committed; the
published copy is [on YouTube](https://youtu.be/n3R9uOvf2kI). The narration is
Kokoro-82M voice `af_sarah` (Apache 2.0), generated locally at speed 0.95.

`screenshots.cjs` recreates the documentation stills in `docs/assets/` from the
same seeded demo project and fake AI provider. It writes to `docs/assets` by
default; pass an output directory to review the captures elsewhere first:
`node apps/e2e/demo/screenshots.cjs tmp/screenshots-check`.

`slideshow.cjs` builds the README slideshow from the same seeded project: six
1200x675 scenes (ADR list, AI search, CLI terminal card, Markdown editor with
live preview, chat with change review, Mermaid ADR) with caption strips and a progress bar along the bottom edge that fills from 0
to 100% during each slide; the bar updates in tiny APNG sub-frames, so the file
stays small. It writes an APNG to
`docs/assets/decision-forge-demo.png` (pass a file path to write elsewhere). The
`.png` extension is intentional: browsers detect APNG by content, and GitHub
only serves repository images by extension. The script checks the frame count,
size, and that the output stays under 2.5 MB.

## How amendments work

The narration is a list of lines in `tts.cjs`. Each line has a stable id and a
shot id. The TTS generator writes `tmp/demo-video/audio/timeline.json` with the
measured duration of every line. The recorder saves one clip per shot under
`tmp/demo-video/raw/`. The assembler maps lines to clips, trims them, and mixes
the audio.

To change a line:

1. Edit the line in `tts.cjs`.
2. Re-run `tts.cjs` (regenerates that line and the timeline).
3. Re-run `assemble.cjs` if the visuals still fit.

To change a visual:

1. Edit the relevant shot in `record.cjs`.
2. Re-run `record.cjs` (all shots; the run is short and deterministic).
3. Re-run `assemble.cjs`.

The intro/outro cards and the “more” feature grid are inline HTML in
`record.cjs`, so their text and timing are versioned with the video.

## Notes

- The app is forced to English with `locale: 'en-US'` plus the project
  `ui-state` language.
- The demo uses a curated 10-ADR subset of `docs/adr`, including the Mermaid
  ADR. Summaries/previews are copied from the repository's cached sidecars and
  rewritten for the fake provider's model id.
- `DF_FAKE_SCRIPTS` points at `fixtures/chat-scripts`; the search rerank/answer
  and interview scripts are demo-specific, not the E2E fixtures.
- The print view is the app's real print-ready document. The PDF is generated
  by Playwright's `page.pdf()` from that view.
- Lower-third feature labels are `drawtext` overlays applied by `assemble.cjs`.
  They are not part of the recorded app and do not need a re-record when their
  copy changes.
