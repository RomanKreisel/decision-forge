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

function parseCsv(text) {
  const rows = [];
  let row = [];
  let field = '';
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const char = text[i];
    if (quoted) {
      if (char === '"') {
        if (text[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          quoted = false;
        }
      } else {
        field += char;
      }
    } else if (char === '"') {
      quoted = true;
    } else if (char === ',') {
      row.push(field);
      field = '';
    } else if (char === '\n') {
      row.push(field);
      field = '';
      if (row.length > 1 || row[0] !== '') {
        rows.push(row);
      }
      row = [];
    } else if (char !== '\r') {
      field += char;
    }
  }
  if (field !== '' || row.length > 0) {
    row.push(field);
    rows.push(row);
  }
  return rows;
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

function buildGoLicensesTool() {
  const toolPath = path.join(goToolDir, process.platform === 'win32' ? 'go-licenses.exe' : 'go-licenses');
  rmSync(goToolDir, { recursive: true, force: true });
  mkdirSync(goToolDir, { recursive: true });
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
    env: { ...process.env, GOOS: target.goos, GOARCH: target.goarch, CGO_ENABLED: '0' },
  });
  if (run.error !== undefined) {
    throw new Error(`could not run go-licenses: ${run.error.message}`);
  }
  if (run.status !== 0) {
    throw new Error(`go-licenses ${subcommand} (${target.goos}/${target.goarch}) failed:\n${run.stderr}${run.stdout}`);
  }
  return run.stdout;
}

function collectGoComponents() {
  const toolPath = buildGoLicensesTool();
  rmSync(goSaveDir, { recursive: true, force: true });
  const rowsByPkg = new Map();
  const textsByPkg = new Map();

  for (const target of goTargets) {
    const csv = runGoLicenses(toolPath, 'csv', target);
    for (const row of parseCsv(csv)) {
      const pkg = row[0];
      // Skip this repository's own packages; pkg/licenses embeds NOTICES.txt,
      // which go-licenses would otherwise classify as a license file.
      if (pkg === '' || pkg === ownModule || pkg.startsWith(`${ownModule}/`)) {
        continue;
      }
      if (!rowsByPkg.has(pkg)) {
        // go-licenses builds the source URL with filepath.Join; normalize the
        // separators so Windows and POSIX generate the same notices.
        rowsByPkg.set(pkg, { pkg, source: row[1].replaceAll('\\', '/'), license: row[2] });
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
