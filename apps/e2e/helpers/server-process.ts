import { spawn, spawnSync } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { rmSync } from 'node:fs';
import path from 'node:path';
import { repoRoot } from './runtime';

export interface WebServerProcess {
  child: ChildProcess;
  /** Full stdout+stderr collected so far. */
  getOutput: () => string;
}

export interface ReadyInfo {
  baseUrl: string;
  uiURL: string;
  bootstrapURL: string;
  bootstrapToken: string;
  port: number;
}

/** Initializes a fresh throwaway project for a server helper. */
export function initProject(dfcliPath: string, projectDir: string, extraEnv: NodeJS.ProcessEnv = {}): void {
  const init = spawnSync(dfcliPath, ['init'], {
    cwd: projectDir,
    env: { ...process.env, ...extraEnv },
    encoding: 'utf8',
    timeout: 60_000,
  });
  if (init.error !== undefined || init.status !== 0) {
    throw new Error(
      `dfcli init failed (status ${String(init.status)}): ${String(init.error ?? '')}\n${init.stdout ?? ''}\n${init.stderr ?? ''}`,
    );
  }
}

/**
 * Starts `dfcli web --no-browser -p 0`. Port 0 lets the OS pick a free port
 * and the ready banner carries the chosen URLs, avoiding the reserve-then-bind
 * race of probing a port first.
 */
export function spawnWebServer(
  dfcliPath: string,
  cwd: string,
  extraEnv: NodeJS.ProcessEnv = {},
): WebServerProcess {
  let output = '';
  const child = spawn(dfcliPath, ['web', '--no-browser', '-p', '0'], {
    cwd,
    env: {
      ...process.env,
      DF_SECRET_STORE: 'memory',
      DF_FAKE_SCRIPTS: path.join(repoRoot, 'apps', 'e2e', 'fixtures', 'chat-scripts'),
      // Keep the suite independent of a developer's real Tavily key; specs
      // that exercise the environment fallback override this explicitly.
      TAVILY_API_KEY: '',
      ...extraEnv,
    },
    stdio: ['pipe', 'pipe', 'pipe'],
  });
  child.stdout?.on('data', (chunk: Buffer) => {
    output += String(chunk);
  });
  child.stderr?.on('data', (chunk: Buffer) => {
    output += String(chunk);
  });
  return { child, getOutput: () => output };
}

function extractLine(output: string, prefix: string): string | null {
  const line = output.split(/\r?\n/).find(candidate => candidate.startsWith(prefix));
  return line === undefined ? null : line.slice(prefix.length).trim();
}

function sleep(ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms));
}

/** Waits for the human ready banner and returns the chosen URLs and token. */
export async function waitForReady(server: WebServerProcess, timeoutMs = 30_000): Promise<ReadyInfo> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (server.child.exitCode !== null) {
      throw new Error(
        `dfcli web exited early with code ${String(server.child.exitCode)}:\n${server.getOutput()}`,
      );
    }
    const output = server.getOutput();
    const uiURL = extractLine(output, 'Web UI at ');
    const bootstrapURL = extractLine(output, 'Bootstrap link: ');
    if (uiURL !== null && bootstrapURL !== null) {
      let parsed: URL;
      try {
        parsed = new URL(uiURL);
      } catch {
        throw new Error(`invalid Web UI URL in dfcli web output: ${uiURL}\n${output}`);
      }
      const port = Number(parsed.port);
      if (!Number.isInteger(port) || port <= 0) {
        throw new Error(`missing chosen port in Web UI URL: ${uiURL}`);
      }
      const token = /#bootstrap=([A-Za-z0-9_-]+)/.exec(bootstrapURL)?.[1];
      if (token === undefined) {
        throw new Error(`missing bootstrap token in dfcli web output:\n${output}`);
      }
      return { baseUrl: parsed.origin, uiURL: parsed.origin, bootstrapURL, bootstrapToken: token, port };
    }
    await sleep(100);
  }
  throw new Error(`dfcli web did not become ready within 30s:\n${server.getOutput()}`);
}

/** Waits until the loopback API accepts requests. */
export async function waitForHealth(server: WebServerProcess, baseUrl: string, timeoutMs = 30_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (server.child.exitCode !== null) {
      throw new Error(
        `dfcli web exited early with code ${String(server.child.exitCode)}:\n${server.getOutput()}`,
      );
    }
    try {
      const response = await fetch(`${baseUrl}/api/health`);
      if (response.ok) {
        return;
      }
    } catch {
      // server not accepting connections yet
    }
    await sleep(150);
  }
  throw new Error(`dfcli web did not become healthy within 30s:\n${server.getOutput()}`);
}

/** Exchanges a bootstrap token for the session cookie header value. */
export async function bootstrapSession(baseUrl: string, token: string): Promise<string> {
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

/** Stops a spawned server, escalating to a kill after the grace period. */
export async function stopChild(child: ChildProcess, timeoutMs = 5_000): Promise<void> {
  if (child.exitCode !== null) {
    return;
  }
  await new Promise<void>((resolve) => {
    const timer = setTimeout(() => {
      child.kill();
      resolve();
    }, timeoutMs);
    child.once('exit', () => {
      clearTimeout(timer);
      resolve();
    });
    child.kill();
  });
}

/** Best-effort recursive removal of a throwaway project directory. */
export function removeProjectDir(dir: string): void {
  try {
    rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
  } catch (error) {
    console.warn(`[e2e] could not remove ${dir}: ${String(error)}`);
  }
}
