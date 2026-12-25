// Gate runner: runs the check stages, keeps full logs out of the console and
// prints a compact pass/fail summary that both humans and agents can read.
//
//   node tools/check.mjs fast    # gofmt + vet + ESLint only (~15-40 s)
//   node tools/check.mjs unit    # specgen + all lint/unit suites (~60-70 s)
//   node tools/check.mjs e2e     # E2E suite only
//   node tools/check.mjs full    # unit + E2E (the CI gate)
//
// Per-stage output goes to .cache/check/<stage>.log; .cache/check/summary.json
// records stage, status, duration and log path. On failure the last lines of
// the failing stage's log are printed and its exit code is propagated.
import { spawn, spawnSync } from 'node:child_process';
import { createWriteStream, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const logDir = path.join(repoRoot, '.cache', 'check');
const verbose = process.argv.includes('--verbose') || process.env.DF_CHECK_VERBOSE === '1';
const isWindows = process.platform === 'win32';
const tailLines = 60;

const modes = {
  fast: {
    pre: [],
    groups: [
      [
        { label: 'gofmt', script: 'lint:gofmt' },
        { label: 'go-vet', script: 'lint:go-vet' },
        { label: 'web-lint', script: 'lint:web-ui' },
        { label: 'e2e-lint', script: 'lint:e2e' },
      ],
    ],
    post: [],
  },
  unit: {
    pre: [
      { label: 'specgen', script: 'build:specgen' },
      { label: 'openapi-client', script: 'build:openapi-client' },
    ],
    groups: [
      // The web UI suite mounts the real Markdown editor, which lazily imports
      // Milkdown. Keep its group light so the jsdom workers are not starved.
      [
        { label: 'web-test', script: 'test:web-ui' },
        { label: 'gofmt', script: 'lint:gofmt' },
        { label: 'e2e-lint', script: 'lint:e2e' },
      ],
      [
        { label: 'go-test', script: 'test:cli' },
        { label: 'go-lint', script: 'lint:cli' },
        { label: 'web-lint', script: 'lint:web-ui' },
        { label: 'adr-lint', script: 'lint:adr' },
        { label: 'dependabot-ignore', script: 'check:dependabot' },
        { label: 'tools-test', script: 'test:tools' },
      ],
    ],
    post: [],
  },
  e2e: {
    pre: [],
    groups: [],
    post: [{ label: 'e2e', script: 'check:e2e' }],
  },
  full: {
    pre: [
      { label: 'specgen', script: 'build:specgen' },
      { label: 'openapi-client', script: 'build:openapi-client' },
    ],
    groups: [
      [
        { label: 'web-test', script: 'test:web-ui' },
        { label: 'gofmt', script: 'lint:gofmt' },
        { label: 'e2e-lint', script: 'lint:e2e' },
      ],
      [
        { label: 'go-test', script: 'test:cli' },
        { label: 'go-lint', script: 'lint:cli' },
        { label: 'web-lint', script: 'lint:web-ui' },
        { label: 'adr-lint', script: 'lint:adr' },
        { label: 'dependabot-ignore', script: 'check:dependabot' },
        { label: 'tools-test', script: 'test:tools' },
      ],
    ],
    post: [{ label: 'e2e', script: 'check:e2e' }],
  },
};

const mode = process.argv.find(arg => Object.hasOwn(modes, arg)) ?? 'full';
const plan = modes[mode];
const summary = [];

mkdirSync(logDir, { recursive: true });

const running = new Map();
const cancelled = new Set();

function formatDuration(ms) {
  if (ms < 60_000) {
    return `${(ms / 1000).toFixed(1)}s`;
  }
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.round((ms % 60_000) / 1000);
  return `${String(minutes)}m ${String(seconds).padStart(2, '0')}s`;
}

function terminate(child) {
  if (child.pid === undefined) {
    return;
  }
  if (isWindows) {
    spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { stdio: 'ignore' });
  } else {
    child.kill('SIGTERM');
  }
}

function cancelOthers(exceptLabel) {
  for (const [label, child] of running) {
    if (label !== exceptLabel) {
      cancelled.add(label);
      terminate(child);
    }
  }
}

function readTail(logPath) {
  try {
    const lines = readFileSync(logPath, 'utf8').split(/\r?\n/);
    while (lines.length > 0 && lines[lines.length - 1] === '') {
      lines.pop();
    }
    return lines.slice(-tailLines).join('\n');
  } catch {
    return '(log unavailable)';
  }
}

function runStage(stage, index) {
  const started = Date.now();
  const logPath = path.join(logDir, `${String(index)}-${stage.label}.log`);
  const log = createWriteStream(logPath);
  const child = spawn(`npm run ${stage.script}`, {
    cwd: repoRoot,
    shell: true,
    env: { ...process.env, npm_config_loglevel: 'error' },
  });
  running.set(stage.label, child);

  child.stdout.on('data', chunk => {
    log.write(chunk);
    if (verbose) {
      process.stdout.write(chunk);
    }
  });
  child.stderr.on('data', chunk => {
    log.write(chunk);
    if (verbose) {
      process.stderr.write(chunk);
    }
  });

  return new Promise(resolve => {
    let settled = false;
    const finish = (status, signal) => {
      if (settled) {
        return;
      }
      settled = true;
      running.delete(stage.label);
      const durationMs = Date.now() - started;
      log.end();
      const wasCancelled = cancelled.has(stage.label);
      const ok = !wasCancelled && status === 0;
      const marker = wasCancelled ? '-' : ok ? '✓' : '✗';
      console.log(`[check] ${marker} ${stage.label} (${formatDuration(durationMs)})`);
      resolve({
        label: stage.label,
        script: stage.script,
        status: wasCancelled ? null : status,
        cancelled: wasCancelled,
        durationMs,
        log: path.relative(repoRoot, logPath).split(path.sep).join('/'),
        signal,
      });
    };
    child.on('error', error => {
      log.write(`${error.message}\n`);
      finish(1, null);
    });
    child.on('close', (status, signal) => finish(status, signal));
  });
}

async function runSequential(stages) {
  const results = [];
  for (const [index, stage] of stages.entries()) {
    const result = await runStage(stage, index);
    summary.push(result);
    results.push(result);
    if (result.status !== 0) {
      return { results, failed: result };
    }
  }
  return { results, failed: null };
}

async function runParallel(stages) {
  const results = [];
  let failed = null;
  await Promise.all(
    stages.map(async (stage, index) => {
      const result = await runStage(stage, index);
      results.push(result);
      // Fail fast: the first real failure terminates the remaining stages.
      if (failed === null && !result.cancelled && result.status !== 0) {
        failed = result;
        cancelOthers(stage.label);
      }
    }),
  );
  const order = new Map(stages.map((stage, index) => [stage.label, index]));
  results.sort((left, right) => order.get(left.label) - order.get(right.label));
  results.forEach(result => summary.push(result));
  return { results, failed };
}

function writeSummary(ok, durationMs) {
  const payload = {
    mode,
    ok,
    startedAt: new Date(Date.now() - durationMs).toISOString(),
    durationMs,
    stages: summary,
  };
  writeFileSync(path.join(logDir, 'summary.json'), `${JSON.stringify(payload, null, 2)}\n`, 'utf8');
}

function reportFailure(failed) {
  console.error(`[check] failing stage: ${failed.label} (npm run ${failed.script})`);
  console.error(`[check] full log: ${failed.log}`);
  console.error('[check] ---- last lines ----');
  console.error(readTail(path.join(repoRoot, failed.log)));
  console.error('[check] --------------------');
}

function main() {
  const started = Date.now();
  console.log(`[check] mode: ${mode}`);

  return (async () => {
    if (plan.groups.length === 0 && plan.pre.length === 0 && plan.post.length > 0) {
      const { failed } = await runSequential(plan.post);
      return failed;
    }

    const before = await runSequential(plan.pre);
    if (before.failed !== null) {
      return before.failed;
    }
    for (const group of plan.groups) {
      const parallel = await runParallel(group);
      if (parallel.failed !== null) {
        return parallel.failed;
      }
    }
    const after = await runSequential(plan.post);
    return after.failed;
  })().then(failed => {
    const durationMs = Date.now() - started;
    const ok = failed === null;
    writeSummary(ok, durationMs);
    if (ok) {
      console.log(`[check] PASS in ${formatDuration(durationMs)} — logs: .cache/check/`);
      process.exitCode = 0;
      return;
    }
    reportFailure(failed);
    console.error(`[check] FAIL in ${formatDuration(durationMs)} — logs: .cache/check/`);
    process.exitCode = failed.status === null || failed.status === 0 ? 1 : failed.status;
  });
}

process.on('SIGINT', () => {
  cancelOthers('');
  process.exitCode = 130;
  setTimeout(() => process.exit(130), 250).unref();
});
process.on('SIGTERM', () => {
  cancelOthers('');
  process.exitCode = 143;
  setTimeout(() => process.exit(143), 250).unref();
});

main();
