import { computed, InjectionToken, type Signal } from '@angular/core';
import { httpResource } from '@angular/common/http';

interface VersionData {
  version: string;
}

export const VERSION = new InjectionToken<Signal<string>>('Application version');

export function provideVersion() {
  return [
    {
      provide: VERSION,
      useFactory: () => {
        const version = httpResource<VersionData>(() => '/assets/version.json');
        return computed<string>(() => (version.hasValue() ? version.value().version : 'unknown'));
      },
    },
  ];
}