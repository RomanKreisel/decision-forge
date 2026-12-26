import { inject, provideAppInitializer, type EnvironmentProviders } from '@angular/core';
import { provideTransloco, TranslocoService, type TranslocoLoader, type Translation } from '@jsverse/transloco';
import { firstValueFrom, of, type Observable } from 'rxjs';
import enJson from '../../assets/i18n/en.json';
import deJson from '../../assets/i18n/de.json';

export type AvailableLocale = 'en' | 'de';

export function detectLocale(): AvailableLocale {
  if (typeof navigator === 'undefined') {
    return 'en';
  }
  const primary = (navigator.languages?.[0] ?? navigator.language ?? 'en').toLowerCase().split('-')[0] ?? 'en';
  return primary === 'de' ? 'de' : 'en';
}

export class InlineTranslocoLoader implements TranslocoLoader {
  getTranslation(lang: string): Observable<Translation> {
    if (lang === 'de') {
      return of(deJson);
    }
    if (lang === 'en') {
      return of(enJson);
    }
    return of({});
  }
}

export const translocoProviders: EnvironmentProviders[] = [
  ...provideTransloco({
    config: {
      availableLangs: ['en', 'de'],
      defaultLang: detectLocale(),
      reRenderOnLangChange: true,
      missingHandler: {
        logMissingKey: true,
        useFallbackTranslation: true,
        allowEmpty: false,
      },
    },
    loader: InlineTranslocoLoader,
  }),
  provideAppInitializer(() => {
    const transloco = inject(TranslocoService);
    const lang = detectLocale();
    transloco.setActiveLang(lang);
    if (typeof document !== 'undefined') document.documentElement.lang = lang;
    return firstValueFrom(transloco.load(lang));
  }),
];
