// Reads the Angular/Vitest coverage summary and reports it in the console,
// in .cache/coverage/web-summary.md, and in the GitHub Actions job summary
// when GITHUB_STEP_SUMMARY is set.
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  writeFileSync,
} from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const COVERAGE_THRESHOLD = 75;
const inputPath = path.join(repoRoot, 'apps', 'web-ui', 'coverage', 'coverage-summary.json');
const outDir = path.join(repoRoot, '.cache', 'coverage');
const summaryPath = path.join(outDir, 'web-summary.md');

if (!existsSync(inputPath)) {
  console.error(`[coverage:web] coverage summary not found: ${inputPath}`);
  process.exit(1);
}

let report;
try {
  report = JSON.parse(readFileSync(inputPath, 'utf8'));
} catch (error) {
  console.error(`[coverage:web] could not parse ${inputPath}: ${error.message}`);
  process.exit(1);
}

const total = report.total;
if (total === undefined || total === null) {
  console.error(`[coverage:web] ${inputPath} has no "total" entry`);
  process.exit(1);
}

const metricLabels = [
  ['statements', 'Statements'],
  ['branches', 'Branches'],
  ['functions', 'Functions'],
  ['lines', 'Lines'],
];

const rows = [];
let statementsCovered = 0;
let statementsTotal = 0;
for (const [key, label] of metricLabels) {
  const entry = total[key];
  if (
    entry === undefined ||
    typeof entry.covered !== 'number' ||
    typeof entry.total !== 'number' ||
    !Number.isFinite(entry.covered) ||
    !Number.isFinite(entry.total)
  ) {
    console.error(`[coverage:web] malformed "${key}" metric in ${inputPath}`);
    process.exit(1);
  }
  if (key === 'statements') {
    statementsCovered = entry.covered;
    statementsTotal = entry.total;
  }
  const pct =
    entry.total === 0 ? '—' : `${((entry.covered / entry.total) * 100).toFixed(1)}%`;
  rows.push(`| ${label} | ${pct} | ${String(entry.covered)}/${String(entry.total)} |`);
}

const markdown = [
  '## Front-end coverage',
  '',
  '| Metric | Coverage | Covered / Total |',
  '| --- | ---: | ---: |',
  ...rows,
  '',
  `Statement coverage threshold: **${COVERAGE_THRESHOLD}.0%**.`,
  '',
].join('\n');

mkdirSync(outDir, { recursive: true });
writeFileSync(summaryPath, markdown, 'utf8');
if (process.env.GITHUB_STEP_SUMMARY) {
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, `\n${markdown}\n`, 'utf8');
}
process.stdout.write(`\n${markdown}\n`);

const statementsPct =
  statementsTotal === 0 ? 0 : (statementsCovered / statementsTotal) * 100;
if (statementsPct < COVERAGE_THRESHOLD) {
  console.error(
    `[coverage:web] statement coverage ${statementsPct.toFixed(1)}% (${statementsCovered}/${statementsTotal}) is below the required ${COVERAGE_THRESHOLD}.0% threshold`,
  );
  process.exit(1);
}
