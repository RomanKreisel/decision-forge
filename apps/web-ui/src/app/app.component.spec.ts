import { describe, expect, it, vi, beforeEach } from 'vitest';
import { Component, signal, type WritableSignal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { Router } from '@angular/router';
import { EMPTY } from 'rxjs';
import { TranslocoPipe } from '@jsverse/transloco';
import { AppComponent } from './app';
import { NetworkStatusService } from './core/network-status.service';
import { WebLifecycleService } from './core/web-lifecycle.service';
import { ChatStateService } from './features/chat/chat-state.service';
import { ChatWindowService } from './features/chat/chat-window.service';
import { translocoProviders } from './core/transloco.config';

@Component({ selector: 'df-app-header', standalone: true, template: '' })
class StubHeaderComponent {}

@Component({ selector: 'df-intro-overlay', standalone: true, template: '' })
class StubIntroOverlayComponent {}

@Component({ selector: 'df-chat-drawer', standalone: true, template: '' })
class StubChatDrawerComponent {}

@Component({ selector: 'router-outlet', standalone: true, template: '' })
class StubRouterOutlet {}

describe('AppComponent', () => {
  let fixture: ComponentFixture<AppComponent>;
  const unreachable: WritableSignal<boolean> = signal(false);
  const shutdown: WritableSignal<boolean> = signal(false);
  const authRequired: WritableSignal<boolean> = signal(false);
  let isPopoutWindow = false;

  beforeEach(() => {
    isPopoutWindow = false;
    unreachable.set(false);
    shutdown.set(false);
    authRequired.set(false);
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        { provide: Router, useValue: { url: '/', events: EMPTY } },
        {
          provide: ChatStateService,
          useValue: { drawerOpen: signal(false) },
        },
        {
          provide: ChatWindowService,
          useValue: {
            get isPopoutWindow() {
              return isPopoutWindow;
            },
            poppedOut: signal(false),
          },
        },
        {
          provide: NetworkStatusService,
          useValue: {
            unreachable: unreachable.asReadonly(),
            markReachable: vi.fn(),
            markUnreachable: vi.fn(),
          },
        },
        {
          provide: WebLifecycleService,
          useValue: {
            shutdown: shutdown.asReadonly(),
            authRequired: authRequired.asReadonly(),
          },
        },
      ],
    });
    TestBed.overrideComponent(AppComponent, {
      set: {
        imports: [TranslocoPipe, StubHeaderComponent, StubIntroOverlayComponent, StubChatDrawerComponent, StubRouterOutlet],
      },
    });
    fixture = TestBed.createComponent(AppComponent);
  });

  it('does not render the network banner while the backend is reachable', () => {
    fixture.detectChanges();
    expect(fixture.debugElement.query(By.css('.network-banner'))).toBeNull();
  });

  it('renders the network banner with role="alert" after markUnreachable', () => {
    unreachable.set(true);
    fixture.detectChanges();

    const banner = fixture.debugElement.query(By.css('.network-banner'));
    expect(banner).not.toBeNull();
    expect(banner.nativeElement.getAttribute('role')).toBe('alert');
  });

  it('makes the app shell inert while keeping the shutdown banner outside it', () => {
    shutdown.set(true);
    fixture.detectChanges();

    const shell = fixture.debugElement.query(By.css('.df-app-shell'));
    expect(shell).not.toBeNull();
    expect(shell.nativeElement.hasAttribute('inert')).toBe(true);

    const banner = fixture.debugElement.query(By.css('[data-testid="shutdown-banner"]'));
    expect(banner).not.toBeNull();
    expect(shell.nativeElement.contains(banner.nativeElement)).toBe(false);
  });

  it('renders only the routed chat surface in the detached chat window', () => {
    isPopoutWindow = true;
    fixture.detectChanges();

    expect(fixture.debugElement.query(By.css('.df-app-shell'))).toBeNull();
    expect(fixture.debugElement.query(By.css('.df-chat-window-shell'))).not.toBeNull();
    expect(fixture.debugElement.query(By.css('[data-testid="shutdown-banner"]'))).toBeNull();
  });
});
