import { readFileSync } from 'node:fs';
import path from 'node:path';

/** Runtime state written by `setup/global-setup.ts`, read by all specs. */
export interface E2eState {
  baseUrl: string;
  projectDir: string;
  /** Isolated OS user config root for the suite's personal settings. */
  userConfigDir: string;
  dfcliPath: string;
  port: number;
  serverPid: number;
  sessionCookie: string;
  bootstrapToken: string;
}

export const repoRoot = path.resolve(__dirname, '..', '..', '..');
export const buildDir = path.join(repoRoot, 'apps', 'e2e', '.build');
export const statePath = path.join(buildDir, 'e2e-state.json');

/** Returns the E2E state or null when no run is active (used by teardown). */
export function readStateOrNull(): E2eState | null {
  try {
    return JSON.parse(readFileSync(statePath, 'utf8')) as E2eState;
  } catch {
    return null;
  }
}

/**
 * Loads the E2E state for the current run. Fails with an actionable message
 * when the global setup has not run (e.g. specs executed without Playwright).
 */
export function loadState(): E2eState {
  const state = readStateOrNull();
  if (state === null) {
    throw new Error(
      `missing ${statePath} — run the suite via "npx playwright test" so the global setup builds the CLI, initializes a fresh project, and starts the server`,
    );
  }
  return state;
}

/** Reads the stable project UUID from a scratch project's config.yml. */
export function projectIdFor(projectDir: string): string {
  const config = readFileSync(path.join(projectDir, '.decision-forge', 'config.yml'), 'utf8');
  const match = /^project_id:\s*['"]?([0-9a-fA-F-]{36})['"]?\s*$/m.exec(config);
  if (match?.[1] === undefined) {
    throw new Error(`no project_id found in ${path.join(projectDir, '.decision-forge', 'config.yml')}`);
  }
  return match[1];
}

/** Returns the personal settings file path for a project in the isolated user config root. */
export function userSettingsPath(projectDir: string, name: 'ai-settings.yml' | 'ui-state.yml'): string {
  return path.join(loadState().userConfigDir, projectIdFor(projectDir), name);
}
