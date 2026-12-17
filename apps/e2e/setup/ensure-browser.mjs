// Ensures the Playwright Chromium build is present without asking the network
// on every test run. `playwright install` is idempotent but still resolves the
// browser registry; the executable check skips that when the browser exists.
import { chromium } from '@playwright/test';
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';

const executable = chromium.executablePath();
if (existsSync(executable)) {
  process.exit(0);
}

console.log('[e2e] installing Chromium…');
const result = spawnSync('npx', ['playwright', 'install', 'chromium'], {
  stdio: 'inherit',
  shell: process.platform === 'win32',
});
if (result.error !== undefined || result.status !== 0) {
  console.error(`[e2e] Chromium install failed (status ${String(result.status)})`);
  process.exit(result.status ?? 1);
}
