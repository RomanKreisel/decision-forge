import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { SettingsService, SettingsServiceImpl } from './settings.service';
import { CLOCK, SystemClock } from './clock.token';
import shippedSettings from '../../assets/settings.json';

describe('SettingsService', () => {
  let service: SettingsServiceImpl;
  let httpTesting: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: CLOCK, useExisting: SystemClock },
        SettingsServiceImpl,
        { provide: SettingsService, useExisting: SettingsServiceImpl },
      ],
    });
    service = TestBed.inject(SettingsServiceImpl);
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpTesting.verify();
  });

  it('starts with an empty apiBaseUrl', () => {
    expect(service.apiBaseUrl()).toBe('');
    TestBed.flushEffects();
    httpTesting.expectOne('/assets/settings.json').flush({ apiBaseUrl: 'http://localhost' });
  });

  it('loads apiBaseUrl from /assets/settings.json', async () => {
    TestBed.flushEffects();
    const req = httpTesting.expectOne('/assets/settings.json');
    req.flush({ apiBaseUrl: 'http://localhost' });
    await vi.waitFor(() => {
      expect(service.apiBaseUrl()).toBe('http://localhost');
    });
  });

  it('exposes the settings value after loading', async () => {
    TestBed.flushEffects();
    const req = httpTesting.expectOne('/assets/settings.json');
    req.flush({ apiBaseUrl: 'http://localhost' });
    await vi.waitFor(() => {
      expect(service.settings.hasValue()).toBe(true);
    });
    expect(service.settings.value()).toEqual({ apiBaseUrl: 'http://localhost' });
  });

  it('flags an error for an invalid settings payload', async () => {
    TestBed.flushEffects();
    const req = httpTesting.expectOne('/assets/settings.json');
    req.flush({});
    await vi.waitFor(() => {
      expect(service.settings.error()).toBeTruthy();
    });
    expect(service.apiBaseUrl()).toBe('');
    expect((service.settings.error() as Error).message).toBe('errors.settings.invalid');
  });

  it('resolves a single instance across the abstract and impl tokens', () => {
    expect(TestBed.inject(SettingsService)).toBe(TestBed.inject(SettingsServiceImpl));
  });

  it('aliases the CLOCK token to the root SystemClock singleton', () => {
    expect(TestBed.inject(CLOCK)).toBe(TestBed.inject(SystemClock));
  });
});

describe('shipped settings.json', () => {
  it('matches the runtime settings contract', () => {
    expect(typeof shippedSettings.apiBaseUrl).toBe('string');
    expect(shippedSettings).not.toHaveProperty('apiBasePath');
  });

  it('targets the Angular dev server so its /api proxy keeps requests same-origin', () => {
    // Not empty: AdrService treats an empty baseUrl as "settings not loaded" and
    // never issues a request. Not the API origin: that would be cross-origin and
    // the service deliberately sends no CORS headers.
    expect(shippedSettings.apiBaseUrl).toBe('http://localhost:4200');
  });
});
