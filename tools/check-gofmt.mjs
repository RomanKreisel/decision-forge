// gofmt gate, shared by `lint:cli` and `check:fast`.
//
// Scan only the repository's Go roots so scratch directories (`tmp/`) and
// installed dependencies (`node_modules/`) are never walked.
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const goRoots = ['apps/cli', 'apps/launcher', 'pkg', 'tools', 'tools.go'];

const result = spawnSync('gofmt', ['-l', '-s', ...goRoots], {
  cwd: repoRoot,
  encoding: 'utf8',
});

if (result.error !== undefined) {
  console.error(`[gofmt] could not run gofmt: ${result.error.message}`);
  process.exit(1);
}

if (result.status !== 0) {
  console.error(`[gofmt] gofmt failed (status ${String(result.status)})`);
  const stderr = result.stderr.trim();
  if (stderr !== '') {
    console.error(stderr);
  }
  process.exit(1);
}

const offenders = result.stdout.trim();
if (offenders !== '') {
  console.error('[gofmt] these files are not formatted:');
  console.error(offenders);
  process.exit(1);
}
