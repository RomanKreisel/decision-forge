const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const repoRoot = path.resolve(__dirname, '..', '..', '..');
const workDir = path.join(repoRoot, 'tmp', 'demo-video');
const rawDir = path.join(workDir, 'raw');
const buildDir = path.join(workDir, 'build');
const audioDir = path.join(workDir, 'audio');
const musicFile = path.join(workDir, 'music', 'pleasant-porridge.mp3');
const ffmpeg = path.join(process.env.LOCALAPPDATA, 'Temp', 'opencode', 'df-ffmpeg', 'node_modules', 'ffmpeg-static', 'ffmpeg.exe');
const finalVideo = path.join(workDir, 'decision-forge-demo.mp4');
const finalSrt = path.join(workDir, 'decision-forge-demo.srt');
const posterFile = path.join(workDir, 'decision-forge-demo-poster.png');
const transcriptFile = path.join(workDir, 'decision-forge-demo.txt');
const creditsFile = path.join(workDir, 'CREDITS.md');

const plan = [
  { id: 'intro', duration: 5.5, shots: [{ file: 'intro', in: 0, speed: 1, fadeIn: 1.0 }] },
  { id: 'hook', duration: 7.6, shots: [{ file: 'hook', mark: 'ready', lead: 0.4, speed: 1 }] },
  { id: 'foundation', duration: 9.2, shots: [{ file: 'foundation', mark: 'fence', lead: 0.6, speed: 1, label: 'Plain Markdown · in your repo' }] },
  { id: 'ask', duration: 6.8, shots: [{ file: 'ask', mark: 'answer', lead: 2.2, speed: 1, label: 'Semantic search' }] },
  { id: 'record', duration: 7.4, shots: [{ file: 'record', mark: 'preview', lead: 0.4, speed: 1, label: 'AI summary & context' }] },
  {
    id: 'create',
    duration: 17.5,
    shots: [
      { file: 'create-chat', mark: 'send', lead: 0.8, speed: 'fit', fitEndMark: 'created', hold: 3.5, duration: 13.5, label: 'Guided ADR interview' },
      { file: 'create-adr', mark: 'preview', lead: 0.4, speed: 1, duration: 4.0, label: 'Review-ready ADR' },
    ],
  },
  { id: 'review', duration: 8.0, shots: [{ file: 'review', mark: 'diff', lead: 0.5, speed: 1, label: 'Review every AI edit' }] },
  {
    id: 'export',
    duration: 7.0,
    shots: [
      { file: 'export-print-popup', in: 2.3, speed: 1, duration: 3.5, label: 'Print-ready PDF' },
      { file: 'export-page', in: 2.0, speed: 1, duration: 3.5, label: 'Static site export' },
    ],
  },
  { id: 'more', duration: 15.0, shots: [{ file: 'more', in: 0, speed: 1, fadeOut: 0.6 }] },
  { id: 'tagline', duration: 7.5, shots: [{ file: 'tagline', in: 0, speed: 1, fadeIn: 0.6, fadeOutAt: 5.8, fadeOut: 1.7 }] },
];

const labelFont = 'C\\:/Windows/Fonts/segoeui.ttf';

function labelFilter(text, duration) {
  const start = 0.45;
  const end = Math.max(start + 1.0, duration - 0.30);
  const fade = 0.38;
  const alpha = [
    `if(lt(t,${start.toFixed(2)}),0`,
    `if(lt(t,${(start + fade).toFixed(2)}),(t-${start.toFixed(2)})/${fade.toFixed(2)}`,
    `if(lt(t,${(end - fade).toFixed(2)}),1`,
    `if(lt(t,${end.toFixed(2)}),(${end.toFixed(2)}-t)/${fade.toFixed(2)},0))))`,
  ].join(',');
  const safe = text.replace(/\\/g, '\\\\').replace(/'/g, "\\'").replace(/:/g, '\\:');
  return `drawtext=fontfile='${labelFont}':text='${safe}':fontcolor=0xf4f1ea:fontsize=30:box=1:boxcolor=0x121719@0.80:boxborderw=18:x=64:y=h-132:alpha='${alpha}'`;
}

function log(...args) {
  console.log('[assemble]', ...args);
}

function run(args) {
  log('ffmpeg', args.filter(arg => arg.length < 100).join(' '));
  execFileSync(ffmpeg, args, { stdio: ['ignore', 'inherit', 'inherit'], timeout: 600_000 });
}

function durationOf(file) {
  try {
    execFileSync(ffmpeg, ['-hide_banner', '-i', file], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
  } catch (error) {
    const text = `${error.stdout ?? ''}\n${error.stderr ?? ''}`;
    const match = text.match(/Duration:\s*(\d+):(\d+):(\d+\.\d+)/);
    if (match) return Number(match[1]) * 3600 + Number(match[2]) * 60 + Number(match[3]);
  }
  throw new Error(`could not read duration of ${file}`);
}

function loadJson(file) {
  if (!fs.existsSync(file)) throw new Error(`missing ${file}`);
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

function shotFile(name) {
  const file = path.join(rawDir, `${name}.webm`);
  if (!fs.existsSync(file)) throw new Error(`missing shot ${file}`);
  return file;
}

function shotStart(timings, shot) {
  if (typeof shot.in === 'number') return shot.in;
  const timing = timings[shot.file];
  if (!timing) throw new Error(`missing timing for ${shot.file}`);
  const mark = timing.marks?.[shot.mark];
  if (typeof mark !== 'number') throw new Error(`missing mark ${shot.file}.${shot.mark}`);
  return Math.max(0, mark / 1000 - (shot.lead ?? 0));
}

function buildSegment(shot, index, timings) {
  const input = shotFile(shot.file);
  const start = shotStart(timings, shot);
  let duration = shot.duration ?? null;
  let speed = shot.speed === 'fit' ? 1 : shot.speed ?? 1;
  let pad = 0;

  if (shot.speed === 'fit') {
    const timing = timings[shot.file];
    const startMark = timing.marks?.[shot.mark] ?? 0;
    const endMark = timing.marks?.[shot.fitEndMark] ?? startMark;
    const available = Math.max(0.5, (endMark - startMark) / 1000 + (shot.hold ?? 0));
    duration = shot.duration ?? 10;
    speed = Math.max(1, available / duration);
    if (available < duration) pad = duration - available;
  }

  if (duration === null) throw new Error(`shot ${shot.file} has no duration`);
  const inputWindow = duration * speed;
  const filters = [
    `trim=start=${start.toFixed(3)}:duration=${inputWindow.toFixed(3)}`,
    'setpts=(PTS-STARTPTS)',
  ];
  if (speed !== 1) filters.push(`setpts=PTS/${speed.toFixed(4)}`);
  if (pad > 0.01) filters.push(`tpad=stop_mode=clone:stop_duration=${pad.toFixed(3)}`);
  filters.push('scale=1920:1080:force_original_aspect_ratio=decrease');
  filters.push('pad=1920:1080:(ow-iw)/2:(oh-ih)/2:color=0xf6f4ef');
  filters.push('fps=25', 'setsar=1');
  if (shot.label) filters.push(labelFilter(shot.label, duration));
  if (shot.fadeIn) filters.push(`fade=t=in:st=0:d=${shot.fadeIn}`);
  if (shot.fadeOut) filters.push(`fade=t=out:st=${shot.fadeOutAt}:d=${shot.fadeOut}`);
  const out = path.join(buildDir, `segment-${String(index).padStart(2, '0')}.mp4`);
  run([
    '-y', '-hide_banner', '-loglevel', 'error',
    '-i', input,
    '-vf', filters.join(','),
    '-t', duration.toFixed(3),
    '-an', '-r', '25', '-c:v', 'libx264', '-preset', 'medium', '-crf', '18',
    '-pix_fmt', 'yuv420p', '-profile:v', 'high', '-level', '4.1', out,
  ]);
  const actual = durationOf(out);
  if (Math.abs(actual - duration) > 0.25) {
    throw new Error(`segment ${shot.file} is ${actual.toFixed(2)}s, expected ${duration.toFixed(2)}s`);
  }
  return out;
}

function buildVoice(timeline, starts, totalSeconds) {
  const args = ['-y', '-hide_banner', '-loglevel', 'error'];
  for (const line of timeline.lines) args.push('-i', line.audio);
  const filters = timeline.lines.map((line, index) => {
    const delay = Math.round(starts[line.id] * 1000);
    return `[${index}:a]aformat=sample_rates=48000:channel_layouts=stereo,adelay=${delay}|${delay}[a${index}]`;
  });
  const mixInputs = timeline.lines.map((_, index) => `[a${index}]`).join('');
  filters.push(`${mixInputs}amix=inputs=${timeline.lines.length}:normalize=0,apad=whole_dur=${totalSeconds.toFixed(3)},alimiter=limit=0.95[voice]`);
  const out = path.join(buildDir, 'voice.wav');
  args.push('-filter_complex', filters.join(';'), '-map', '[voice]', '-c:a', 'pcm_s16le', out);
  run(args);
  return out;
}

function buildMusic(totalSeconds) {
  const out = path.join(buildDir, 'music.wav');
  run([
    '-y', '-hide_banner', '-loglevel', 'error',
    '-ss', '40', '-t', totalSeconds.toFixed(3), '-i', musicFile,
    '-af', `highpass=f=45,lowpass=f=12000,volume=0.42,afade=t=in:st=0:d=1.5,afade=t=out:st=${(totalSeconds - 2).toFixed(3)}:d=2.0`,
    '-ac', '2', '-ar', '48000', '-c:a', 'pcm_s16le', out,
  ]);
  return out;
}

function mixAudio(voice, music) {
  const out = path.join(buildDir, 'audio.m4a');
  run([
    '-y', '-hide_banner', '-loglevel', 'error',
    '-i', voice, '-i', music,
    '-filter_complex', '[1:a][0:a]sidechaincompress=threshold=0.04:ratio=8:attack=15:release=350[ducked];[0:a][ducked]amix=inputs=2:normalize=0,alimiter=limit=0.95,loudnorm=I=-16:TP=-1.5:LRA=11,aresample=48000[a]',
    '-map', '[a]', '-c:a', 'aac', '-b:a', '192k', out,
  ]);
  return out;
}

function splitSentences(text) {
  return (text.match(/[^.!?]+[.!?]+(?:["')\]]+)?|[^.!?]+$/g) ?? [text])
    .map(part => part.trim())
    .filter(Boolean);
}

function writeSrt(timeline, starts) {
  const fmt = value => {
    const total = Math.max(0, value);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = Math.floor(total % 60);
    const ms = Math.round((total - Math.floor(total)) * 1000);
    return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')},${String(ms).padStart(3, '0')}`;
  };
  const cues = [];
  timeline.lines.forEach((line, index) => {
    const start = starts[line.id] + 0.10;
    const next = index + 1 < timeline.lines.length ? starts[timeline.lines[index + 1].id] : start + line.durationMs / 1000 + 0.4;
    const sentences = splitSentences(line.text);
    const totalChars = sentences.reduce((sum, sentence) => sum + sentence.length, 0);
    let cursor = start;
    sentences.forEach(sentence => {
      const span = (line.durationMs / 1000) * (sentence.length / totalChars);
      const end = Math.min(cursor + span + 0.10, next - 0.08);
      cues.push(`${cues.length + 1}\n${fmt(cursor)} --> ${fmt(end)}\n${sentence}\n`);
      cursor = end + 0.02;
    });
  });
  fs.writeFileSync(finalSrt, cues.join('\n'), 'utf8');
  fs.writeFileSync(transcriptFile, `${timeline.lines.map(line => line.text).join('\n\n')}\n`, 'utf8');
}

function main() {
  const timeline = loadJson(path.join(audioDir, 'timeline.json'));
  const timings = loadJson(path.join(workDir, 'timings.json'));
  fs.rmSync(buildDir, { recursive: true, force: true });
  fs.mkdirSync(buildDir, { recursive: true });

  const totalSeconds = plan.reduce((sum, segment) => sum + segment.duration, 0);
  const starts = {};
  let cursor = 0;
  for (const segment of plan) {
    const line = timeline.lines.find(item => item.shot === segment.id || (segment.id === 'create' && item.shot === 'create'));
    if (line) starts[line.id] = cursor + (segment.id === 'intro' ? 0.40 : 0.10);
    cursor += segment.duration;
  }
  for (const line of timeline.lines) {
    if (starts[line.id] === undefined) throw new Error(`no slot for narration line ${line.id}`);
  }
  log(`timeline ${totalSeconds.toFixed(1)}s; narration ${(timeline.totalMs / 1000).toFixed(1)}s`);

  const resolvedShots = [];
  for (const segment of plan) {
    for (const shot of segment.shots) {
      const duration = shot.duration ?? (segment.shots.length === 1 ? segment.duration : undefined);
      if (duration === undefined) throw new Error(`no planned duration for ${shot.file}`);
      resolvedShots.push({ ...shot, duration });
    }
  }

  const segments = [];
  for (let i = 0; i < resolvedShots.length; i++) {
    const shot = resolvedShots[i];
    const isFirst = i === 0;
    const isLast = i === resolvedShots.length - 1;
    const fadeIn = shot.fadeIn ?? (isFirst ? undefined : 0.18);
    const fadeOut = shot.fadeOut ?? (isLast ? undefined : isFirst ? 0.25 : 0.18);
    const fadeOutAt = shot.fadeOutAt ?? (fadeOut !== undefined ? shot.duration - fadeOut : undefined);
    segments.push(buildSegment({ ...shot, fadeIn, fadeOut, fadeOutAt }, i, timings));
  }

  const listFile = path.join(buildDir, 'concat.txt');
  fs.writeFileSync(listFile, segments.map(file => `file '${file.replace(/'/g, "'\\''")}'`).join('\n'), 'utf8');
  const videoFile = path.join(buildDir, 'video.mp4');
  run(['-y', '-hide_banner', '-loglevel', 'error', '-f', 'concat', '-safe', '0', '-i', listFile, '-c', 'copy', videoFile]);

  const voice = buildVoice(timeline, starts, totalSeconds);
  const music = buildMusic(totalSeconds);
  const audio = mixAudio(voice, music);

  run([
    '-y', '-hide_banner', '-loglevel', 'error',
    '-i', videoFile, '-i', audio,
    '-c:v', 'copy', '-c:a', 'copy', '-t', totalSeconds.toFixed(3), '-movflags', '+faststart', finalVideo,
  ]);

  writeSrt(timeline, starts);
  fs.writeFileSync(creditsFile, [
    '# Demo video credits',
    '',
    '- Narration: Kokoro-82M, voice `af_sarah` (Apache 2.0), synthesized locally.',
    '- Music: “Pleasant Porridge” by Kevin MacLeod (incompetech.com), licensed under Creative Commons Attribution 4.0.',
    '- Footage: DecisionForge demo project, recorded with Playwright.',
    '',
  ].join('\n'), 'utf8');

  const actual = durationOf(finalVideo);
  run([
    '-y', '-hide_banner', '-loglevel', 'error',
    '-ss', '2.6', '-i', finalVideo,
    '-frames:v', '1', '-vf', 'scale=1920:1080',
    posterFile,
  ]);
  log(`final ${finalVideo} (${actual.toFixed(2)}s)`);
  log(`poster ${posterFile}`);
  log(`subtitles ${finalSrt}`);
}

try {
  main();
} catch (error) {
  console.error(error);
  process.exit(1);
}
