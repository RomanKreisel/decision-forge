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

function run(script) {
  console.log(`[dev] building missing prerequisite: npm run ${script}`);
  const result = spawnSync('npm', ['run', script], {
    cwd: root,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  });
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}

// A placeholder index.html is tracked so a fresh clone can compile. It is not
// a built app, so look for Angular's hashed entry bundle instead of merely
// checking whether the directory is non-empty.
const hasBuiltAssets =
  existsSync(distDir) && readdirSync(distDir).some(name => /^main-.*\.js$/.test(name));
if (hasBuiltAssets) {
  process.exit(0);
}

if (!existsSync(specFile)) {
  run('build:specgen');
}
run('build:web-ui');
