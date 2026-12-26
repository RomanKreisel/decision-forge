import { spawnSync } from 'node:child_process';
import { chmodSync } from 'node:fs';

chmodSync('.githooks/pre-commit', 0o755);
const result = spawnSync('git', ['config', 'core.hooksPath', '.githooks'], { stdio: 'inherit' });
process.exit(result.status ?? 1);
