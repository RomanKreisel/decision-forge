import { spawnSync } from 'node:child_process';
import { loadState } from './runtime';

export interface DfcliOptions {
  /** Working directory; defaults to the shared E2E project. */
  cwd?: string;
  /** Extra environment variables merged over the current process env. */
  env?: NodeJS.ProcessEnv;
}

export interface DfcliResult {
  status: number;
  stdout: string;
  stderr: string;
}

/** Runs the E2E-built dfcli binary and captures stdout/stderr/exit code. */
export function dfcli(args: string[], options: DfcliOptions = {}): DfcliResult {
  const state = loadState();
  const result = spawnSync(state.dfcliPath, args, {
    cwd: options.cwd ?? state.projectDir,
    env: {
      ...process.env,
      DECISION_FORGE_USER_CONFIG_DIR: state.userConfigDir,
      ...options.env,
    },
    encoding: 'utf8',
    timeout: 60_000,
  });
  if (result.error !== undefined) {
    throw new Error(`dfcli ${args.join(' ')} could not be executed: ${String(result.error)}`);
  }
  return {
    status: result.status ?? -1,
    stdout: result.stdout ?? '',
    stderr: result.stderr ?? '',
  };
}

/** Runs dfcli and fails the test unless it exits 0. */
export function dfcliOk(args: string[], options: DfcliOptions = {}): DfcliResult {
  const result = dfcli(args, options);
  if (result.status !== 0) {
    throw new Error(
      `dfcli ${args.join(' ')} exited ${String(result.status)}\nstdout:\n${result.stdout}\nstderr:\n${result.stderr}`,
    );
  }
  return result;
}
