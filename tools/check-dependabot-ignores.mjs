// CLI wrapper for the Dependabot stale-ignore guard.
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  auditDependabotIgnores,
  DEPENDABOT_CONFIG_PATH,
  IGNORE_MANIFEST_PATH,
} from './dependabot-ignores.mjs';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

try {
  const audit = auditDependabotIgnores(repoRoot);
  for (const entry of audit.entries) {
    if (entry.stale) {
      console.error(
        `[dependabot-ignore] STALE ${entry.directory} ${entry.dependency}@${String(entry.ignoredMajor)} ` +
          `(locked ${String(entry.currentVersion ?? 'none')}): ${entry.staleReason}`,
      );
      continue;
    }
    console.log(
      `[dependabot-ignore] OK ${entry.directory} ${entry.dependency}@${String(entry.ignoredMajor)} ` +
        `(locked ${String(entry.currentVersion)}): ${String(entry.blockers.length)} of ${String(entry.peers)} ` +
        'peer ranges still reject that major',
    );
    for (const blocker of entry.blockers) {
      console.log(`  - ${blocker.package}@${blocker.version} requires ${entry.dependency} ${blocker.range}`);
    }
  }
  for (const issue of audit.issues) {
    console.error(`[dependabot-ignore] ${issue}`);
  }
  if (!audit.ok) {
    console.error(
      `[dependabot-ignore] FAIL: update ${DEPENDABOT_CONFIG_PATH} and ${IGNORE_MANIFEST_PATH} so the ` +
        'stale ignore rule is removed (or the manifest matches the config).',
    );
    process.exitCode = 1;
  } else {
    console.log(`[dependabot-ignore] PASS (${String(audit.entries.length)} tracked major ignore rule(s))`);
  }
} catch (error) {
  console.error(`[dependabot-ignore] ERROR: ${error.message}`);
  process.exitCode = 1;
}
