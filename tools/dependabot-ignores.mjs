// Stale-ignore guard for Dependabot major updates guarded by peer ranges.
//
// `.github/dependabot.yml` can ignore a major version whose peer dependencies
// have not caught up yet (for example TypeScript 7 while Angular still requires
// TypeScript <6.1). Dependabot never expires an `ignore` entry, so without a
// guard it would silently suppress that major forever.
//
// Rules in `.github/dependabot-ignore-guard.json` name the ignored major. The
// guard verifies that each rule still matches a major-version ignore in the
// Dependabot config and that the app's lockfile still contains at least one
// package whose peer range rejects that major. Once every peer range accepts
// the ignored major (or the dependency has already moved to it), the rule is
// stale and the check fails until both config entries are removed.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import semver from 'semver';
import { parse as parseYaml } from 'yaml';

export const DEPENDABOT_CONFIG_PATH = '.github/dependabot.yml';
export const IGNORE_MANIFEST_PATH = '.github/dependabot-ignore-guard.json';

const MAJOR_UPDATE_TYPE = 'version-update:semver-major';
// Every major-version ignore for these dependencies must be tracked by the
// manifest so a new TypeScript ignore cannot bypass the stale-ignore guard.
const GUARDED_DEPENDENCIES = new Set(['typescript']);

function normalizeDirectory(directory) {
  const withLeadingSlash = directory.startsWith('/') ? directory : `/${directory}`;
  return withLeadingSlash.length > 1 ? withLeadingSlash.replace(/\/+$/, '') : '/';
}

function ruleKey(rule) {
  return `${rule.directory}\0${rule.dependency}`;
}

function describeRule(rule) {
  return `${rule.directory} ${rule.dependency}@${String(rule.ignoredMajor)}`;
}

function readManifest(repoRoot) {
  const manifestPath = path.join(repoRoot, IGNORE_MANIFEST_PATH);
  let parsed;
  try {
    parsed = JSON.parse(readFileSync(manifestPath, 'utf8'));
  } catch (error) {
    throw new Error(`could not read ${IGNORE_MANIFEST_PATH}: ${error.message}`);
  }
  if (parsed === null || typeof parsed !== 'object' || !Array.isArray(parsed.rules)) {
    throw new Error(`${IGNORE_MANIFEST_PATH} must contain a "rules" array`);
  }
  return parsed.rules.map((rule, index) => {
    const where = `${IGNORE_MANIFEST_PATH} rules[${String(index)}]`;
    if (rule === null || typeof rule !== 'object') {
      throw new Error(`${where} must be an object`);
    }
    if (typeof rule.directory !== 'string' || rule.directory.length === 0) {
      throw new Error(`${where}.directory must be a non-empty string`);
    }
    if (typeof rule.dependency !== 'string' || rule.dependency.length === 0) {
      throw new Error(`${where}.dependency must be a non-empty string`);
    }
    if (!Number.isInteger(rule.ignoredMajor) || rule.ignoredMajor < 1) {
      throw new Error(`${where}.ignoredMajor must be a positive integer`);
    }
    if (typeof rule.reason !== 'string' || rule.reason.trim().length === 0) {
      throw new Error(`${where}.reason must explain why the ignore exists`);
    }
    return {
      directory: normalizeDirectory(rule.directory),
      dependency: rule.dependency,
      ignoredMajor: rule.ignoredMajor,
      reason: rule.reason.trim(),
    };
  });
}

function readDependabotConfig(repoRoot) {
  const configPath = path.join(repoRoot, DEPENDABOT_CONFIG_PATH);
  let parsed;
  try {
    parsed = parseYaml(readFileSync(configPath, 'utf8'));
  } catch (error) {
    throw new Error(`could not read ${DEPENDABOT_CONFIG_PATH}: ${error.message}`);
  }
  if (parsed === null || typeof parsed !== 'object' || !Array.isArray(parsed.updates)) {
    throw new Error(`${DEPENDABOT_CONFIG_PATH} must contain an "updates" array`);
  }
  return parsed;
}

function dependabotMajorIgnores(config) {
  const ignores = [];
  for (const update of config.updates) {
    if (update === null || typeof update !== 'object') {
      continue;
    }
    if (update['package-ecosystem'] !== 'npm' || typeof update.directory !== 'string') {
      continue;
    }
    const directory = normalizeDirectory(update.directory);
    for (const ignore of update.ignore ?? []) {
      if (ignore === null || typeof ignore !== 'object') {
        continue;
      }
      const dependency = ignore['dependency-name'];
      if (typeof dependency !== 'string' || dependency.length === 0) {
        continue;
      }
      const rawTypes = ignore['update-types'];
      const updateTypes = Array.isArray(rawTypes) ? rawTypes : rawTypes === undefined ? [] : [rawTypes];
      // An ignore without update-types covers every update, majors included.
      const ignoresMajors = updateTypes.length === 0 || updateTypes.includes(MAJOR_UPDATE_TYPE);
      if (!ignoresMajors) {
        continue;
      }
      ignores.push({ directory, dependency });
    }
  }
  return ignores;
}

function packageNameFromLockKey(lockKey) {
  const marker = 'node_modules/';
  const index = lockKey.lastIndexOf(marker);
  return index === -1 ? lockKey : lockKey.slice(index + marker.length);
}

function auditRule(repoRoot, rule) {
  const appRoot = path.join(repoRoot, rule.directory.replace(/^\/+/, ''));
  const lockPath = path.join(appRoot, 'package-lock.json');
  const lockLabel = path.relative(repoRoot, lockPath).split(path.sep).join('/');
  let lock;
  try {
    lock = JSON.parse(readFileSync(lockPath, 'utf8'));
  } catch (error) {
    throw new Error(`could not read ${lockLabel} for ${describeRule(rule)}: ${error.message}`);
  }
  const packages = lock.packages;
  if (packages === null || typeof packages !== 'object') {
    throw new Error(`${lockLabel} has no "packages" map`);
  }

  const current = packages[`node_modules/${rule.dependency}`];
  if (current === undefined || typeof current.version !== 'string') {
    return {
      ...rule,
      currentVersion: null,
      peers: 0,
      blockers: [],
      stale: true,
      staleReason: `${rule.dependency} is not installed in ${lockLabel}`,
    };
  }
  if (semver.valid(current.version) === null) {
    throw new Error(`${lockLabel} has invalid ${rule.dependency} version ${JSON.stringify(current.version)}`);
  }
  if (semver.major(current.version) >= rule.ignoredMajor) {
    return {
      ...rule,
      currentVersion: current.version,
      peers: 0,
      blockers: [],
      stale: true,
      staleReason: `${rule.dependency} ${current.version} is already at or past the ignored major ${String(rule.ignoredMajor)}`,
    };
  }

  const targetRange = `>=${String(rule.ignoredMajor)}.0.0 <${String(rule.ignoredMajor + 1)}.0.0`;
  const blockers = [];
  let peers = 0;
  for (const [lockKey, info] of Object.entries(packages)) {
    if (lockKey === '' || info === null || typeof info !== 'object') {
      continue;
    }
    const range = info.peerDependencies?.[rule.dependency];
    if (typeof range !== 'string') {
      continue;
    }
    const validRange = semver.validRange(range);
    if (validRange === null) {
      throw new Error(
        `${lockLabel}: ${packageNameFromLockKey(lockKey)}@${String(info.version ?? '?')} has invalid ` +
          `peerDependencies.${rule.dependency} range ${JSON.stringify(range)}`,
      );
    }
    peers += 1;
    if (!semver.intersects(validRange, targetRange)) {
      blockers.push({
        package: packageNameFromLockKey(lockKey),
        version: typeof info.version === 'string' ? info.version : '?',
        range,
      });
    }
  }

  if (peers === 0) {
    throw new Error(
      `${lockLabel}: no package declares peerDependencies.${rule.dependency}; ` +
        `cannot verify whether the ignore for ${describeRule(rule)} is stale`,
    );
  }

  return {
    ...rule,
    currentVersion: current.version,
    peers,
    blockers,
    stale: blockers.length === 0,
    staleReason:
      blockers.length === 0
        ? `every peer range in ${lockLabel} accepts ${rule.dependency} ${String(rule.ignoredMajor)}.x`
        : null,
  };
}

export function auditDependabotIgnores(repoRoot) {
  const rules = readManifest(repoRoot);
  const dependabotIgnores = dependabotMajorIgnores(readDependabotConfig(repoRoot));
  const issues = [];
  const entries = [];
  const seen = new Set();

  for (const rule of rules) {
    const key = ruleKey(rule);
    if (seen.has(key)) {
      issues.push(`${describeRule(rule)} is listed more than once in ${IGNORE_MANIFEST_PATH}.`);
      continue;
    }
    seen.add(key);

    const hasMatchingIgnore = dependabotIgnores.some(
      ignore => ignore.directory === rule.directory && ignore.dependency === rule.dependency,
    );
    if (!hasMatchingIgnore) {
      issues.push(
        `${describeRule(rule)} is tracked in ${IGNORE_MANIFEST_PATH} but has no matching ` +
          `major-version ignore in ${DEPENDABOT_CONFIG_PATH}.`,
      );
      continue;
    }
    entries.push(auditRule(repoRoot, rule));
  }

  for (const ignore of dependabotIgnores) {
    if (!GUARDED_DEPENDENCIES.has(ignore.dependency)) {
      continue;
    }
    if (!seen.has(ruleKey(ignore))) {
      issues.push(
        `${ignore.directory} ignores ${ignore.dependency} major updates in ${DEPENDABOT_CONFIG_PATH}, ` +
          `but no rule in ${IGNORE_MANIFEST_PATH} tracks when that ignore is stale.`,
      );
    }
  }

  return {
    ok: issues.length === 0 && entries.every(entry => !entry.stale),
    issues,
    entries,
  };
}
