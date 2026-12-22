import { spawnSync } from 'node:child_process';
import { existsSync, rmSync } from 'node:fs';
import { readStateOrNull, statePath } from '../helpers/runtime';

/** Stops the E2E server and removes the throwaway project (best effort). */
export default async function globalTeardown(): Promise<void> {
  const state = readStateOrNull();
  if (state === null) {
    return;
  }

  if (state.serverPid > 0) {
    if (process.platform === 'win32') {
      spawnSync('taskkill', ['/PID', String(state.serverPid), '/T', '/F'], { encoding: 'utf8' });
    } else {
      try {
        process.kill(state.serverPid, 'SIGTERM');
      } catch {
        // already gone
      }
    }
  }

  if (existsSync(state.projectDir)) {
    try {
      rmSync(state.projectDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 500 });
    } catch (error) {
      console.warn(`[e2e teardown] could not remove ${state.projectDir}: ${String(error)}`);
    }
  }

  if (state.userConfigDir && existsSync(state.userConfigDir)) {
    try {
      rmSync(state.userConfigDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 500 });
    } catch (error) {
      console.warn(`[e2e teardown] could not remove ${state.userConfigDir}: ${String(error)}`);
    }
  }

  if (existsSync(statePath)) {
    rmSync(statePath, { force: true });
  }
}
