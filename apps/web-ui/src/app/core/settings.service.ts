import { Injectable, computed, effect, inject, type Signal } from '@angular/core';
import { httpResource } from '@angular/common/http';
import { client } from './api/generated/client.gen';
import { WebLifecycleService } from './web-lifecycle.service';
import { HTTP_FORBIDDEN, HTTP_UNAUTHORIZED } from './http-status';

export interface Settings {
  apiBaseUrl: string;
}

export abstract class SettingsService {
  abstract readonly apiBaseUrl: Signal<string>;
  abstract readonly loaded: Signal<boolean>;
}

@Injectable({ providedIn: 'root' })
export class SettingsServiceImpl extends SettingsService {
  private readonly lifecycle = inject(WebLifecycleService);

  readonly settings = httpResource<Settings>(() => '/assets/settings.json', {
    parse: (raw: unknown) => {
      if (!isSettings(raw)) {
        throw new Error('errors.settings.invalid', { cause: { raw } });
      }
      return { apiBaseUrl: raw.apiBaseUrl };
    },
  });

  readonly apiBaseUrl = computed<string>(() =>
    this.settings.hasValue() ? this.settings.value().apiBaseUrl : '',
  );

  readonly loaded = computed(() => this.settings.hasValue());

  constructor() {
    super();
    // The generated client uses relative /api paths. Point it at the runtime
    // origin so the UI keeps working if it is ever served from another origin.
    // Session auth relies on cookies, so include credentials on API requests.
    effect(() => {
      const baseUrl = this.apiBaseUrl();
      client.setConfig({
        ...(baseUrl ? { baseUrl } : {}),
        credentials: 'include',
        fetch: async (input, init) => {
          const response = await globalThis.fetch(input, init);
          const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
          const isProtected = url.includes('/api/') && !url.includes('/api/health') && !url.includes('/api/openapi.json') && !url.includes('/api/auth/bootstrap') && !url.includes('/api/auth/session');
          if ((response.status === HTTP_UNAUTHORIZED || response.status === HTTP_FORBIDDEN) && isProtected) {
            this.lifecycle.setAuthRequired(true);
          } else if (response.ok && isProtected) {
            // A successful authenticated request means access is available.
            this.lifecycle.setAuthRequired(false);
          }
          return response;
        },
      });
    });
  }
}

function isSettings(value: unknown): value is Settings {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { apiBaseUrl?: unknown }).apiBaseUrl === 'string'
  );
}
