import { describe, expect, it, vi, beforeEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { PageHeadlineService } from './page-headline.service';

describe('PageHeadlineService', () => {
  beforeEach(() => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({});
    const service = TestBed.inject(PageHeadlineService);
    service.setHeadline('Decision Forge');
    service.registerRefresh(null);
  });

  function createService(): PageHeadlineService {
    return TestBed.inject(PageHeadlineService);
  }

  it('defaults the headline to Decision Forge', () => {
    const service = createService();
    expect(service.headline()).toBe('Decision Forge');
  });

  it('setHeadline mutates the headline signal', () => {
    const service = createService();
    service.setHeadline('ADR List');
    expect(service.headline()).toBe('ADR List');
  });

  it('registerRefresh enables refresh and refresh invokes the fn', () => {
    const service = createService();
    const fn = vi.fn();
    service.registerRefresh(fn);
    expect(service.canRefresh()).toBe(true);
    service.refresh();
    expect(fn).toHaveBeenCalledTimes(1);
  });

  it('registering null clears the refresh fn and disables refresh', () => {
    const service = createService();
    const fn = vi.fn();
    service.registerRefresh(fn);
    service.registerRefresh(null);
    expect(service.canRefresh()).toBe(false);
    service.refresh();
    expect(fn).not.toHaveBeenCalled();
  });
});
