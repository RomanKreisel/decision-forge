// Regenerates the Angular API client only when its inputs changed.
//
// Inputs: the generated OpenAPI spec (dist/openapi.json), the openapi-ts
// config and the resolved @hey-api/openapi-ts version. The marker lives inside
// the generated directory, which is gitignored: wiping the directory (fresh
// clone, `git clean -fdx`) also wipes the marker, so regeneration is forced.
//
// The `prebuild`, `prelint` and `pretest` hooks all call this script; a lock
// keeps concurrent invocations from writing the generated client twice.
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, openSync, closeSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const webUiDir = path.join(repoRoot, 'apps', 'web-ui');
const specPath = path.join(repoRoot, 'dist', 'openapi.json');
const configPath = path.join(webUiDir, 'openapi-ts.config.ts');
const generatedDir = path.join(webUiDir, 'src', 'app', 'core', 'api', 'generated');
const markerPath = path.join(generatedDir, '.openapi-ts-hash');
const lockPath = path.join(webUiDir, '.openapi-gen.lock');
const toolManifest = path.join(webUiDir, 'node_modules', '@hey-api', 'openapi-ts', 'package.json');
// Keep the stale threshold below the wait budget so a lock left behind by a
// crashed generator can be reclaimed by the next invocation instead of making
// it time out until the lock ages out.
const lockBudgetMs = 120_000;
const staleLockMs = 60_000;

function fail(message) {
  throw new Error(message);
}

function sleepSync(ms) {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

function readToolVersion() {
  if (!existsSync(toolManifest)) {
    fail(`missing ${toolManifest} — run "npm --prefix apps/web-ui ci" first.`);
  }
  return JSON.parse(readFileSync(toolManifest, 'utf8')).version;
}

function inputHash() {
  const hash = createHash('sha256');
  hash.update('openapi-gen-v1\n');
  hash.update(readToolVersion());
  hash.update('\n');
  hash.update(readFileSync(specPath));
  hash.update(readFileSync(configPath));
  return hash.digest('hex');
}

function isUpToDate(hash) {
  return (
    existsSync(path.join(generatedDir, 'index.ts')) &&
    existsSync(markerPath) &&
    readFileSync(markerPath, 'utf8').trim() === hash
  );
}

/** Takes the lock, waiting for a concurrent generator. Returns fd or null. */
function acquireLock() {
  const deadline = Date.now() + lockBudgetMs;
  for (;;) {
    try {
      return openSync(lockPath, 'wx');
    } catch (error) {
      if (error.code !== 'EEXIST') {
        throw error;
      }
      try {
        if (Date.now() - statSync(lockPath).mtimeMs > staleLockMs) {
          rmSync(lockPath, { force: true });
          continue;
        }
      } catch {
        continue;
      }
      if (Date.now() > deadline) {
        return null;
      }
      sleepSync(100);
    }
  }
}

function generate() {
  console.log('[openapi] regenerating the API client…');
  const bin = path.join(webUiDir, 'node_modules', '@hey-api', 'openapi-ts', 'bin', 'run.js');
  if (!existsSync(bin)) {
    fail(`missing ${bin} — run "npm --prefix apps/web-ui ci" first.`);
  }
  const result = spawnSync(process.execPath, [bin], { cwd: webUiDir, stdio: 'inherit' });
  if (result.error !== undefined) {
    fail(`could not run openapi-ts: ${result.error.message}`);
  }
  if (result.status !== 0) {
    fail(`openapi-ts failed (status ${String(result.status)})`);
  }
}

function main() {
  if (!existsSync(specPath)) {
    fail(`missing ${specPath} — run "npm run build:specgen" from the repository root first.`);
  }
  const hash = inputHash();
  if (isUpToDate(hash)) {
    console.log('[openapi] generated client up to date');
    return;
  }

  const lock = acquireLock();
  if (lock === null) {
    fail(`timed out waiting for ${lockPath}; delete it if no other generator is running.`);
  }
  try {
    // Another process may have finished while this one waited for the lock.
    if (isUpToDate(hash)) {
      console.log('[openapi] generated client up to date');
      return;
    }
    generate();
    mkdirSync(generatedDir, { recursive: true });
    writeFileSync(markerPath, `${hash}\n`, 'utf8');
    console.log('[openapi] generated client updated');
  } finally {
    try {
      closeSync(lock);
    } finally {
      rmSync(lockPath, { force: true });
    }
  }
}

try {
  main();
} catch (error) {
  const message = error instanceof Error ? error.message : String(error);
  console.error(`[openapi] ${message}`);
  process.exitCode = 1;
}
