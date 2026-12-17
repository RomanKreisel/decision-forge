import en from '../../web-ui/src/assets/i18n/en.json';
import de from '../../web-ui/src/assets/i18n/de.json';

export type Lang = 'en' | 'de';

type Translations = Record<string, unknown>;

const catalogs: Record<Lang, Translations> = { en, de };

function resolve(catalog: Translations, key: string): string {
  const parts = key.split('.');
  let node: unknown = catalog;
  for (const part of parts) {
    if (node === null || typeof node !== 'object' || !(part in (node as Record<string, unknown>))) {
      throw new Error(`missing translation key "${key}"`);
    }
    node = (node as Record<string, unknown>)[part];
  }
  if (typeof node !== 'string') {
    throw new Error(`translation key "${key}" does not resolve to a string`);
  }
  return node;
}

/**
 * Returns the translated text for a key in the given language, with
 * `{{param}}` interpolation. Specs assert through this helper so expected
 * strings always stay in sync with the SPA's translation files.
 */
export function translate(lang: Lang, key: string, params: Record<string, string | number> = {}): string {
  let text = resolve(catalogs[lang], key);
  for (const [name, value] of Object.entries(params)) {
    text = text.replaceAll(`{{${name}}}`, String(value));
  }
  return text;
}

/** English translation (the suite's default locale). */
export function t(key: string, params: Record<string, string | number> = {}): string {
  return translate('en', key, params);
}

/** German translation (used by the i18n spec). */
export function tDe(key: string, params: Record<string, string | number> = {}): string {
  return translate('de', key, params);
}
