import { spawn } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { createInterface } from 'node:readline';
import { loadState } from './runtime';

/** One decoded stdout event. `t` is the event type; the rest is event-specific. */
export interface JsonlEvent {
  t: string;
  [key: string]: unknown;
}

export interface JsonlSession {
  child: ChildProcess;
  /** Every complete stdout line, in arrival order. */
  lines: string[];
  /** Resolves with the next not-yet-consumed event of the given type. */
  waitForEvent: (type: string, timeoutMs?: number) => Promise<JsonlEvent>;
  /** Writes one command object as a JSON line. */
  send: (command: Record<string, unknown>) => void;
  /** Resolves with the exit code when the process exits. */
  waitForExit: (timeoutMs?: number) => Promise<number | null>;
  /** Terminates the process (cleanup fallback). */
  terminate: () => void;
}

/**
 * Starts `dfcli web --stdio=jsonl --no-browser -p 0` against a project
 * directory and decodes its stdout as JSONL. A non-JSON stdout line is recorded
 * as an error and fails the next `waitForEvent`, because the protocol contract
 * is that stdout carries only events.
 */
export function startJsonlSession(cwd: string): JsonlSession {
  const state = loadState();
  const child = spawn(state.dfcliPath, ['web', '--stdio=jsonl', '--no-browser', '-p', '0'], {
    cwd,
    env: {
      ...process.env,
      DF_SECRET_STORE: 'memory',
      DECISION_FORGE_USER_CONFIG_DIR: state.userConfigDir,
    },
    stdio: ['pipe', 'pipe', 'pipe'],
  });

  const lines: string[] = [];
  const events: JsonlEvent[] = [];
  const consumed = new Map<string, number>();
  const waiters = new Set<() => void>();
  let parseError: string | null = null;
  let stderr = '';

  child.stderr?.on('data', (chunk: Buffer) => {
    stderr += String(chunk);
  });

  const reader = createInterface({ input: child.stdout! });
  reader.on('line', (line: string) => {
    lines.push(line);
    try {
      const parsed = JSON.parse(line) as unknown;
      if (typeof parsed !== 'object' || parsed === null || typeof (parsed as { t?: unknown }).t !== 'string') {
        parseError ??= `stdout line is not a protocol event: ${line}`;
      } else {
        events.push(parsed as JsonlEvent);
      }
    } catch (error: unknown) {
      parseError ??= `stdout line is not JSON: ${line} (${String(error)})`;
    }
    for (const notify of waiters) {
      notify();
    }
  });

  const findNext = (type: string): JsonlEvent | null => {
    const seen = consumed.get(type) ?? 0;
    const matches = events.filter(event => event.t === type);
    if (matches.length <= seen) {
      return null;
    }
    consumed.set(type, seen + 1);
    return matches[seen] ?? null;
  };

  return {
    child,
    lines,
    waitForEvent: (type: string, timeoutMs = 10_000) =>
      new Promise<JsonlEvent>((resolve, reject) => {
        const deadline = Date.now() + timeoutMs;
        const check = (): void => {
          if (parseError !== null) {
            waiters.delete(check);
            reject(new Error(`${parseError}\nstderr:\n${stderr}`));
            return;
          }
          const event = findNext(type);
          if (event !== null) {
            waiters.delete(check);
            resolve(event);
            return;
          }
          if (Date.now() >= deadline) {
            waiters.delete(check);
            reject(
              new Error(
                `no "${type}" event within ${String(timeoutMs)}ms\nstdout:\n${lines.join('\n')}\nstderr:\n${stderr}`,
              ),
            );
            return;
          }
          setTimeout(check, 25);
        };
        waiters.add(check);
        check();
      }),
    send: (command: Record<string, unknown>) => {
      child.stdin?.write(`${JSON.stringify(command)}\n`);
    },
    waitForExit: (timeoutMs = 10_000) =>
      new Promise<number | null>((resolve, reject) => {
        if (child.exitCode !== null) {
          resolve(child.exitCode);
          return;
        }
        const timer = setTimeout(() => {
          reject(new Error(`dfcli web did not exit within ${String(timeoutMs)}ms\nstderr:\n${stderr}`));
        }, timeoutMs);
        child.once('exit', code => {
          clearTimeout(timer);
          resolve(code);
        });
      }),
    terminate: () => {
      if (child.exitCode === null) {
        child.kill();
      }
    },
  };
}
