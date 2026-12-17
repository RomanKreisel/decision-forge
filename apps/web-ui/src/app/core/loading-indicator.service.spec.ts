import { describe, expect, it, beforeEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { LoadingIndicatorService } from './loading-indicator.service';
import { AdrService } from './adr.service';

function fakeRes(isLoading: ReturnType<typeof signal<boolean>>): unknown {
  return {
    isLoading,
    hasValue: () => !isLoading(),
    value: () => undefined,
    error: () => undefined,
  };
}

describe('LoadingIndicatorService', () => {
  let adrsLoading: ReturnType<typeof signal<boolean>>;

  beforeEach(() => {
    adrsLoading = signal(false);
    TestBed.configureTestingModule({
      providers: [
        { provide: AdrService, useValue: { adrs: fakeRes(adrsLoading) } as unknown as AdrService },
      ],
    });
  });

  it('is true while the ADR resource is loading', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    adrsLoading.set(true);
    expect(service.anyLoading()).toBe(true);
  });

  it('is false when all resources are resolved', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    expect(service.anyLoading()).toBe(false);
  });

  it('toggles back to true when a resource starts loading again', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    expect(service.anyLoading()).toBe(false);
    adrsLoading.set(true);
    expect(service.anyLoading()).toBe(true);
    adrsLoading.set(false);
    expect(service.anyLoading()).toBe(false);
  });

  it('tracks an additional loading signal', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    const extra = signal(false);
    const unload = service.track(extra);

    expect(service.anyLoading()).toBe(false);
    extra.set(true);
    expect(service.anyLoading()).toBe(true);
    extra.set(false);
    expect(service.anyLoading()).toBe(false);

    unload();
  });

  it('untracks a signal so later flips do not affect anyLoading', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    const extra = signal(false);
    const unload = service.track(extra);

    extra.set(true);
    expect(service.anyLoading()).toBe(true);

    unload();
    extra.set(true);
    expect(service.anyLoading()).toBe(false);
  });

  it('unloads only one tracked copy at a time', () => {
    const service = TestBed.inject(LoadingIndicatorService);
    const extra = signal(false);
    const unload1 = service.track(extra);
    const unload2 = service.track(extra);

    unload1();
    extra.set(true);
    expect(service.anyLoading()).toBe(true);
    extra.set(false);
    expect(service.anyLoading()).toBe(false);

    unload2();
    extra.set(true);
    expect(service.anyLoading()).toBe(false);
  });
});
