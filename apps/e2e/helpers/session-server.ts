import { spawn, spawnSync } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { loadState } from './runtime';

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

function reservePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      if (address === null || typeof address === 'string') {
        server.close();
        reject(new Error('could not reserve a port'));
        return;
      }
      const { port } = address;
      server.close(() => resolve(port));
    });
  });
}

/** Returns the rest of the first line that starts with `prefix`, or null. */
function extractLine(output: string, prefix: string): string | null {
  const line = output
    .split(/\r?\n/)
    .find(candidate => candidate.startsWith(prefix));
  if (line === undefined) {
    return null;
  }
  return line.slice(prefix.length).trim();
}

async function waitForHealth(child: ChildProcess, baseUrl: string, getOutput: () => string): Promise<void> {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`dfcli web exited early with code ${String(child.exitCode)}:\n${getOutput()}`);
    }
    try {
      const response = await fetch(`${baseUrl}/api/health`);
      if (response.ok) {
        return;
      }
    } catch {
      // server not accepting connections yet
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  throw new Error(`dfcli web did not become healthy within 30s:\n${getOutput()}`);
}

export async function startSessionServer(): Promise<SessionServer> {
  const state = loadState();
  const projectDir = mkdtempSync(path.join(os.tmpdir(), 'df-lifecycle-'));
  const init = spawnSync(state.dfcliPath, ['init'], {
    cwd: projectDir,
    encoding: 'utf8',
    timeout: 60_000,
  });
  if (init.status !== 0) {
    throw new Error(`dfcli init failed (status ${String(init.status)}): ${String(init.stderr ?? '')}`);
  }

  const port = await reservePort();
  const args = ['web', '--no-browser', '-p', String(port)];

  let output = '';
  const child = spawn(state.dfcliPath, args, {
    cwd: projectDir,
    env: { ...process.env, DF_SECRET_STORE: 'memory' },
    stdio: ['pipe', 'pipe', 'pipe'],
  });
  child.stdout?.on('data', chunk => {
    output += String(chunk);
  });
  child.stderr?.on('data', chunk => {
    output += String(chunk);
  });

  const baseUrl = `http://127.0.0.1:${String(port)}`;
  await waitForHealth(child, baseUrl, () => output);

  const uiURL = extractLine(output, 'Web UI at ');
  const bootstrapURL = extractLine(output, 'Bootstrap link: ');
  if (uiURL === null || bootstrapURL === null) {
    throw new Error(`could not parse the session URLs from dfcli web output:\n${output}`);
  }

  const server: SessionServer = {
    baseUrl,
    uiURL,
    bootstrapURL,
    port,
    child,
    getOutput: () => output,
    waitForExit: (timeoutMs = 10_000) =>
      new Promise((resolve, reject) => {
        if (child.exitCode !== null) {
          resolve();
          return;
        }
        const timer = setTimeout(() => {
          reject(new Error(`dfcli web did not exit within ${String(timeoutMs)}ms:\n${output}`));
        }, timeoutMs);
        child.once('exit', () => {
          clearTimeout(timer);
          resolve();
        });
      }),
    assertRunning: () => {
      if (child.exitCode !== null) {
        throw new Error(`dfcli web exited early with code ${String(child.exitCode)}:\n${output}`);
      }
    },
    sendCommand: (line: string) => {
      child.stdin?.write(`${line}\n`);
    },
    terminate: () => {
      if (child.exitCode === null) {
        child.kill();
      }
    },
  };
  return server;
}
