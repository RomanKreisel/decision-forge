import { spawn, spawnSync } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { buildDir, repoRoot, statePath, type E2eState } from '../helpers/runtime';

interface RunOptions {
  cwd?: string;
  env?: NodeJS.ProcessEnv;
}

/** Runs a real executable (no shell) with argument-array safety. */
function runExec(command: string, args: string[], options: RunOptions = {}): void {
  const result = spawnSync(command, args, {
    cwd: options.cwd ?? repoRoot,
    env: options.env ? { ...process.env, ...options.env } : process.env,
    encoding: 'utf8',
    timeout: 300_000,
  });
  if (result.error !== undefined || result.status !== 0) {
    throw new Error(
      `${command} ${args.join(' ')} failed (status ${String(result.status)}): ${String(result.error ?? '')}\n` +
        `stdout:\n${result.stdout ?? ''}\nstderr:\n${result.stderr ?? ''}`,
    );
  }
}

/** Runs a shell command string (needed for npm on Windows); caller quotes paths. */
function runShell(command: string, options: RunOptions = {}): void {
  const result = spawnSync(command, {
    cwd: options.cwd ?? repoRoot,
    env: options.env ? { ...process.env, ...options.env } : process.env,
    encoding: 'utf8',
    shell: true,
    timeout: 300_000,
  });
  if (result.error !== undefined || result.status !== 0) {
    throw new Error(
      `${command} failed (status ${String(result.status)}): ${String(result.error ?? '')}\n` +
        `stdout:\n${result.stdout ?? ''}\nstderr:\n${result.stderr ?? ''}`,
    );
  }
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
      // server not accepting connections yet
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  throw new Error(`dfcli web did not become healthy within 30s:\n${getOutput()}`);
}

function extractBootstrapTokens(output: string): string[] {
  const tokens: string[] = [];
  const re = /#bootstrap=([A-Za-z0-9_-]+)/g;
  let match: RegExpExecArray | null;
  while ((match = re.exec(output)) !== null) {
    tokens.push(match[1]);
  }
  return tokens;
}

async function waitForBootstrapToken(getOutput: () => string, timeoutMs = 10_000, afterCount = 0): Promise<string> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const tokens = extractBootstrapTokens(getOutput());
    if (tokens.length > afterCount) {
      return tokens[tokens.length - 1] ?? tokens[0];
    }
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw new Error(`expected more than ${String(afterCount)} bootstrap token(s) in output:\n${getOutput()}`);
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

export default async function globalSetup(): Promise<void> {
  mkdirSync(buildDir, { recursive: true });

  // 1. Build the artifact under test: a fresh SPA bundle, then the dfcli
  //    binary that embeds it. Never reuse the repo-root binaries — they can
  //    be stale (observed live: an old dfcli.exe served a bundle that
  //    predated the settings route).
  console.log('[e2e setup] building the web UI bundle…');
  runShell(`npm --prefix "${path.join(repoRoot, 'apps', 'web-ui')}" run build`);
  console.log('[e2e setup] building dfcli…');
  runExec('go', ['generate', './pkg/...']);
  const dfcliPath = path.join(buildDir, 'dfcli.exe');
  runExec('go', ['build', '-o', dfcliPath, './apps/cli']);
  if (!existsSync(dfcliPath)) {
    throw new Error(`expected the built CLI at ${dfcliPath}`);
  }

  // 2. Fresh throwaway project + `dfcli init`, then serve it with the
  //    volatile secret store so AI-key tests never touch the real keychain.
  const projectDir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-'));
  console.log(`[e2e setup] fresh project at ${projectDir}`);
  let server: ChildProcess | null = null;
  let output = '';
  try {
    runExec(dfcliPath, ['init'], { cwd: projectDir });

    const port = await reservePort();
    const baseUrl = `http://127.0.0.1:${String(port)}`;
    server = spawn(dfcliPath, ['web', '--no-browser', '-p', String(port)], {
      cwd: projectDir,
      env: {
        ...process.env,
        DF_SECRET_STORE: 'memory',
        // Replay the shared fixture scripts so chat E2E runs fully offline.
        DF_FAKE_SCRIPTS: path.join(repoRoot, 'apps', 'e2e', 'fixtures', 'chat-scripts'),
      },
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    server.stdout?.on('data', chunk => {
      output += String(chunk);
    });
    server.stderr?.on('data', chunk => {
      output += String(chunk);
    });
    console.log(`[e2e setup] dfcli web on ${baseUrl} (pid ${String(server.pid)})`);
    await waitForHealth(baseUrl, server, () => output);

    const initialToken = await waitForBootstrapToken(() => output);
    // Capture the count before consumption so a replacement is required; using
    // the absolute count avoids re-reading the already-consumed initial token.
    const initialTokenCount = extractBootstrapTokens(output).length;
    const sessionCookie = await bootstrapSession(baseUrl, initialToken);

    // Consuming the token causes the server to mint a replacement and print it.
    const replacementToken = await waitForBootstrapToken(() => output, 10_000, initialTokenCount);

    const state: E2eState = {
      baseUrl,
      projectDir,
      dfcliPath,
      port,
      serverPid: server.pid ?? -1,
      sessionCookie,
      bootstrapToken: replacementToken,
    };
    writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, 'utf8');
  } catch (error) {
    server?.kill();
    const { rmSync } = await import('node:fs');
    rmSync(projectDir, { recursive: true, force: true, maxRetries: 3, retryDelay: 500 });
    throw error;
  }
}
