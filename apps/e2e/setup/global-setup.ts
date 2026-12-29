import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { buildDir, repoRoot, statePath, type E2eState } from '../helpers/runtime';
import {
  bootstrapSession,
  initProject,
  removeProjectDir,
  spawnWebServer,
  stopChild,
  waitForHealth,
  waitForReady,
  type WebServerProcess,
} from '../helpers/server-process';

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
  runExec('node', [path.join(repoRoot, 'tools', 'compress-web-ui-assets.mjs')]);
  const dfcliPath = path.join(buildDir, 'dfcli.exe');
  runExec('go', ['build', '-o', dfcliPath, './apps/cli']);
  if (!existsSync(dfcliPath)) {
    throw new Error(`expected the built CLI at ${dfcliPath}`);
  }

  // 2. Fresh throwaway project + `dfcli init`, then serve it with the
  //    volatile secret store so AI-key tests never touch the real keychain.
  const projectDir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-'));
  const userConfigDir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-userconfig-'));
  const childEnv = { DECISION_FORGE_USER_CONFIG_DIR: userConfigDir };
  console.log(`[e2e setup] fresh project at ${projectDir} (user config ${userConfigDir})`);
  let server: WebServerProcess | null = null;
  try {
    initProject(dfcliPath, projectDir, childEnv);
    server = spawnWebServer(dfcliPath, projectDir, childEnv);
    const ready = await waitForReady(server);
    console.log(`[e2e setup] dfcli web on ${ready.baseUrl} (pid ${String(server.child.pid)})`);
    await waitForHealth(server, ready.baseUrl);

    // Capture the count before consumption so a replacement is required; using
    // the absolute count avoids re-reading the already-consumed initial token.
    const initialTokenCount = extractBootstrapTokens(server.getOutput()).length;
    const sessionCookie = await bootstrapSession(ready.baseUrl, ready.bootstrapToken);

    // Consuming the token causes the server to mint a replacement and print it.
    const replacementToken = await waitForBootstrapToken(server.getOutput, 10_000, initialTokenCount);

    const state: E2eState = {
      baseUrl: ready.baseUrl,
      projectDir,
      userConfigDir,
      dfcliPath,
      port: ready.port,
      serverPid: server.child.pid ?? -1,
      sessionCookie,
      bootstrapToken: replacementToken,
    };
    writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, 'utf8');
  } catch (error) {
    if (server !== null) {
      await stopChild(server.child);
    }
    removeProjectDir(projectDir);
    removeProjectDir(userConfigDir);
    throw error;
  }
}
