// Runs the Go unit-test suite with statement coverage and reports coverage
// per package, split into application/library packages and tools.
//
// Outputs:
//   .cache/coverage/go-coverage.out   raw coverage profile
//   .cache/coverage/go-coverage.html  browsable HTML report
//   .cache/coverage/go-summary.md     Markdown summary for CI logs/summaries
//
// When GITHUB_STEP_SUMMARY is set (GitHub Actions), the Markdown summary is
// appended to the workflow job summary.
import { spawnSync } from 'node:child_process';
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const COVERAGE_THRESHOLD = 75;
const goRoots = ['./apps/cli/...', './apps/launcher/...', './pkg/...', './tools/...'];
const outDir = path.join(repoRoot, '.cache', 'coverage');
const profilePath = path.join(outDir, 'go-coverage.out');
const htmlPath = path.join(outDir, 'go-coverage.html');
const summaryPath = path.join(outDir, 'go-summary.md');

mkdirSync(outDir, { recursive: true });
for (const file of [profilePath, htmlPath, summaryPath]) {
  rmSync(file, { force: true });
}

const goMod = readFileSync(path.join(repoRoot, 'go.mod'), 'utf8');
const moduleMatch = /^module\s+(\S+)/m.exec(goMod);
if (moduleMatch === null) {
  console.error('[coverage:go] could not determine the module path from go.mod');
  process.exit(1);
}
const modulePath = moduleMatch[1];

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { cwd: repoRoot, ...options });
  if (result.error !== undefined) {
    throw new Error(`could not run ${command}: ${result.error.message}`);
  }
  return result;
}

const testResult = spawnSync(
  'go',
  ['test', '-cover', '-covermode=atomic', `-coverprofile=${profilePath}`, ...goRoots],
  { cwd: repoRoot, stdio: 'inherit' },
);
if (testResult.error !== undefined) {
  console.error(`[coverage:go] could not run go test: ${testResult.error.message}`);
  process.exit(1);
}
const testsPassed = testResult.status === 0;

function displayPath(importPath) {
  const prefix = `${modulePath}/`;
  return importPath.startsWith(prefix) ? importPath.slice(prefix.length) : importPath;
}

function isToolPackage(importPath) {
  const display = displayPath(importPath);
  return display === 'tools' || display.startsWith('tools/');
}

function readPackageTests() {
  const listed = run(
    'go',
    [
      'list',
      '-f',
      '{{.ImportPath}}\t{{len .TestGoFiles}}\t{{len .XTestGoFiles}}',
      ...goRoots,
    ],
    { encoding: 'utf8' },
  );
  if (listed.status !== 0) {
    console.error(`[coverage:go] go list failed:\n${listed.stderr.trim()}`);
    return null;
  }
  const packages = new Map();
  for (const line of listed.stdout.split(/\r?\n/)) {
    if (line.trim() === '') {
      continue;
    }
    const [importPath, testFiles, externalTestFiles] = line.split('\t');
    if (importPath === undefined || importPath === '') {
      throw new Error(`unexpected go list output line: ${line}`);
    }
    packages.set(importPath, {
      hasTests: Number(testFiles ?? '0') + Number(externalTestFiles ?? '0') > 0,
    });
  }
  return packages;
}

function parseProfile() {
  if (!existsSync(profilePath)) {
    throw new Error(`coverage profile was not written: ${profilePath}`);
  }
  const stats = new Map();
  for (const raw of readFileSync(profilePath, 'utf8').split(/\r?\n/)) {
    const line = raw.trim();
    if (line === '' || line.startsWith('mode:')) {
      continue;
    }
    const match = /^(.*):(\d+\.\d+,\d+\.\d+) (\d+) (\d+)$/.exec(line);
    if (match === null) {
      throw new Error(`unexpected coverage profile line: ${line}`);
    }
    const file = match[1];
    const statements = Number(match[3]);
    const count = Number(match[4]);
    const importPath = path.posix.dirname(file);
    const entry = stats.get(importPath) ?? { covered: 0, total: 0 };
    entry.total += statements;
    if (count > 0) {
      entry.covered += statements;
    }
    stats.set(importPath, entry);
  }
  return stats;
}

function renderTable(packages, stats) {
  const rows = [];
  let coveredTotal = 0;
  let statementTotal = 0;

  for (const [importPath, meta] of packages) {
    const display = displayPath(importPath);
    const entry = stats.get(importPath);
    if (entry !== undefined && entry.total > 0) {
      const pct = ((entry.covered / entry.total) * 100).toFixed(1);
      coveredTotal += entry.covered;
      statementTotal += entry.total;
      rows.push(`| \`${display}\` | ${pct}% | ${String(entry.covered)}/${String(entry.total)} |`);
    } else {
      const note = !meta.hasTests
        ? 'no tests'
        : testsPassed
          ? 'no statements'
          : 'not measured';
      rows.push(`| \`${display}\` | — | ${note} |`);
    }
  }

  if (rows.length === 0) {
    return '_No packages found._';
  }
  if (statementTotal > 0) {
    const pct = ((coveredTotal / statementTotal) * 100).toFixed(1);
    rows.push(
      `| **Total** | **${pct}%** | **${String(coveredTotal)}/${String(statementTotal)}** |`,
    );
  }
  return [
    '| Package | Coverage | Statements |',
    '| --- | ---: | ---: |',
    ...rows,
  ].join('\n');
}

function buildSummary() {
  const listed = readPackageTests();
  const stats = parseProfile();
  const all = new Set([...(listed?.keys() ?? []), ...stats.keys()]);
  const packages = new Map();
  for (const importPath of all) {
    packages.set(
      importPath,
      listed?.get(importPath) ?? {
        hasTests: stats.has(importPath),
      },
    );
  }

  const sorted = [...packages.keys()].sort((left, right) =>
    displayPath(left).localeCompare(displayPath(right)),
  );
  const appPackages = new Map();
  const toolPackages = new Map();
  for (const importPath of sorted) {
    const target = isToolPackage(importPath) ? toolPackages : appPackages;
    target.set(importPath, packages.get(importPath));
  }

  let packageCovered = 0;
  let packageStatements = 0;
  for (const [importPath, entry] of stats) {
    if (isToolPackage(importPath) || entry.total <= 0) {
      continue;
    }
    packageCovered += entry.covered;
    packageStatements += entry.total;
  }
  const packageCoverage = {
    covered: packageCovered,
    total: packageStatements,
    pct: packageStatements === 0 ? 0 : (packageCovered / packageStatements) * 100,
  };

  const markdown = [
    '## Go package coverage',
    '',
    renderTable(appPackages, stats),
    '',
    `Statement coverage threshold: **${COVERAGE_THRESHOLD}.0%** (tools excluded).`,
    '',
    '## Go tools coverage',
    '',
    renderTable(toolPackages, stats),
    '',
  ].join('\n');

  writeFileSync(summaryPath, markdown, 'utf8');
  if (process.env.GITHUB_STEP_SUMMARY) {
    appendFileSync(process.env.GITHUB_STEP_SUMMARY, `\n${markdown}\n`, 'utf8');
  }
  process.stdout.write(`\n${markdown}\n`);
  return packageCoverage;
}

function writeHtmlReport() {
  if (!existsSync(profilePath)) {
    return;
  }
  const html = run(
    'go',
    ['tool', 'cover', `-html=${profilePath}`, `-o=${htmlPath}`],
    { encoding: 'utf8' },
  );
  if (html.status !== 0) {
    throw new Error(`go tool cover failed:\n${html.stderr.trim()}`);
  }
}

let reportError = null;
let packageCoverage = null;
try {
  if (testsPassed) {
    packageCoverage = buildSummary();
    writeHtmlReport();
    if (packageCoverage.pct < COVERAGE_THRESHOLD) {
      console.error(
        `[coverage:go] statement coverage ${packageCoverage.pct.toFixed(1)}% (${String(packageCoverage.covered)}/${String(packageCoverage.total)}) is below the required ${COVERAGE_THRESHOLD}.0% threshold (tools excluded)`,
      );
    }
  } else {
    console.error('[coverage:go] tests failed; skipping coverage summary');
  }
} catch (error) {
  reportError = error;
  if (testsPassed) {
    console.error(`[coverage:go] ${error.message}`);
  } else {
    console.error(`[coverage:go] could not build coverage report: ${error.message}`);
  }
}

if (!testsPassed) {
  process.exitCode = testResult.status ?? 1;
} else if (reportError !== null) {
  process.exitCode = 1;
} else if (packageCoverage !== null && packageCoverage.pct < COVERAGE_THRESHOLD) {
  process.exitCode = 1;
}
