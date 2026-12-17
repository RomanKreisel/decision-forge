// Builds the per-user Windows installer with Inno Setup. Run `npm run build`
// first so the Windows binaries exist in the repository root.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const installerScript = path.join(repoRoot, 'packaging', 'windows', 'decision-forge.iss');

function fail(message) {
  console.error(`[installer] ${message}`);
  process.exit(1);
}

function readVersion() {
  const version = JSON.parse(readFileSync(path.join(repoRoot, 'version.json'), 'utf8')).version;
  if (typeof version !== 'string') {
    fail('version.json does not contain a version string');
  }
  return version;
}

function numericVersion(version) {
  const match = /^(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$/.exec(version);
  if (match === null) {
    fail(`version ${version} must start with <major>.<minor>.<patch>`);
  }
  return `${match[1]}.${match[2]}.${match[3]}.0`;
}

function findIscc() {
  const candidates = [
    process.env.ISCC,
    process.env.INNO_SETUP_HOME && path.join(process.env.INNO_SETUP_HOME, 'ISCC.exe'),
    process.env.LOCALAPPDATA &&
      path.join(process.env.LOCALAPPDATA, 'Programs', 'Inno Setup 6', 'ISCC.exe'),
    process.env['ProgramFiles(x86)'] &&
      path.join(process.env['ProgramFiles(x86)'], 'Inno Setup 6', 'ISCC.exe'),
    process.env.ProgramFiles && path.join(process.env.ProgramFiles, 'Inno Setup 6', 'ISCC.exe'),
  ].filter(Boolean);

  for (const candidate of candidates) {
    if (existsSync(candidate)) {
      return candidate;
    }
  }

  const installRoots = [
    process.env.LOCALAPPDATA && path.join(process.env.LOCALAPPDATA, 'Programs'),
    process.env['ProgramFiles(x86)'],
    process.env.ProgramFiles,
  ].filter(Boolean);
  for (const root of installRoots) {
    if (!existsSync(root)) {
      continue;
    }
    const versions = readdirSync(root)
      .filter((name) => /^Inno Setup \d+/i.test(name))
      .sort()
      .reverse();
    for (const version of versions) {
      const candidate = path.join(root, version, 'ISCC.exe');
      if (existsSync(candidate)) {
        return candidate;
      }
    }
  }

  const where = spawnSync('where.exe', ['ISCC.exe'], { encoding: 'utf8' });
  if (where.status === 0) {
    const first = where.stdout.split(/\r?\n/).find((line) => line.trim() !== '');
    if (first !== undefined && existsSync(first.trim())) {
      return first.trim();
    }
  }

  fail(
    'Inno Setup 6 (ISCC.exe) was not found. Install it (winget install JRSoftware.InnoSetup) ' +
      'or set the ISCC environment variable to its full path.',
  );
}

function main() {
  if (process.platform !== 'win32') {
    fail('the Windows installer can only be built on Windows');
  }

  for (const artifact of ['dfcli.exe', 'DecisionForge.exe']) {
    if (!existsSync(path.join(repoRoot, artifact))) {
      fail(`${artifact} is missing; run "npm run build" first`);
    }
  }

  const version = readVersion();
  const outputDir = path.join(repoRoot, 'dist-release');
  const outputFile = path.join(outputDir, `decision-forge-${version}-windows-x64-setup.exe`);
  rmSync(outputFile, { force: true });
  mkdirSync(outputDir, { recursive: true });

  const iscc = findIscc();
  const result = spawnSync(
    iscc,
    [`/DVersion=${version}`, `/DNumericVersion=${numericVersion(version)}`, installerScript],
    { cwd: repoRoot, stdio: 'inherit' },
  );
  if (result.error !== undefined || result.status !== 0) {
    fail(`Inno Setup failed (status ${String(result.status)})`);
  }
  if (!existsSync(outputFile)) {
    fail(`expected the installer at ${path.relative(repoRoot, outputFile)}`);
  }

  console.log(`[installer] built ${path.relative(repoRoot, outputFile)}`);
}

main();
