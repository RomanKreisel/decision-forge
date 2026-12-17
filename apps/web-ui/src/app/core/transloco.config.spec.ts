import { describe, expect, it, vi, afterEach } from 'vitest';
import type { Translation } from '@jsverse/transloco';
import { detectLocale, InlineTranslocoLoader } from './transloco.config';
import enJson from '../../assets/i18n/en.json';
import deJson from '../../assets/i18n/de.json';

describe('detectLocale', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('returns de when the primary browser language is German', () => {
    vi.stubGlobal('navigator', { languages: ['de-DE', 'en'], language: 'de-DE' });
    expect(detectLocale()).toBe('de');
  });

  it('returns en when the primary browser language is English', () => {
    vi.stubGlobal('navigator', { languages: ['en-US'], language: 'en-US' });
    expect(detectLocale()).toBe('en');
  });

  it('falls back to en for an unknown primary language', () => {
    vi.stubGlobal('navigator', { languages: ['fr-FR'], language: 'fr-FR' });
    expect(detectLocale()).toBe('en');
  });

  it('returns en when navigator is unavailable', () => {
    vi.stubGlobal('navigator', undefined);
    expect(detectLocale()).toBe('en');
  });
});

describe('InlineTranslocoLoader', () => {
  it('serves the en translations for the en language', () => {
    const loader = new InlineTranslocoLoader();
    let translation: Translation | undefined;
    loader.getTranslation('en').subscribe(t => (translation = t));
    expect(translation).toEqual(enJson);
  });

  it('serves the de translations for the de language', () => {
    const loader = new InlineTranslocoLoader();
    let translation: Translation | undefined;
    loader.getTranslation('de').subscribe(t => (translation = t));
    expect(translation).toEqual(deJson);
  });

  it('returns an empty object for an unknown language', () => {
    const loader = new InlineTranslocoLoader();
    let translation: Translation | undefined;
    loader.getTranslation('fr').subscribe(t => (translation = t));
    expect(translation).toEqual({});
  });
});
