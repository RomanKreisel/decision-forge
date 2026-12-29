// Builds the CLI for an explicit GOOS/GOARCH target. Used by the release
// workflow for cross-compiled desktop artifacts; the Windows build keeps
// using build-binaries.mjs so the tray launcher and winres resources are built
// on a Windows runner.
import { spawnSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { compressWebUiAssets } from './compress-web-ui-assets.mjs';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function fail(message) {
  console.error(`[release] ${message}`);
  process.exit(1);
}

function readArg(name) {
  const index = process.argv.indexOf(name);
  if (index === -1 || process.argv[index + 1] === undefined) {
    fail(`missing ${name} <value>`);
  }
  return process.argv[index + 1];
}

const goos = readArg('--goos');
const goarch = readArg('--goarch');
const out = path.resolve(repoRoot, readArg('--out'));

mkdirSync(path.dirname(out), { recursive: true });

compressWebUiAssets();

const result = spawnSync('go', ['build', '-ldflags', '-s -w', '-o', out, './apps/cli'], {
  cwd: repoRoot,
  stdio: 'inherit',
  env: {
    ...process.env,
    GOOS: goos,
    GOARCH: goarch,
    CGO_ENABLED: process.env.CGO_ENABLED ?? '0',
  },
});
if (result.error !== undefined || result.status !== 0) {
  fail(`go build for ${goos}/${goarch} failed (status ${String(result.status)})`);
}

console.log(`[release] built ${goos}/${goarch} -> ${path.relative(repoRoot, out)}`);
