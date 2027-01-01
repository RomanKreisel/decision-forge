// License compliance gate and third-party notices generator.
//
//   node tools/licenses.mjs generate   # rewrite pkg/licenses/NOTICES.txt(.gz)
//   node tools/licenses.mjs check      # fail on disallowed licenses or stale notices
//
// Shipped scope: Go packages imported by ./apps/cli and ./apps/launcher
// (bounded roots, never ./...), the production tree of apps/web-ui, and the
// embedded Swagger UI assets.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { gunzipSync, gzipSync } from 'node:zlib';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const webUiRoot = path.join(repoRoot, 'apps', 'web-ui');
const lockPath = path.join(webUiRoot, 'package-lock.json');
const swaggerDir = path.join(repoRoot, 'node_modules', 'swagger-ui-dist');
const noticesPath = path.join(repoRoot, 'pkg', 'licenses', 'NOTICES.txt');
const noticesGzPath = `${noticesPath}.gz`;
const goSaveDir = path.join(repoRoot, '.cache', 'licenses', 'go');
const goToolDir = path.join(repoRoot, '.cache', 'licenses', 'bin');
const goReportTemplate = path.join(goToolDir, 'report.tmpl');
// go-licenses resolves license URLs by fetching module metadata from the
// network (for golang.org, gopkg.in, etc.). Block that lookup so the gate is
// offline and deterministic; source URLs are built from local module data.
const blockedProxyEnv = {
  HTTP_PROXY: 'http://127.0.0.1:1',
  http_proxy: 'http://127.0.0.1:1',
  HTTPS_PROXY: 'http://127.0.0.1:1',
  https_proxy: 'http://127.0.0.1:1',
  NO_PROXY: '',
  no_proxy: '',
};
const goRoots = ['./apps/cli/...', './apps/launcher/...'];
// Notices must match on every host OS: scan the same targets the releases build.
const goTargets = [
  { goos: 'windows', goarch: 'amd64' },
  { goos: 'linux', goarch: 'amd64' },
  { goos: 'darwin', goarch: 'amd64' },
  { goos: 'darwin', goarch: 'arm64' },
];
const ownModule = 'github.com/romankreisel/decision-forge';
const policy = JSON.parse(readFileSync(path.join(repoRoot, 'tools', 'license-policy.json'), 'utf8'));
const allowed = new Set(policy.allowedLicenses.map(value => value.toLowerCase()));

function normalizeLicense(expression) {
  return String(expression)
    .replace(/\s+/g, ' ')
    .replace(/\(\s+/g, '(')
    .replace(/\s+\)/g, ')')
    .trim();
}

// Evaluates an SPDX license expression against the allowlist. An OR passes
// when one branch is allowed, an AND only when every branch is allowed.
function isAllowedLicense(expression) {
  const tokens = String(expression)
    .match(/\(|\)|[^\s()]+/g);
  if (tokens === null) {
    return false;
  }
  let index = 0;
  const peek = () => tokens[index];
  const next = () => tokens[index++];
  function parseOr() {
    let result = parseAnd();
    while (peek() === 'OR') {
      next();
      const right = parseAnd();
      result = result || right;
    }
    return result;
  }
  function parseAnd() {
    let result = parseAtom();
    while (peek() === 'AND') {
      next();
      const right = parseAtom();
      result = result && right;
    }
    return result;
  }
  function parseAtom() {
    const token = next();
    if (token === '(') {
      const value = parseOr();
      if (next() !== ')') {
        return false;
      }
      return value;
    }
    if (token === undefined || token === ')') {
      return false;
    }
    return allowed.has(token.toLowerCase());
  }
  const result = parseOr();
  return result && index === tokens.length;
}

function parseReport(text) {
  return text
    .split(/\r?\n/)
    .filter(line => line !== '')
    .map(line => {
      const parts = line.split('\t');
      if (parts.length < 4) {
        throw new Error(`unexpected go-licenses report line: ${line}`);
      }
      return {
        name: parts[0],
        version: parts[1],
        license: parts[2],
        licensePath: parts.slice(3).join('\t'),
      };
    });
}

function readText(filePath) {
  return readFileSync(filePath, 'utf8').replace(/\r\n/g, '\n').trim();
}

function licenseFilesIn(dir) {
  const pattern = /^(licen[cs]e|copying|unlicense|notice)(\.[^/]*)?$/i;
  return readdirSync(dir)
    .filter(name => {
      if (!pattern.test(name)) {
        return false;
      }
      return statSync(path.join(dir, name)).isFile();
    })
    .sort();
}

function downloadGoModules() {
  const result = spawnSync('go', ['mod', 'download'], { cwd: repoRoot, encoding: 'utf8' });
  if (result.error !== undefined) {
    throw new Error(`could not run go mod download: ${result.error.message}`);
  }
  if (result.status !== 0) {
    throw new Error(`go mod download failed:\n${result.stderr}${result.stdout}`);
  }
}

function buildGoLicensesTool() {
  const toolPath = path.join(goToolDir, process.platform === 'win32' ? 'go-licenses.exe' : 'go-licenses');
  rmSync(goToolDir, { recursive: true, force: true });
  mkdirSync(goToolDir, { recursive: true });
  writeFileSync(
    goReportTemplate,
    '{{range .}}{{.Name}}\t{{.Version}}\t{{.LicenseName}}\t{{.LicensePath}}\n{{end}}',
    'utf8',
  );
  const result = spawnSync('go', ['build', '-o', toolPath, 'github.com/google/go-licenses'], {
    cwd: repoRoot,
    encoding: 'utf8',
  });
  if (result.error !== undefined) {
    throw new Error(`could not build go-licenses: ${result.error.message}`);
  }
  if (result.status !== 0) {
    throw new Error(`go build go-licenses failed:\n${result.stderr}${result.stdout}`);
  }
  return toolPath;
}

function runGoLicenses(toolPath, subcommand, target, extraArgs = []) {
  // GOOS/GOARCH must be set on the host-built binary, not on `go run` (which
  // would try to execute the cross-compiled tool).
  const run = spawnSync(toolPath, [subcommand, ...goRoots, ...extraArgs], {
    cwd: repoRoot,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
    env: {
      ...process.env,
      ...blockedProxyEnv,
      GOOS: target.goos,
      GOARCH: target.goarch,
      CGO_ENABLED: '0',
    },
  });
  if (run.error !== undefined) {
    throw new Error(`could not run go-licenses: ${run.error.message}`);
  }
  if (run.status !== 0) {
    throw new Error(`go-licenses ${subcommand} (${target.goos}/${target.goarch}) failed:\n${run.stderr}${run.stdout}`);
  }
  return run.stdout;
}

function removeMajorVersionSuffix(relativePath) {
  const parts = relativePath.split('/');
  const last = parts[parts.length - 1] ?? '';
  const major = last.startsWith('v') ? Number(last.slice(1)) : 0;
  if (Number.isInteger(major) && major > 1) {
    parts.pop();
    return parts.join('/');
  }
  return relativePath;
}

function pseudoVersionHash(version) {
  const match = /-\d{14}-([0-9a-f]{12})$/.exec(version);
  return match === null ? '' : match[1];
}

function goLicensesSourceURL(modulePath, version, licenseFile) {
  const github = /^github\.com\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)(?:\.git)?(?:\/(.*))?$/.exec(modulePath);
  if (github !== null) {
    const relativeModulePath = github[3] ?? '';
    const moduleDir = removeMajorVersionSuffix(relativeModulePath);
    const pseudo = pseudoVersionHash(version);
    const commit = pseudo !== ''
      ? pseudo
      : (moduleDir === '' ? version : `${moduleDir}/${version}`);
    const file = path.posix.join(moduleDir, licenseFile);
    return `https://github.com/${github[1]}/${github[2]}/blob/${commit}/${file}`;
  }
  const goX = /^golang\.org\/x\/([A-Za-z0-9_.-]+)(?:\/(.*))?$/.exec(modulePath);
  if (goX !== null) {
    const relativeModulePath = goX[2] ?? '';
    const moduleDir = removeMajorVersionSuffix(relativeModulePath);
    const pseudo = pseudoVersionHash(version);
    const commit = pseudo !== '' ? pseudo.slice(0, 8) : version;
    const file = path.posix.join(moduleDir, licenseFile);
    return `https://cs.opensource.google/go/x/${goX[1]}/+/${commit}:${file}`;
  }
  if (modulePath === 'gopkg.in/yaml.v3') {
    const pseudo = pseudoVersionHash(version);
    const commit = pseudo !== '' ? pseudo : version;
    return `https://github.com/go-yaml/yaml/blob/${commit}/${licenseFile}`;
  }
  return version === '' || version === 'Unknown'
    ? `https://pkg.go.dev/${modulePath}`
    : `https://pkg.go.dev/${modulePath}@${version}`;
}

function loadGoModules() {
  const result = spawnSync(
    'go',
    [
      'list',
      '-m',
      '-f',
      '{{if .Replace}}{{.Replace.Path}}\t{{.Replace.Version}}\t{{.Replace.Dir}}{{else}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}',
      'all',
    ],
    { cwd: repoRoot, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 },
  );
  if (result.error !== undefined) {
    throw new Error(`could not run go list -m: ${result.error.message}`);
  }
  if (result.status !== 0) {
    throw new Error(`go list -m failed:\n${result.stderr}${result.stdout}`);
  }
  return result.stdout
    .split(/\r?\n/)
    .filter(line => line !== '')
    .map(line => {
      const [modulePath, version, dir] = line.split('\t');
      return { modulePath, version, dir };
    })
    .filter(module => module.dir !== '')
    .sort((left, right) => right.dir.length - left.dir.length);
}

function normalizePathForCompare(filePath) {
  const resolved = path.resolve(filePath);
  return process.platform === 'win32' ? resolved.toLowerCase() : resolved;
}

function goModuleForLicense(licensePath, modules) {
  const normalizedLicense = normalizePathForCompare(licensePath);
  for (const module of modules) {
    const normalizedDir = normalizePathForCompare(module.dir);
    if (
      normalizedLicense === normalizedDir ||
      normalizedLicense.startsWith(`${normalizedDir}${path.sep}`)
    ) {
      const relative = path.relative(module.dir, licensePath).split(path.sep).join('/');
      return { modulePath: module.modulePath, licenseFile: relative };
    }
  }
  throw new Error(`could not map license path to a Go module: ${licensePath}`);
}

function collectGoComponents() {
  downloadGoModules();
  const toolPath = buildGoLicensesTool();
  const modules = loadGoModules();
  rmSync(goSaveDir, { recursive: true, force: true });
  const rowsByPkg = new Map();
  const textsByPkg = new Map();
  const moduleByLicense = new Map();

  for (const target of goTargets) {
    const report = runGoLicenses(toolPath, 'report', target, ['--template', goReportTemplate]);
    for (const row of parseReport(report)) {
      const pkg = row.name;
      // Skip this repository's own packages; pkg/licenses embeds NOTICES.txt,
      // which go-licenses would otherwise classify as a license file.
      if (pkg === '' || pkg === ownModule || pkg.startsWith(`${ownModule}/`)) {
        continue;
      }
      if (!rowsByPkg.has(pkg)) {
        const resolved =
          moduleByLicense.get(row.licensePath) ??
          goModuleForLicense(row.licensePath, modules);
        moduleByLicense.set(row.licensePath, resolved);
        rowsByPkg.set(pkg, {
          pkg,
          source: goLicensesSourceURL(
            resolved.modulePath,
            row.version === 'Unknown' ? '' : row.version,
            resolved.licenseFile,
          ),
          license: row.license,
        });
      }
    }

    const saveDir = path.join(goSaveDir, `${target.goos}-${target.goarch}`);
    rmSync(saveDir, { recursive: true, force: true });
    runGoLicenses(toolPath, 'save', target, ['--save_path', saveDir]);
  }

  for (const pkg of rowsByPkg.keys()) {
    const texts = new Set();
    for (const target of goTargets) {
      const dir = path.join(goSaveDir, `${target.goos}-${target.goarch}`, ...pkg.split('/'));
      if (existsSync(dir)) {
        for (const name of licenseFilesIn(dir)) {
          texts.add(readText(path.join(dir, name)));
        }
      }
    }
    textsByPkg.set(pkg, [...texts].sort());
  }

  return [...rowsByPkg.values()].map(row => ({
    group: 'Go packages',
    name: row.pkg,
    version: '',
    license: row.license,
    source: row.source,
    text: textsByPkg.get(row.pkg).join('\n\n'),
  }));
}

function collectNpmComponents() {
  const lock = JSON.parse(readFileSync(lockPath, 'utf8'));
  const seen = new Set();
  const components = [];
  for (const [key, entry] of Object.entries(lock.packages ?? {})) {
    if (key === '' || entry.dev === true || entry.link === true) {
      continue;
    }
    const marker = 'node_modules/';
    const name = key.slice(key.lastIndexOf(marker) + marker.length);
    const version = entry.version ?? '';
    const id = `${name}@${version}`;
    if (seen.has(id)) {
      continue;
    }
    seen.add(id);
    const dir = path.join(webUiRoot, ...key.split('/'));
    if (!existsSync(dir)) {
      throw new Error(`missing installed package ${key}; run npm --prefix apps/web-ui ci`);
    }
    const text = licenseFilesIn(dir).map(file => readText(path.join(dir, file))).join('\n\n');
    let source = '';
    const manifestPath = path.join(dir, 'package.json');
    if (existsSync(manifestPath)) {
      const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'));
      const repository = manifest.repository;
      source = typeof repository === 'string' ? repository : (repository?.url ?? '');
    }
    components.push({
      group: 'Web UI packages',
      name,
      version,
      license: typeof entry.license === 'string' ? entry.license : JSON.stringify(entry.license),
      source,
      text,
    });
  }
  return components;
}

function collectSwaggerComponents() {
  if (!existsSync(swaggerDir)) {
    throw new Error('missing node_modules/swagger-ui-dist; run npm ci first');
  }
  const manifest = JSON.parse(readFileSync(path.join(swaggerDir, 'package.json'), 'utf8'));
  const files = ['LICENSE', 'NOTICE', 'swagger-ui-bundle.js.LICENSE.txt'];
  const text = files.map(file => readText(path.join(swaggerDir, file))).join('\n\n');
  return [
    {
      group: 'Embedded web assets',
      name: 'swagger-ui-dist',
      version: manifest.version ?? '',
      license: manifest.license ?? '',
      source: 'https://github.com/swagger-api/swagger-ui',
      text,
    },
  ];
}

function collectOwnComponent() {
  return {
    group: 'DecisionForge',
    name: 'DecisionForge',
    version: '',
    license: 'MIT',
    source: 'https://github.com/romankreisel/decision-forge',
    text: readText(path.join(repoRoot, 'LICENSE.txt')),
  };
}

function buildNotices() {
  const groups = [
    collectOwnComponent(),
    ...collectGoComponents(),
    ...collectNpmComponents(),
    ...collectSwaggerComponents(),
  ];
  const byGroup = new Map();
  for (const component of groups) {
    if (!byGroup.has(component.group)) {
      byGroup.set(component.group, []);
    }
    byGroup.get(component.group).push(component);
  }
  const lines = [];
  lines.push('DecisionForge third-party notices');
  lines.push('=================================');
  lines.push('');
  lines.push('DecisionForge is distributed under the MIT license. The components');
  lines.push('listed below remain under their own licenses.');
  lines.push('');
  const seenTexts = new Map();
  const order = ['DecisionForge', 'Go packages', 'Web UI packages', 'Embedded web assets'];
  for (const title of order) {
    const components = byGroup.get(title);
    if (components === undefined || components.length === 0) {
      continue;
    }
    components.sort((left, right) => {
      const leftKey = `${left.name}\u0000${left.version}`;
      const rightKey = `${right.name}\u0000${right.version}`;
      return leftKey < rightKey ? -1 : leftKey > rightKey ? 1 : 0;
    });
    lines.push(`## ${title}`);
    lines.push('');
    for (const component of components) {
      const label = component.version === '' ? component.name : `${component.name} ${component.version}`;
      lines.push(`### ${label}`);
      lines.push(`License: ${component.license}`);
      if (component.source !== '') {
        lines.push(`Source: ${component.source}`);
      }
      lines.push('');
      if (component.text === '') {
        lines.push('No license file is shipped in this package; the license is declared in its package metadata.');
        lines.push('');
      } else {
        const first = seenTexts.get(component.text);
        if (first !== undefined) {
          lines.push(`License text: see ${first}.`);
          lines.push('');
        } else {
          seenTexts.set(component.text, label);
          lines.push(component.text);
          lines.push('');
        }
      }
    }
  }
  return `${lines.join('\n').replace(/\n+$/, '')}\n`;
}

function findDisallowed(components) {
  return components.filter(component => !isAllowedLicense(component.license));
}

function formatDisallowed(component) {
  return `${component.name}${component.version === '' ? '' : ` ${component.version}`} (${component.license})`;
}

function main() {
  const mode = process.argv[2];
  if (mode !== 'generate' && mode !== 'check') {
    console.error('usage: node tools/licenses.mjs generate|check');
    process.exit(2);
  }

  const components = [
    ...collectGoComponents(),
    ...collectNpmComponents(),
    ...collectSwaggerComponents(),
  ];
  const disallowed = findDisallowed(components);
  if (disallowed.length > 0) {
    console.error('[licenses] disallowed or unknown licenses:');
    for (const component of disallowed) {
      console.error(`  - ${formatDisallowed(component)}`);
    }
    console.error(`[licenses] allowed licenses: ${policy.allowedLicenses.join(', ')} (see tools/license-policy.json)`);
    process.exit(1);
  }

  const notices = buildNotices();
  if (mode === 'generate') {
    mkdirSync(path.dirname(noticesPath), { recursive: true });
    writeFileSync(noticesPath, notices, 'utf8');
    // The binary embeds only the compressed copy; keep the header platform
    // independent so regenerating on another OS does not rewrite the file.
    const gz = gzipSync(Buffer.from(notices, 'utf8'), { level: 9 });
    gz[4] = 0;
    gz[5] = 0;
    gz[6] = 0;
    gz[7] = 0;
    gz[9] = 255;
    writeFileSync(noticesGzPath, gz);
    console.log(`[licenses] wrote ${path.relative(repoRoot, noticesPath)} and .gz (${components.length} third-party components)`);
    return;
  }

  let current = '';
  try {
    current = readFileSync(noticesPath, 'utf8');
  } catch {
    current = '';
  }
  if (current !== notices) {
    console.error('[licenses] pkg/licenses/NOTICES.txt is out of date; run `npm run licenses:generate`');
    const currentLines = current.split('\n');
    const expectedLines = notices.split('\n');
    let line = 0;
    while (line < currentLines.length && line < expectedLines.length && currentLines[line] === expectedLines[line]) {
      line++;
    }
    console.error(`[licenses] first difference at line ${line + 1}:`);
    console.error(`  committed: ${JSON.stringify(currentLines[line] ?? '<missing>')}`);
    console.error(`  generated: ${JSON.stringify(expectedLines[line] ?? '<missing>')}`);
    process.exit(1);
  }
  let compressedText = '';
  try {
    compressedText = gunzipSync(readFileSync(noticesGzPath)).toString('utf8');
  } catch {
    compressedText = '';
  }
  if (compressedText !== notices) {
    console.error('[licenses] pkg/licenses/NOTICES.txt.gz is missing or out of date; run `npm run licenses:generate`');
    process.exit(1);
  }
  console.log(`[licenses] ok (${components.length} third-party components allowed, notices current)`);
}

try {
  main();
} catch (error) {
  console.error(`[licenses] ${error instanceof Error ? error.message : String(error)}`);
  process.exit(1);
}
