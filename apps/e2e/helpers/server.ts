import { spawn, spawnSync } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import type { ApiResponse } from './api';
import { loadState, repoRoot } from './runtime';

export interface ServerOptions {
  /** Create and initialize a fresh throwaway project (default: false). */
  init?: boolean;
  /** Existing project directory to serve instead of creating one. */
  projectDir?: string;
  /**
   * Leave the one-time session bootstrap to the browser, so a test can load
   * the real `#bootstrap=` fragment. `cookie` stays empty and `api` requests
   * are unauthenticated; `bootstrapToken` carries the token.
   */
  deferBootstrap?: boolean;
}

export interface ScratchServer {
  baseUrl: string;
  port: number;
  cookie: string;
  /** One-time `#bootstrap=` token when `deferBootstrap` was set. */
  bootstrapToken?: string;
  projectDir: string;
  /** True when this helper created the project and owns its lifetime. */
  ownProject: boolean;
  /** Authenticated low-level request against this server. */
  api<T>(pathAndQuery: string, init?: RequestInit): Promise<ApiResponse<T>>;
  /** Stops the server (and removes the project when this helper created it). */
  stop(): Promise<void>;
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

function sleep(ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms));
}

async function waitForHealth(baseUrl: string, server: ChildProcess, getOutput: () => string): Promise<void> {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    if (server.exitCode !== null) {
      throw new Error(`dfcli web exited early with code ${String(server.exitCode)}:\n${getOutput()}`);
    }
    try {
      const response = await fetch(`${baseUrl}/api/health`);
      if (response.ok) {
        return;
      }
    } catch {
      // not accepting connections yet
    }
    await sleep(200);
  }
  throw new Error(`dfcli web did not become healthy within 30s:\n${getOutput()}`);
}

function extractBootstrapTokens(output: string): string[] {
  const tokens: string[] = [];
  const re = /#bootstrap=([A-Za-z0-9_-]+)/g;
  let match: RegExpExecArray | null;
  while ((match = re.exec(output)) !== null) {
    const token = match[1];
    if (token !== undefined) {
      tokens.push(token);
    }
  }
  return tokens;
}

async function waitForBootstrapToken(getOutput: () => string): Promise<string> {
  const deadline = Date.now() + 15_000;
  while (Date.now() < deadline) {
    const tokens = extractBootstrapTokens(getOutput());
    const token = tokens[0];
    if (token !== undefined) {
      return token;
    }
    await sleep(100);
  }
  throw new Error(`no bootstrap token in dfcli web output:\n${getOutput()}`);
}

async function bootstrapSession(baseUrl: string, token: string): Promise<string> {
  const response = await fetch(`${baseUrl}/api/auth/bootstrap`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token }),
  });
  if (!response.ok) {
    throw new Error(`bootstrap failed with status ${String(response.status)}`);
  }
  const setCookie = response.headers.get('set-cookie');
  if (setCookie === null) {
    throw new Error('bootstrap response missing set-cookie header');
  }
  return setCookie.split(';')[0] ?? setCookie;
}

/**
 * Starts a `dfcli web` process for a fresh or existing project so a spec can
 * exercise "new server, new port, same project state" without disturbing the
 * shared E2E server.
 */
export async function startServer(options: ServerOptions = {}): Promise<ScratchServer> {
  const state = loadState();
  const ownProject = options.projectDir === undefined;
  const projectDir = options.projectDir ?? mkdtempSync(path.join(os.tmpdir(), 'df-e2e-server-'));
  if (ownProject && options.init !== false) {
    const init = spawnSync(state.dfcliPath, ['init'], { cwd: projectDir, encoding: 'utf8', timeout: 60_000 });
    if (init.error !== undefined || init.status !== 0) {
      throw new Error(
        `dfcli init failed (status ${String(init.status)}): ${String(init.error ?? '')}\n${init.stdout ?? ''}\n${init.stderr ?? ''}`,
      );
    }
  }

  const port = await reservePort();
  const baseUrl = `http://127.0.0.1:${String(port)}`;
  let output = '';
  const server = spawn(state.dfcliPath, ['web', '--no-browser', '-p', String(port)], {
    cwd: projectDir,
    env: {
      ...process.env,
      DF_SECRET_STORE: 'memory',
      DF_FAKE_SCRIPTS: path.join(repoRoot, 'apps', 'e2e', 'fixtures', 'chat-scripts'),
    },
    stdio: ['pipe', 'pipe', 'pipe'],
  });
  server.stdout?.on('data', (chunk: Buffer) => {
    output += String(chunk);
  });
  server.stderr?.on('data', (chunk: Buffer) => {
    output += String(chunk);
  });

  try {
    await waitForHealth(baseUrl, server, () => output);
    const token = await waitForBootstrapToken(() => output);
    const cookie = options.deferBootstrap === true ? '' : await bootstrapSession(baseUrl, token);
    const api = async <T>(pathAndQuery: string, init: RequestInit = {}): Promise<ApiResponse<T>> => {
      const headers = new Headers(init.headers);
      headers.set('Cookie', cookie);
      const response = await fetch(baseUrl + pathAndQuery, { ...init, headers });
      const text = await response.text();
      let body: T;
      try {
        body = (text === '' ? undefined : (JSON.parse(text) as T)) as T;
      } catch {
        body = undefined as T;
      }
      return { status: response.status, etag: response.headers.get('etag') ?? '', body, text };
    };
    return {
      baseUrl,
      port,
      cookie,
      bootstrapToken: options.deferBootstrap === true ? token : undefined,
      projectDir,
      ownProject,
      api,
      stop: async () => {
        if (server.exitCode === null) {
          await new Promise<void>((resolve) => {
            const timer = setTimeout(() => {
              server.kill();
              resolve();
            }, 5000);
            server.once('exit', () => {
              clearTimeout(timer);
              resolve();
            });
            server.kill();
          });
        }
        if (ownProject) {
          rmSync(projectDir, { recursive: true, force: true, maxRetries: 3, retryDelay: 200 });
        }
      },
    };
  } catch (error) {
    server.kill();
    if (ownProject) {
      rmSync(projectDir, { recursive: true, force: true, maxRetries: 3, retryDelay: 200 });
    }
    throw error;
  }
}
