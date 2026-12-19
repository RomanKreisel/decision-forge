import { Injectable, computed, type Signal } from '@angular/core';
import { httpResource } from '@angular/common/http';

export interface Settings {
  apiBaseUrl: string;
}

export abstract class SettingsService {
  abstract readonly apiBaseUrl: Signal<string>;
  abstract readonly loaded: Signal<boolean>;
}

@Injectable({ providedIn: 'root' })
export class SettingsServiceImpl extends SettingsService {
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
}

function isSettings(value: unknown): value is Settings {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { apiBaseUrl?: unknown }).apiBaseUrl === 'string'
  );
}
