import { mkdtempSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { ApiResponse } from './api';
import { loadState } from './runtime';
import {
  bootstrapSession,
  initProject,
  removeProjectDir,
  spawnWebServer,
  stopChild,
  waitForHealth,
  waitForReady,
} from './server-process';

export interface ServerOptions {
  /** Create and initialize a fresh throwaway project (default: false). */
  init?: boolean;
  /** Existing project directory to serve instead of creating one. */
  projectDir?: string;
  /** Extra environment for `dfcli init` and `dfcli web` (for example a key fallback). */
  env?: NodeJS.ProcessEnv;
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

/**
 * Starts a `dfcli web` process for a fresh or existing project so a spec can
 * exercise "new server, new port, same project state" without disturbing the
 * shared E2E server.
 */
export async function startServer(options: ServerOptions = {}): Promise<ScratchServer> {
  const state = loadState();
  const env = { DECISION_FORGE_USER_CONFIG_DIR: state.userConfigDir, ...options.env };
  const ownProject = options.projectDir === undefined;
  const projectDir = options.projectDir ?? mkdtempSync(path.join(os.tmpdir(), 'df-e2e-server-'));
  if (ownProject && options.init !== false) {
    try {
      initProject(state.dfcliPath, projectDir, env);
    } catch (error) {
      removeProjectDir(projectDir);
      throw error;
    }
  }

  const server = spawnWebServer(state.dfcliPath, projectDir, env);
  try {
    const ready = await waitForReady(server);
    await waitForHealth(server, ready.baseUrl);
    const cookie = options.deferBootstrap === true ? '' : await bootstrapSession(ready.baseUrl, ready.bootstrapToken);
    const api = async <T>(pathAndQuery: string, init: RequestInit = {}): Promise<ApiResponse<T>> => {
      const headers = new Headers(init.headers);
      headers.set('Cookie', cookie);
      const response = await fetch(ready.baseUrl + pathAndQuery, { ...init, headers });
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
      baseUrl: ready.baseUrl,
      port: ready.port,
      cookie,
      bootstrapToken: options.deferBootstrap === true ? ready.bootstrapToken : undefined,
      projectDir,
      ownProject,
      api,
      stop: async () => {
        await stopChild(server.child);
        if (ownProject) {
          removeProjectDir(projectDir);
        }
      },
    };
  } catch (error) {
    await stopChild(server.child);
    if (ownProject) {
      removeProjectDir(projectDir);
    }
    throw error;
  }
}
