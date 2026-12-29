import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { MatTooltip } from '@angular/material/tooltip';
import { MatDialog } from '@angular/material/dialog';
import { ActivatedRoute, Router, convertToParamMap } from '@angular/router';
import { EMPTY } from 'rxjs';
import { signal } from '@angular/core';
import { AboutDialogComponent } from '../../../shared/about-dialog/about-dialog.component';
import { AppHeaderComponent } from './app-header.component';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { LoadingIndicatorService } from '../../../core/loading-indicator.service';
import { LintService } from '../../../core/lint.service';
import { ChangesService } from '../../../core/changes.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { ChatWindowService } from '../../chat/chat-window.service';
import { LogService } from '../../../core/log.service';
import { translocoProviders } from '../../../core/transloco.config';

describe('AppHeaderComponent', () => {
  const anyLoading = signal(false);
  const chatAvailable = signal(false);
  const chatOpen = signal(false);
  const chatPoppedOut = signal(false);
  const chatToggle = vi.fn(() => chatOpen.update((open) => !open));
  const chatFocusPopout = vi.fn();

  beforeEach(() => {
    TestBed.resetTestingModule();
    anyLoading.set(false);
    chatOpen.set(false);
    chatPoppedOut.set(false);
    chatToggle.mockClear();
    chatFocusPopout.mockClear();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: LoadingIndicatorService, useValue: { anyLoading } as unknown as LoadingIndicatorService },
        {
          provide: LintService,
          useValue: {
            errorCount: () => 0,
            warningCount: () => 0,
            totalCount: () => 0,
            clean: () => true,
            start: vi.fn(),
          } as unknown as LintService,
        },
        {
          provide: LogService,
          useValue: { getInstance: () => ({ debug: vi.fn(), info: vi.fn(), warn: vi.fn(), error: vi.fn() }) } as unknown as LogService,
        },
        {
          provide: ChangesService,
          useValue: {
            pendingCount: signal(0),
            load: vi.fn(() => Promise.resolve()),
          } as unknown as ChangesService,
        },
        { provide: ChatStateService, useValue: { available: chatAvailable, drawerOpen: chatOpen, toggle: chatToggle } as unknown as ChatStateService },
        { provide: ChatWindowService, useValue: { poppedOut: chatPoppedOut, focusPopout: chatFocusPopout } as unknown as ChatWindowService },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: convertToParamMap({}), paramMap: convertToParamMap({}) } },
        },
        {
          provide: Router,
          useValue: {
            url: '/',
            events: EMPTY,
            isActive: vi.fn(() => false),
            createUrlTree: vi.fn((commands: unknown[]) => ({ commands })),
            navigateByUrl: vi.fn(() => Promise.resolve(true)),
            serializeUrl: vi.fn((tree: { commands: string[] }) => tree.commands.join('/')),
          },
        },
      ],
    });
    const pageHeadline = TestBed.inject(PageHeadlineService);
    pageHeadline.setHeadline('Decision Forge');
    pageHeadline.registerRefresh(null);
  });

  function createFixture() {
    const fixture = TestBed.createComponent(AppHeaderComponent);
    fixture.detectChanges();
    return fixture;
  }

  it('opens the about dialog from the header info button', async () => {
    const fixture = createFixture();
    const dialog = (fixture.componentInstance as unknown as { dialog: MatDialog }).dialog;
    const open = vi.spyOn(dialog, 'open').mockReturnValue({} as ReturnType<MatDialog['open']>);
    const button = fixture.nativeElement.querySelector('[data-testid="header-about"]') as HTMLButtonElement;
    expect(button.getAttribute('aria-label')).toBe('About DecisionForge');

    button.click();
    await vi.waitFor(() => expect(open).toHaveBeenCalledTimes(1));
    expect(open.mock.calls[0]?.[0]).toBe(AboutDialogComponent);
  });

  it('renders the wordmark and headline without showing the version', () => {
    TestBed.inject(PageHeadlineService).setHeadline('ADR List');
    const fixture = createFixture();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Decision Forge');
    expect(text).toContain('ADR List');
    expect(fixture.nativeElement.querySelector('span.version')).toBeNull();

    const toolbar = fixture.nativeElement.querySelector('mat-toolbar') as HTMLElement;
    const children = Array.from(toolbar.children) as HTMLElement[];
    const brandDivider = fixture.nativeElement.querySelector('span.brand-divider') as HTMLElement;
    const headline = fixture.nativeElement.querySelector('span.headline') as HTMLElement;
    const nav = fixture.nativeElement.querySelector('nav.app-nav') as HTMLElement;
    const actionsDivider = fixture.nativeElement.querySelector('span.actions-divider') as HTMLElement;
    expect(headline).toBeTruthy();
    expect(children.indexOf(brandDivider)).toBeLessThan(children.indexOf(headline));
    expect(children.indexOf(headline)).toBeLessThan(children.indexOf(nav));
    expect(children.indexOf(nav)).toBeLessThan(children.indexOf(actionsDivider));
    expect(fixture.nativeElement.querySelector('.back-button')).toBeNull();
  });

  it('renders the logo image via NgOptimizedImage pointing at the public asset', () => {
    const fixture = createFixture();
    const img = fixture.nativeElement.querySelector('img.logo') as HTMLImageElement;
    expect(img).toBeTruthy();
    expect(img.getAttribute('ngSrc')).toBe('/decision-forge.webp');
    expect(img.getAttribute('alt')).toBe('');
    expect(img.getAttribute('width')).toBe('40');
  });

  it('renders the navigation tabs and marks the ADR list as current', () => {
    const fixture = createFixture();
    const adrs = fixture.nativeElement.querySelector('[data-testid="header-tab-adrs"]') as HTMLAnchorElement;
    const changes = fixture.nativeElement.querySelector('[data-testid="header-changes"]') as HTMLAnchorElement;
    const lint = fixture.nativeElement.querySelector('[data-testid="header-lint"]') as HTMLAnchorElement;
    const exportTab = fixture.nativeElement.querySelector('[data-testid="header-export"]') as HTMLAnchorElement;
    const settings = fixture.nativeElement.querySelector('a.settings-button') as HTMLAnchorElement;

    expect(adrs.textContent).toContain('ADRs');
    expect(changes.textContent).toContain('Changes');
    expect(lint.textContent).toContain('Lint');
    expect(exportTab.textContent).toContain('Export');
    expect(settings.textContent).toContain('Settings');
    expect(adrs.getAttribute('aria-current')).toBe('page');
    expect(changes.getAttribute('aria-current')).toBeNull();
    expect(lint.getAttribute('aria-current')).toBeNull();
    expect(exportTab.getAttribute('aria-current')).toBeNull();
    expect(settings.getAttribute('aria-current')).toBeNull();

    exportTab.click();
    expect(TestBed.inject(Router).navigateByUrl).toHaveBeenCalledWith('/export');

    settings.click();
    expect(TestBed.inject(Router).navigateByUrl).toHaveBeenCalledWith('/settings');
  });

  it('marks the export tab as current on the export route', () => {
    const router = TestBed.inject(Router) as unknown as { url: string };
    router.url = '/export';
    const fixture = createFixture();

    const exportTab = fixture.nativeElement.querySelector('[data-testid="header-export"]') as HTMLAnchorElement;
    expect(exportTab.getAttribute('aria-current')).toBe('page');
    expect(fixture.nativeElement.querySelector('[data-testid="header-lint"]')?.getAttribute('aria-current')).toBeNull();
  });

  it('exposes each tab label as a tooltip and an accessible name', () => {
    const fixture = createFixture();
    const expected: Array<[string, string]> = [
      ['header-tab-adrs', 'ADRs'],
      ['header-changes', 'Changes'],
      ['header-lint', 'Lint: 0 error(s), 0 warning(s)'],
      ['header-export', 'Export'],
      ['header-settings', 'Settings'],
    ];

    for (const [testId, label] of expected) {
      const tab = fixture.debugElement.query(By.css(`[data-testid="${testId}"]`));
      expect(tab.injector.get(MatTooltip).message).toBe(label);
      expect((tab.nativeElement as HTMLElement).getAttribute('aria-label')).toBe(label);
    }
  });

  it('invokes the registered refresh fn when the refresh button is clicked', () => {
    const pageHeadline = TestBed.inject(PageHeadlineService);
    const fn = vi.fn();
    pageHeadline.registerRefresh(fn);
    const fixture = createFixture();
    const refreshButton = fixture.nativeElement.querySelector('button[aria-label="Refresh"]') as HTMLButtonElement;
    expect(refreshButton.disabled).toBe(false);
    refreshButton.click();
    expect(fn).toHaveBeenCalledTimes(1);
  });

  it('hides the refresh button when no refresh fn is registered', () => {
    TestBed.inject(PageHeadlineService).registerRefresh(null);
    const fixture = createFixture();
    expect(fixture.nativeElement.querySelector('button[aria-label="Refresh"]')).toBeNull();
  });

  it('links the brand to the remembered ADR list state', () => {
    const router = TestBed.inject(Router) as unknown as {
      url: string;
      navigateByUrl: ReturnType<typeof vi.fn>;
    };
    router.url = '/?q=alpha&sort=title,asc';
    const fixture = createFixture();

    const brand = fixture.nativeElement.querySelector('a.brand') as HTMLAnchorElement;
    expect(brand.getAttribute('href')).toBe('/?q=alpha&sort=title,asc');
    brand.click();
    expect(router.navigateByUrl).toHaveBeenCalledWith('/?q=alpha&sort=title,asc');
  });

  it('shows the logo spinner and disables refresh while a load is in flight', () => {
    anyLoading.set(true);
    TestBed.inject(PageHeadlineService).registerRefresh(vi.fn());
    const fixture = createFixture();

    expect(fixture.nativeElement.querySelector('.logo-spinner')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('img.logo.loading')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('mat-toolbar')?.getAttribute('aria-busy')).toBe('true');
    expect(fixture.nativeElement.querySelector('button[aria-label="Refresh"]')?.disabled).toBe(true);
  });

  it('hides the logo spinner when no load is in flight', () => {
    const fixture = createFixture();

    expect(fixture.nativeElement.querySelector('.logo-spinner')).toBeNull();
    expect(fixture.nativeElement.querySelector('img.logo.loading')).toBeNull();
    expect(fixture.nativeElement.querySelector('mat-toolbar')?.getAttribute('aria-busy')).toBeNull();
  });

  it('shows the assistant toggle only while AI is available and toggles the drawer', () => {
    chatAvailable.set(false);
    let fixture = createFixture();
    expect(fixture.nativeElement.querySelector('[data-testid="header-chat"]')).toBeNull();

    chatAvailable.set(true);
    fixture = createFixture();
    const button = fixture.nativeElement.querySelector('[data-testid="header-chat"]') as HTMLButtonElement;
    expect(button).toBeTruthy();
    expect(button.getAttribute('aria-pressed')).toBe('false');
    expect(button.querySelector('mat-icon')?.textContent).toContain('auto_awesome');

    button.click();
    fixture.detectChanges();
    expect(chatToggle).toHaveBeenCalledTimes(1);
    expect(button.getAttribute('aria-pressed')).toBe('true');
  });

  it('focuses the detached chat window from the header toggle while popped out', () => {
    chatAvailable.set(true);
    chatPoppedOut.set(true);
    const fixture = createFixture();
    const button = fixture.nativeElement.querySelector('[data-testid="header-chat"]') as HTMLButtonElement;

    expect(button.getAttribute('aria-pressed')).toBe('true');
    button.click();

    expect(chatFocusPopout).toHaveBeenCalledTimes(1);
    expect(chatToggle).not.toHaveBeenCalled();
  });
});
