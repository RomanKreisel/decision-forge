// Builds the Go binaries: dfcli everywhere, and on Windows additionally the
// GUI-subsystem DecisionForge.exe tray launcher with embedded icon/version
// resources. The Windows resource (.syso) files are generated during the build
// and cached in .cache/winres keyed by a hash of icon + version + templates,
// so unchanged inputs skip the generator entirely.
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { compressWebUiAssets } from './compress-web-ui-assets.mjs';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const goWinres = 'github.com/tc-hib/go-winres@v0.3.3';

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: options.cwd ?? repoRoot,
    stdio: 'inherit',
    shell: options.shell ?? false,
    env: options.env ?? process.env,
  });
  if (result.error !== undefined) {
    throw new Error(`${command} ${args.join(' ')} could not run: ${result.error.message}`);
  }
  if (result.status !== 0) {
    const reason =
      result.signal !== null ? `signal ${result.signal}` : `status ${String(result.status)}`;
    throw new Error(`${command} ${args.join(' ')} failed (${reason})`);
  }
}

function hashInputs(inputs) {
  const hash = createHash('sha256');
  for (const file of inputs) {
    hash.update(file);
    hash.update(readFileSync(path.join(repoRoot, file)));
  }
  return hash.digest('hex').slice(0, 16);
}

// Generates the per-size PNG icon entries with the pure-Go make-ico tool and
// returns the icon cache directory. go-winres cannot read .ico containers, so
// the winres templates reference these PNGs instead.
function prepareIconSources(hash) {
  const iconDir = path.join(repoRoot, '.cache', 'winres', hash, 'icons');
  mkdirSync(iconDir, { recursive: true });
  run('go', [
    'run',
    './tools/make-ico',
    '-in', path.join(repoRoot, 'apps', 'web-ui', 'public', 'decision-forge.png'),
    '-out', path.join(iconDir, 'dfcli.ico'),
    '-pngdir', iconDir,
  ]);
  return iconDir;
}

// Generates and caches the Windows resource .syso files, then copies the
// amd64 one next to the Go packages so the linker embeds it automatically.
// Windows PE VERSIONINFO and manifest identity fields require four numeric
// parts; a SemVer prerelease suffix such as -rc.1 cannot be encoded there.
function windowsVersion(version) {
  const match = /^(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$/.exec(version);
  if (match === null) {
    throw new Error(`version ${version} must start with <major>.<minor>.<patch>`);
  }
  return `${match[1]}.${match[2]}.${match[3]}.0`;
}

function prepareWinres(version, hash) {
  const iconSizes = [16, 24, 32, 48, 64, 128, 256].map(size => `dfcli_${String(size)}.png`);
  const cacheDir = path.join(repoRoot, '.cache', 'winres', hash);
  const winVersion = windowsVersion(version);
  const variants = ['cli', 'launcher'].map(variant => {
    const dir = path.join(cacheDir, variant);
    const template = readFileSync(path.join(repoRoot, 'tools', 'winres', variant, 'winres.json'), 'utf8');
    const rendered = template.replaceAll('{{VERSION}}', winVersion);
    const target = path.join(dir, 'rsrc.json');
    const syso = path.join(dir, 'rsrc_windows_amd64.syso');
    // Only reuse a cache entry when both the rendered input and its output
    // exist, so an interrupted earlier run cannot poison the cache.
    const unchanged =
      existsSync(target) && existsSync(syso) && readFileSync(target, 'utf8') === rendered;
    return { variant, dir, rendered, target, syso, unchanged };
  });
  // The per-size PNGs are only needed when a cache entry has to be generated.
  const iconDir = variants.some(entry => !entry.unchanged) ? prepareIconSources(hash) : null;
  for (const { variant, dir, rendered, target, syso, unchanged } of variants) {
    mkdirSync(dir, { recursive: true });
    // Only the launcher carries an icon; the console CLI ships without one.
    if (variant === 'launcher' && iconDir !== null) {
      for (const png of iconSizes) {
        cpSync(path.join(iconDir, png), path.join(dir, png));
      }
    }
    if (!unchanged) {
      for (const arch of ['amd64', '386', 'arm64', 'arm']) {
        rmSync(path.join(dir, `rsrc_windows_${arch}.syso`), { force: true });
      }
      rmSync(target, { force: true });
      // eslint-disable-next-line no-console
      console.log(`[build] generating Windows resources (${variant}) via ${goWinres}…`);
      // go-winres make resolves icon paths relative to --in and writes the
      // syso files named after --out into the working directory, so run it
      // from the variant directory. Render into a pending input and only
      // publish rsrc.json after generation succeeds, so a failed run cannot
      // poison the cache for later builds.
      const pending = path.join(dir, 'rsrc.pending.json');
      rmSync(pending, { force: true });
      writeFileSync(pending, rendered);
      try {
        run('go', ['run', goWinres, 'make', '--in', 'rsrc.pending.json', '--out', 'rsrc'], { cwd: dir });
        renameSync(pending, target);
      } finally {
        rmSync(pending, { force: true });
      }
    }
    cpSync(
      syso,
      path.join(repoRoot, 'apps', variant === 'cli' ? 'cli' : 'launcher', 'rsrc_windows_amd64.syso'),
    );
  }
}

// Version comes from the repository-root version.json, the single version
// source (it also feeds pkg/version and the SPA).
function readVersion() {
  return JSON.parse(readFileSync(path.join(repoRoot, 'version.json'), 'utf8')).version;
}

function main() {
  const isWindows = process.platform === 'win32';
  const exeSuffix = isWindows ? '.exe' : '';
  // `npm run build` already ran build:specgen, so the embedded build skips the
  // second generator pass; a standalone `build:cli` keeps generating.
  const skipGenerate = process.argv.includes('--skip-generate');
  // Debug builds keep DWARF/symbols and the Swagger UI bundle (`-tags dfdebug`).
  // Release builds strip symbols and omit Swagger to shrink the binary.
  const debug = process.argv.includes('--debug');

  // 1. Generated Go sources (version, ADR template, swagger assets).
  if (!skipGenerate) {
    run('go', ['generate', './pkg/...']);
  }

  // 2. Precompress the built SPA so the binary stores only gzipped assets.
  const compressed = compressWebUiAssets();
  if (!compressed.skipped) {
    // eslint-disable-next-line no-console
    console.log(`[build] precompressed ${String(compressed.compressed)} web-UI asset(s)`);
  }

  // 3. Windows resources (icon + version information + manifest).
  if (isWindows) {
    const version = readVersion();
    const hash = hashInputs([
      'apps/web-ui/public/decision-forge.png',
      'assets/windows/dfcli.ico',
      'version.json',
      'tools/make-ico/main.go',
      'tools/winres/cli/winres.json',
      'tools/winres/launcher/winres.json',
    ]);
    prepareWinres(version, hash);
  }

  // 4. The console CLI (dfcli / dfcli.exe; dfcli-debug for --debug).
  const dfcliPath = path.join(repoRoot, `${debug ? 'dfcli-debug' : 'dfcli'}${exeSuffix}`);
  rmSync(dfcliPath, { force: true });
  const buildArgs = ['build'];
  if (debug) {
    buildArgs.push('-tags', 'dfdebug');
  } else {
    buildArgs.push('-ldflags', '-s -w');
  }
  buildArgs.push('-o', dfcliPath, './apps/cli');
  run('go', buildArgs);
  if (!existsSync(dfcliPath)) {
    throw new Error(`expected the built CLI at ${dfcliPath}`);
  }

  // 5. On Windows only: the GUI-subsystem tray launcher (release only; the
  // debug binary is a standalone `dfcli-debug` for debugging the service).
  if (isWindows && !debug) {
    const launcherPath = path.join(repoRoot, 'DecisionForge.exe');
    rmSync(launcherPath, { force: true });
    run('go', ['build', '-ldflags', '-H=windowsgui -s -w', '-o', launcherPath, './apps/launcher']);
    if (!existsSync(launcherPath)) {
      throw new Error(`expected the built launcher at ${launcherPath}`);
    }
  }
}

main();
