// gofmt gate, shared by `lint:cli` and `check:fast`.
//
// Mirrors the previous inline `node -e` check in package.json: fail when
// `gofmt -l -s .` reports any file that would be rewritten.
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const result = spawnSync('gofmt', ['-l', '-s', '.'], {
  cwd: repoRoot,
  encoding: 'utf8',
});

if (result.error !== undefined) {
  console.error(`[gofmt] could not run gofmt: ${result.error.message}`);
  process.exit(1);
}

const offenders = result.stdout.trim();
if (offenders !== '') {
  console.error('[gofmt] these files are not formatted:');
  console.error(offenders);
  process.exit(1);
}
