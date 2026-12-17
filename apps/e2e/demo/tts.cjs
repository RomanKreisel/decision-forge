const { execFileSync, spawnSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');
const { KokoroTTS } = require(path.join(
  process.env.LOCALAPPDATA,
  'Temp',
  'opencode',
  'df-kokoro',
  'node_modules',
  'kokoro-js',
  'dist',
  'kokoro.cjs',
));

const repoRoot = path.resolve(__dirname, '..', '..', '..');
const outDir = path.join(repoRoot, 'tmp', 'demo-video', 'audio');
const ffmpeg = path.join(process.env.LOCALAPPDATA, 'Temp', 'opencode', 'df-ffmpeg', 'node_modules', 'ffmpeg-static', 'ffmpeg.exe');
const model = 'onnx-community/Kokoro-82M-v1.0-ONNX';
const voice = 'af_sarah';
const speed = 0.95;

const CLOSE_PHRASES = [
  'And there is more!',
  'Linting in CI,',
  'multiple AI providers with optional per-project API keys,',
  'the Windows launcher,',
  'and a CLI for the nerds among us.',
];
const closeText = CLOSE_PHRASES.join(' ');

const lines = [
  {
    id: '00-intro',
    shot: 'intro',
    gapAfterMs: 300,
    text: 'DecisionForge. The reasoning behind your architecture.',
  },
  {
    id: '01-hook',
    shot: 'hook',
    gapAfterMs: 450,
    text: 'You just introduced an in-memory cache. Six months from now, will anyone remember why?',
  },
  {
    id: '02-foundation',
    shot: 'foundation',
    gapAfterMs: 350,
    text: 'DecisionForge keeps every architecture decision as plain Markdown in your repository, next to the code it explains.',
  },
  {
    id: '03-ask',
    shot: 'ask',
    gapAfterMs: 400,
    text: 'Ask in your own words. Get an answer grounded in the decisions themselves.',
  },
  {
    id: '04-record',
    shot: 'record',
    gapAfterMs: 350,
    text: 'Open the record. The AI summary, the context, and the reasoning are all there.',
  },
  {
    id: '05-create',
    shot: 'create',
    gapAfterMs: 450,
    text: "A short interview. A few questions. Your template's structure. The assistant turns the answers into a complete, review-ready ADR: context, alternatives, consequences. And you can change the template and the interview prompt.",
  },
  {
    id: '06-review',
    shot: 'review',
    gapAfterMs: 350,
    text: 'Every AI edit is recorded. See the exact words that changed. Keep it, or undo it.',
  },
  {
    id: '07-export',
    shot: 'export',
    gapAfterMs: 350,
    text: 'Then share it as a print-ready PDF, or publish all your decisions as a static site.',
  },
  {
    id: '08-more',
    shot: 'more',
    gapAfterMs: 250,
    text: closeText,
  },
  {
    id: '09-tagline',
    shot: 'tagline',
    gapAfterMs: 0,
    text: 'DecisionForge. Architecture memory, built in.',
  },
];

let ttsPromise;

function getTts() {
  if (!ttsPromise) {
    ttsPromise = KokoroTTS.from_pretrained(model, { dtype: 'q8', device: 'cpu' });
  }
  return ttsPromise;
}

function probe(file) {
  try {
    execFileSync(ffmpeg, ['-hide_banner', '-i', file], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
  } catch (error) {
    const text = `${error.stdout ?? ''}\n${error.stderr ?? ''}`;
    const match = text.match(/Duration:\s*(\d+):(\d+):(\d+\.\d+)/);
    if (!match) throw new Error(`could not read duration of ${file}: ${text.slice(0, 400)}`);
    return Math.round((Number(match[1]) * 3600 + Number(match[2]) * 60 + Number(match[3])) * 1000);
  }
  throw new Error(`could not read duration of ${file}`);
}

function proportionalWords(text, durationMs) {
  const tokens = text.split(/\s+/).filter(Boolean);
  const weights = tokens.map(token => token.length + 1);
  const total = weights.reduce((sum, weight) => sum + weight, 0);
  let cursor = 0;
  return tokens.map((token, index) => {
    const duration = durationMs * (weights[index] / total);
    const word = { text: token, startMs: cursor, durationMs: duration };
    cursor += duration;
    return word;
  });
}

function speechSegments(file, durationMs) {
  const result = spawnSync(ffmpeg, [
    '-hide_banner', '-loglevel', 'info',
    '-i', file,
    '-af', 'silencedetect=noise=-40dB:d=0.10',
    '-f', 'null', '-',
  ], { encoding: 'utf8' });
  const text = `${result.stdout ?? ''}\n${result.stderr ?? ''}`;
  const starts = [...text.matchAll(/silence_start:\s*([\d.]+)/g)].map(match => Number(match[1]));
  const ends = [...text.matchAll(/silence_end:\s*([\d.]+)/g)].map(match => Number(match[1]));
  const segments = [];
  for (let index = 0; index < ends.length; index++) {
    const start = ends[index];
    const end = starts[index + 1] ?? durationMs / 1000;
    if (end - start > 0.05) segments.push([start, end]);
  }
  return segments;
}

function closeWords(file, durationMs) {
  const segments = speechSegments(file, durationMs);
  if (segments.length !== CLOSE_PHRASES.length) {
    console.warn(`close speech had ${segments.length} segments, expected ${CLOSE_PHRASES.length}; using proportional timings`);
    return proportionalWords(closeText, durationMs);
  }
  const words = [];
  CLOSE_PHRASES.forEach((phrase, phraseIndex) => {
    const [start, end] = segments[phraseIndex];
    const tokens = phrase.split(/\s+/).filter(Boolean);
    const weights = tokens.map(token => token.length + 1);
    const total = weights.reduce((sum, weight) => sum + weight, 0);
    let cursor = start;
    tokens.forEach((token, tokenIndex) => {
      const duration = (end - start) * (weights[tokenIndex] / total);
      words.push({ text: token, startMs: cursor * 1000, durationMs: duration * 1000 });
      cursor += duration;
    });
  });
  return words;
}

async function synth(line) {
  const tts = await getTts();
  const wav24 = path.join(outDir, `${line.id}.24k.wav`);
  const wav = path.join(outDir, `${line.id}.wav`);
  const audio = await tts.generate(line.text, { voice, speed });
  await audio.save(wav24);
  execFileSync(ffmpeg, ['-y', '-hide_banner', '-loglevel', 'error', '-i', wav24, '-ar', '48000', '-ac', '1', wav]);
  const ms = probe(wav);
  const words = line.id === '08-more' ? closeWords(wav, ms) : proportionalWords(line.text, ms);
  fs.writeFileSync(path.join(outDir, `${line.id}.words.json`), `${JSON.stringify(words, null, 2)}\n`, 'utf8');
  console.log(`${line.id}  ${(ms / 1000).toFixed(1)}s  ${line.text.slice(0, 60)}…`);
  return { ...line, audio: wav, durationMs: ms };
}

(async () => {
  fs.mkdirSync(outDir, { recursive: true });
  const result = [];
  for (const line of lines) result.push(await synth(line));
  const total = result.reduce((sum, line) => sum + line.durationMs + line.gapAfterMs, 0);
  fs.writeFileSync(
    path.join(outDir, 'timeline.json'),
    `${JSON.stringify({ voice: `kokoro:${voice}`, model, speed, lines: result, totalMs: total }, null, 2)}\n`,
    'utf8',
  );
  console.log(`total ${(total / 1000).toFixed(1)}s`);
})().catch(error => {
  console.error(error);
  process.exit(1);
});
