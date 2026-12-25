import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { auditDependabotIgnores } from './dependabot-ignores.mjs';

const defaultDependabot = `version: 2
updates:
  - package-ecosystem: npm
    directory: /apps/web-ui
    target-branch: main
    ignore:
      - dependency-name: typescript
        update-types:
          - "version-update:semver-major"
`;

const defaultManifest = {
  rules: [
    {
      directory: '/apps/web-ui',
      dependency: 'typescript',
      ignoredMajor: 7,
      reason: 'wait for Angular and typescript-eslint peer ranges',
    },
  ],
};

const defaultLock = {
  lockfileVersion: 3,
  packages: {
    '': { name: 'web-ui' },
    'node_modules/typescript': { version: '6.0.3' },
    'node_modules/@angular/build': {
      version: '22.3.2',
      peerDependencies: { typescript: '>=6.0 <6.1' },
    },
    'node_modules/typescript-eslint': {
      version: '8.77.0',
      peerDependencies: { typescript: '>=4.8.4 <6.1.0' },
    },
    'node_modules/angular-eslint': {
      version: '22.9.0',
      peerDependencies: { typescript: '*' },
    },
  },
};

function createRepo(t, options = {}) {
  const root = mkdtempSync(path.join(tmpdir(), 'df-dependabot-ignore-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const githubDir = path.join(root, '.github');
  mkdirSync(githubDir, { recursive: true });
  writeFileSync(
    path.join(githubDir, 'dependabot.yml'),
    options.dependabot ?? defaultDependabot,
    'utf8',
  );
  writeFileSync(
    path.join(githubDir, 'dependabot-ignore-guard.json'),
    JSON.stringify(options.manifest ?? defaultManifest, null, 2),
    'utf8',
  );
  const locks = options.locks ?? { '/apps/web-ui': defaultLock };
  for (const [directory, lock] of Object.entries(locks)) {
    const appDir = path.join(root, directory.replace(/^\/+/, ''));
    mkdirSync(appDir, { recursive: true });
    writeFileSync(path.join(appDir, 'package-lock.json'), JSON.stringify(lock), 'utf8');
  }
  return root;
}

test('passes while peer ranges still reject the ignored major', t => {
  const audit = auditDependabotIgnores(createRepo(t));
  assert.equal(audit.ok, true);
  assert.equal(audit.issues.length, 0);
  assert.equal(audit.entries.length, 1);
  const [entry] = audit.entries;
  assert.equal(entry.stale, false);
  assert.equal(entry.peers, 3);
  assert.deepEqual(
    entry.blockers.map(blocker => blocker.package),
    ['@angular/build', 'typescript-eslint'],
  );
});

test('fails once every peer range accepts the ignored major', t => {
  const lock = structuredClone(defaultLock);
  lock.packages['node_modules/@angular/build'].peerDependencies.typescript = '>=7.0 <7.2';
  lock.packages['node_modules/typescript-eslint'].peerDependencies.typescript = '^7.0.0';
  const audit = auditDependabotIgnores(createRepo(t, { locks: { '/apps/web-ui': lock } }));
  assert.equal(audit.ok, false);
  assert.equal(audit.entries[0].stale, true);
  assert.match(audit.entries[0].staleReason, /every peer range .* accepts typescript 7\.x/);
});

test('fails when the dependency has already moved to the ignored major', t => {
  const lock = structuredClone(defaultLock);
  lock.packages['node_modules/typescript'].version = '7.1.2';
  const audit = auditDependabotIgnores(createRepo(t, { locks: { '/apps/web-ui': lock } }));
  assert.equal(audit.ok, false);
  assert.equal(audit.entries[0].stale, true);
  assert.match(audit.entries[0].staleReason, /already at or past the ignored major 7/);
});

test('requires a matching Dependabot ignore for each manifest rule', t => {
  const dependabot = `version: 2
updates:
  - package-ecosystem: npm
    directory: /apps/web-ui
`;
  const audit = auditDependabotIgnores(createRepo(t, { dependabot }));
  assert.equal(audit.ok, false);
  assert.match(audit.issues[0], /no matching major-version ignore/);
});

test('requires a manifest rule for every TypeScript ignore in Dependabot config', t => {
  const dependabot = `${defaultDependabot}  - package-ecosystem: npm
    directory: /apps/e2e
    ignore:
      - dependency-name: typescript
        update-types:
          - "version-update:semver-major"
`;
  const audit = auditDependabotIgnores(createRepo(t, { dependabot }));
  assert.equal(audit.ok, false);
  assert.match(audit.issues[0], /\/apps\/e2e ignores typescript major updates/);
});

test('rejects an unparsable peer range instead of silently passing', t => {
  const lock = structuredClone(defaultLock);
  lock.packages['node_modules/@angular/build'].peerDependencies.typescript = 'not a range';
  const root = createRepo(t, { locks: { '/apps/web-ui': lock } });
  assert.throws(() => auditDependabotIgnores(root), /invalid peerDependencies\.typescript range/);
});
