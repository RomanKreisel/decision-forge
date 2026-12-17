import { TestBed } from '@angular/core/testing';
import { NavigationEnd, Router } from '@angular/router';
import { Subject } from 'rxjs';
import { describe, expect, it } from 'vitest';
import { ListReturnService } from './list-return.service';

describe('ListReturnService', () => {
  function setup(url: string) {
    const events = new Subject<NavigationEnd>();
    TestBed.configureTestingModule({
      providers: [{ provide: Router, useValue: { url, events: events.asObservable() } }],
    });
    const service = TestBed.inject(ListReturnService);
    return { service, events };
  }

  it('remembers the last list URL with its query and ignores ADR routes', () => {
    const { service, events } = setup('/');
    events.next(new NavigationEnd(1, '/?q=alpha&sort=title,asc', '/?q=alpha&sort=title,asc'));
    expect(service.target()).toBe('/?q=alpha&sort=title,asc');

    events.next(new NavigationEnd(2, '/adrs/abc', '/adrs/abc'));
    expect(service.target()).toBe('/?q=alpha&sort=title,asc');
  });

  it('falls back to the list root for a cold ADR deep link', () => {
    const { service } = setup('/adrs/11111111-1111-4111-8111-111111111111');
    expect(service.target()).toBe('/');
  });

  it('starts from the current list URL when the service is created late', () => {
    const { service } = setup('/?q=beta');
    expect(service.target()).toBe('/?q=beta');
  });

  it('resets the target to / when the list is opened without a query', () => {
    const { service, events } = setup('/?q=alpha');
    events.next(new NavigationEnd(1, '/', '/'));
    expect(service.target()).toBe('/');
  });
});
