import {
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
  type ApplicationConfig,
} from '@angular/core';
import { provideHttpClient, withXhr } from '@angular/common/http';
import { provideAnimationsAsync } from '@angular/platform-browser/animations/async';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { provideNativeDateAdapter } from '@angular/material/core';

import { SettingsService, SettingsServiceImpl } from './core/settings.service';
import { LogService, ConsoleLogService } from './core/log.service';
import { provideVersion } from './core/version.token';
import { AdrService, AdrServiceImpl } from './core/adr.service';
import { NetworkStatusService, NetworkStatusServiceImpl } from './core/network-status.service';
import { CLOCK, SystemClock } from './core/clock.token';
import { routes } from './app.routes';
import { translocoProviders } from './core/transloco.config';
import { UiPreferencesService } from './core/ui-preferences.service';
import { WebLifecycleService } from './core/web-lifecycle.service';
import { ApiTransportService } from './core/api-transport.service';

/**
 * Runs before the first render: authenticates (exchanging a one-time
 * `#bootstrap=` fragment for a session cookie) and only then loads the
 * persisted UI preferences. Angular runs separate app initializers
 * concurrently, so this must be one sequential initializer: a parallel
 * `GET /api/ui-state` can race the cookie exchange on a fresh `dfcli web`
 * start, answer 401, and always show the "defaults used" warning.
 */
export async function initializeApp(): Promise<void> {
  // Resolve all services before the first await; `inject()` is only valid in
  // the synchronous initialization context. The transport configures the
  // generated client before the lifecycle probe issues any request.
  inject(ApiTransportService);
  const lifecycle = inject(WebLifecycleService);
  const preferences = inject(UiPreferencesService);
  try {
    await lifecycle.init();
  } catch {
    // A failed lifecycle probe must not block the first render; the shell's
    // own network and auth state report the problem once components mount.
  }
  await preferences.init();
}

export const appConfig: ApplicationConfig = {
  providers: [
    ...translocoProviders,
    provideBrowserGlobalErrorListeners(),
    provideHttpClient(withXhr()),
    provideAnimationsAsync(),
    provideNativeDateAdapter(),
    provideRouter(routes, withComponentInputBinding()),
    provideAppInitializer(initializeApp),
    { provide: SettingsService, useExisting: SettingsServiceImpl },
    { provide: LogService, useExisting: ConsoleLogService },
    { provide: AdrService, useExisting: AdrServiceImpl },
    { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
    { provide: CLOCK, useExisting: SystemClock },
    ...provideVersion(),
  ],
};
