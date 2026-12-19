import { Injectable, effect, inject } from '@angular/core';
import { client } from './api/generated/client.gen';
import {
  isAbortError,
  isApiUrl,
  isAuthFailureStatus,
  isProtectedApiUrl,
  resolveApiUrl,
} from './api/transport';
import { NetworkStatusService } from './network-status.service';
import { SettingsService } from './settings.service';
import { WebLifecycleService } from './web-lifecycle.service';

/**
 * Single client transport for the SPA. It owns the runtime base URL,
 * credentials, auth-required reporting, reachability reporting, and the
 * low-level fetch path shared by the generated SDK and raw fetch callers
 * (streaming, multipart, blob downloads).
 */
@Injectable({ providedIn: 'root' })
export class ApiTransportService {
  private readonly settings = inject(SettingsService, { optional: true });
  private readonly networkStatus = inject(NetworkStatusService, { optional: true });
  private readonly lifecycle = inject(WebLifecycleService, { optional: true });

  private readonly clientFetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> =>
    this.fetch(input, init);

  constructor() {
    this.configureClient(this.baseUrl());
    effect(() => {
      this.configureClient(this.baseUrl());
    });
  }

  private baseUrl(): string {
    return this.settings?.apiBaseUrl() ?? '';
  }

  private configureClient(baseUrl: string): void {
    client.setConfig({
      ...(baseUrl !== '' ? { baseUrl } : {}),
      credentials: 'include',
      fetch: this.clientFetch,
    });
  }

  /** Resolves one API path against the configured origin. */
  url(path: string): string {
    return resolveApiUrl(this.baseUrl(), path);
  }

  /**
   * Raw fetch path for streaming, multipart, and blob endpoints. Generated SDK
   * calls also pass through here via the client fetch configuration.
   */
  fetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
    if (typeof input === 'string' || input instanceof URL) {
      const target = resolveApiUrl(this.baseUrl(), input.toString());
      const requestInit: RequestInit = { ...init, credentials: init?.credentials ?? 'include' };
      return this.performFetch(target, requestInit, target);
    }
    return this.performFetch(input, init, input.url);
  }

  private async performFetch(
    input: RequestInfo | URL,
    init: RequestInit | undefined,
    url: string,
  ): Promise<Response> {
    try {
      const response = await globalThis.fetch(input, init);
      this.observe(url, response);
      return response;
    } catch (error) {
      if (!isAbortError(error)) {
        this.networkStatus?.markUnreachable?.(error);
      }
      throw error;
    }
  }

  private observe(url: string, response: Response): void {
    if (isProtectedApiUrl(url)) {
      if (isAuthFailureStatus(response.status)) {
        this.lifecycle?.setAuthRequired?.(true);
      } else if (response.ok) {
        this.lifecycle?.setAuthRequired?.(false);
      }
    }
    if (isApiUrl(url)) {
      this.networkStatus?.markReachable?.();
    }
  }
}
