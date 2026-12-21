import { mkdtempSync } from 'node:fs';
import type { ChildProcess } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { loadState } from './runtime';
import {
  initProject,
  removeProjectDir,
  spawnWebServer,
  waitForHealth,
  waitForReady,
} from './server-process';

/**
 * Starts an isolated `dfcli web` server on a fresh throwaway project, for
 * specs that own the whole process (startup, still-running after tab close,
 * stdin shutdown). The shared fixture server from `setup/global-setup.ts` runs
 * against the main E2E project, so lifecycle specs need their own.
 */
export interface SessionServer {
  baseUrl: string;
  uiURL: string;
  bootstrapURL: string;
  port: number;
  child: ChildProcess;
  /** Full stdout+stderr collected so far. */
  getOutput: () => string;
  /** Resolves when the process exits; rejects with the output on timeout. */
  waitForExit: (timeoutMs?: number) => Promise<void>;
  /** Fails when the process has already exited. */
  assertRunning: () => void;
  /** Writes a command line to the server's stdin (e.g. `Q` to shut down). */
  sendCommand: (line: string) => void;
  /** Terminates the process (cleanup fallback). */
  terminate: () => void;
}

export async function startSessionServer(): Promise<SessionServer> {
  const state = loadState();
  const env = { DECISION_FORGE_USER_CONFIG_DIR: state.userConfigDir };
  const projectDir = mkdtempSync(path.join(os.tmpdir(), 'df-lifecycle-'));
  initProject(state.dfcliPath, projectDir, env);
  const server = spawnWebServer(state.dfcliPath, projectDir, env);

  let ready;
  try {
    ready = await waitForReady(server);
    await waitForHealth(server, ready.baseUrl);
  } catch (error) {
    server.child.kill();
    removeProjectDir(projectDir);
    throw error;
  }

  const { child, getOutput } = server;
  let cleaned = false;
  const cleanup = (): void => {
    if (cleaned) {
      return;
    }
    cleaned = true;
    removeProjectDir(projectDir);
  };
  child.once('exit', cleanup);
  if (child.exitCode !== null) {
    cleanup();
  }

  return {
    baseUrl: ready.baseUrl,
    uiURL: ready.uiURL,
    bootstrapURL: ready.bootstrapURL,
    port: ready.port,
    child,
    getOutput,
    waitForExit: (timeoutMs = 10_000) =>
      new Promise((resolve, reject) => {
        if (child.exitCode !== null) {
          resolve();
          return;
        }
        const timer = setTimeout(() => {
          reject(new Error(`dfcli web did not exit within ${String(timeoutMs)}ms:\n${getOutput()}`));
        }, timeoutMs);
        child.once('exit', () => {
          clearTimeout(timer);
          resolve();
        });
      }),
    assertRunning: () => {
      if (child.exitCode !== null) {
        throw new Error(`dfcli web exited early with code ${String(child.exitCode)}:\n${getOutput()}`);
      }
    },
    sendCommand: (line: string) => {
      child.stdin?.write(`${line}\n`);
    },
    terminate: () => {
      if (child.exitCode === null) {
        child.kill();
      } else {
        cleanup();
      }
    },
  };
}
