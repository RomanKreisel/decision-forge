import { Injectable, signal, type Signal } from '@angular/core';

export abstract class NetworkStatusService {
  abstract readonly unreachable: Signal<boolean>;
  abstract markReachable(): void;
  abstract markUnreachable(reason?: unknown): void;
}

@Injectable({ providedIn: 'root' })
export class NetworkStatusServiceImpl extends NetworkStatusService {
  private readonly _unreachable = signal(false);
  readonly unreachable: Signal<boolean> = this._unreachable.asReadonly();

  markReachable(): void {
    this._unreachable.set(false);
  }

  markUnreachable(_reason?: unknown): void {
    this._unreachable.set(true);
  }
}

export function provideNetworkStatus() {
  return [
    { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
  ];
}

const NETWORK_ERROR_MESSAGES = new Set([
  'Failed to fetch',
  'NetworkError when attempting to fetch resource.',
  'Load failed',
]);

function isNetworkErrorInstance(err: Error): boolean {
  return NETWORK_ERROR_MESSAGES.has(err.message);
}

export function isNetworkLevelError(err: unknown): boolean {
  if (!(err instanceof Error)) {
    return false;
  }
  if (isNetworkErrorInstance(err)) {
    return true;
  }
  if (err.message.startsWith('errors.')) {
    const cause = err.cause;
    if (cause instanceof Error) {
      return isNetworkErrorInstance(cause);
    }
    const { status } = (cause ?? {}) as { status?: number };
    if (status === undefined || status === 0) {
      return true;
    }
  }
  return false;
}