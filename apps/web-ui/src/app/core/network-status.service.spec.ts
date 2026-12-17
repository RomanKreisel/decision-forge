import { describe, expect, it, beforeEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { NetworkStatusService, NetworkStatusServiceImpl, isNetworkLevelError } from './network-status.service';

describe('NetworkStatusServiceImpl', () => {
  let service: NetworkStatusServiceImpl;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [{ provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl }],
    });
    service = TestBed.inject(NetworkStatusServiceImpl);
  });

  it('starts reachable', () => {
    expect(service.unreachable()).toBe(false);
  });

  it('markUnreachable flips the signal to true', () => {
    service.markUnreachable();
    expect(service.unreachable()).toBe(true);
  });

  it('markReachable flips the signal back to false', () => {
    service.markUnreachable();
    service.markReachable();
    expect(service.unreachable()).toBe(false);
  });

  it('resolves a single instance across the abstract and impl tokens', () => {
    expect(TestBed.inject(NetworkStatusService)).toBe(TestBed.inject(NetworkStatusServiceImpl));
  });
});

describe('isNetworkLevelError', () => {
  it('detects a Chrome fetch rejection', () => {
    expect(isNetworkLevelError(new TypeError('Failed to fetch'))).toBe(true);
  });

  it('detects a Firefox fetch rejection', () => {
    expect(isNetworkLevelError(new TypeError('NetworkError when attempting to fetch resource.'))).toBe(true);
  });

  it('detects a Safari fetch rejection', () => {
    expect(isNetworkLevelError(new TypeError('Load failed'))).toBe(true);
  });

  it('detects an app error with no HTTP status (status undefined)', () => {
    expect(isNetworkLevelError(new Error('errors.adr.loadDetailFailed', { cause: { orgUuid: 'org-1' } }))).toBe(true);
  });

  it('detects an app error carrying an opaque response (status 0)', () => {
    expect(isNetworkLevelError(new Error('errors.org.loadFailed', { cause: { status: 0 } }))).toBe(true);
  });

  it('detects an app error whose cause is the underlying fetch rejection', () => {
    expect(
      isNetworkLevelError(new Error('errors.org.loadFailed', { cause: new TypeError('Load failed') })),
    ).toBe(true);
  });

  it('does not treat an HTTP error (e.g. 404) as network-level', () => {
    expect(isNetworkLevelError(new Error('errors.org.loadFailed', { cause: { status: 404 } }))).toBe(false);
  });

  it('does not treat an unrelated error as network-level', () => {
    expect(isNetworkLevelError(new Error('boom'))).toBe(false);
  });

  it('returns false for non-Error values', () => {
    expect(isNetworkLevelError('Failed to fetch')).toBe(false);
    expect(isNetworkLevelError(null)).toBe(false);
    expect(isNetworkLevelError(undefined)).toBe(false);
  });
});
