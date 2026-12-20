// Preflight for `npm run dev`.
//
// apps/cli/web-ui embeds `dist/browser` with //go:embed, so the directory must
// contain files before any Go build runs. Without this check the first
// `npm run dev` on a fresh clone fails with "pattern dist/browser: no matching
// files found" instead of telling the user what to run.
import { spawnSync } from 'node:child_process';
import { existsSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const distDir = join(root, 'apps', 'cli', 'web-ui', 'dist', 'browser');
const specFile = join(root, 'dist', 'openapi.json');

function npmRunCommand(script) {
  if (process.platform === 'win32') {
    return {
      command: process.env.ComSpec ?? 'cmd.exe',
      args: ['/d', '/s', '/c', `npm run ${script}`],
    };
  }
  return { command: 'npm', args: ['run', script] };
}

function run(script) {
  console.log(`[dev] building missing prerequisite: npm run ${script}`);
  const { command, args } = npmRunCommand(script);
  const result = spawnSync(command, args, {
    cwd: root,
    stdio: 'inherit',
  });
  if (result.error !== undefined) {
    console.error(`[dev] could not run npm run ${script}: ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) {
    const reason =
      result.signal !== null ? `signal ${result.signal}` : `status ${String(result.status)}`;
    console.error(`[dev] npm run ${script} failed (${reason})`);
    process.exit(result.status ?? 1);
  }
}

// A placeholder index.html is tracked so a fresh clone can compile. It is not
// a built app, so look for Angular's hashed entry bundle instead of merely
// checking whether the directory is non-empty.
function hasBuiltAssets() {
  return existsSync(distDir) && readdirSync(distDir).some(name => /^main-.*\.js$/.test(name));
}

if (hasBuiltAssets()) {
  process.exit(0);
}

if (!existsSync(specFile)) {
  run('build:specgen');
  if (!existsSync(specFile)) {
    console.error(`[dev] build:specgen finished but ${specFile} is still missing.`);
    process.exit(1);
  }
}
run('build:web-ui');
if (!hasBuiltAssets()) {
  console.error(
    `[dev] build:web-ui finished but ${distDir} has no built Angular entry bundle (main-*.js).`,
  );
  process.exit(1);
}
