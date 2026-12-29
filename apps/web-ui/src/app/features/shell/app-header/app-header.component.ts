import { Component, computed, inject } from '@angular/core';
import { NgOptimizedImage } from '@angular/common';
import { NavigationEnd, Router } from '@angular/router';
import { toSignal } from '@angular/core/rxjs-interop';
import { filter, map, startWith } from 'rxjs';
import { MatToolbarModule } from '@angular/material/toolbar';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { MatMenuModule } from '@angular/material/menu';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { TranslocoPipe } from '@jsverse/transloco';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { ListReturnService } from '../../../core/list-return.service';
import { LoadingIndicatorService } from '../../../core/loading-indicator.service';
import { LintService } from '../../../core/lint.service';
import { ChangesService } from '../../../core/changes.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { ChatWindowService } from '../../chat/chat-window.service';
import {
  UiPreferencesService,
  type LanguagePreference,
  type ThemePreference,
} from '../../../core/ui-preferences.service';

/** The route path without query or fragment, used for tab highlighting. */
function routePath(url: string | undefined): string {
  const [path] = (url ?? '/').split(/[?#]/);
  return path === undefined || path === '' ? '/' : path;
}

@Component({
  selector: 'df-app-header',
  imports: [
    MatToolbarModule,
    MatButtonModule,
    MatDialogModule,
    MatIconModule,
    MatMenuModule,
    MatTooltipModule,
    MatProgressSpinnerModule,
    NgOptimizedImage,
    TranslocoPipe,
  ],
  templateUrl: './app-header.component.html',
  styles: [
    `
      :host {
        display: block;
      }
      .df-app-header {
        display: flex;
        align-items: center;
        gap: var(--df-space-2);
        min-height: 64px;
        background: var(--mat-sys-surface);
        color: var(--mat-sys-on-surface);
        border-bottom: 1px solid var(--mat-sys-outline-variant);
        box-shadow: 0 1px 2px color-mix(in srgb, var(--mat-sys-shadow) 8%, transparent);
      }
      /* On narrow screens the header wraps to two rows; Material's single-row
         rule fixes the height, which would clip the second row. */
      .df-app-header.mat-toolbar {
        height: auto;
      }
      .brand {
        display: inline-flex;
        align-items: center;
        gap: var(--df-space-2);
        color: inherit;
        text-decoration: none;
        min-width: 0;
      }
      .logo-wrap {
        position: relative;
        display: inline-flex;
      }
      .logo {
        width: 40px;
        height: 40px;
      }
      .logo.loading {
        opacity: 0.35;
      }
      .logo-spinner {
        position: absolute;
        inset: 0;
        margin: auto;
      }
      .wordmark {
        font: var(--mat-sys-title-medium);
        color: var(--mat-sys-on-surface);
        white-space: nowrap;
      }
      .brand-divider,
      .actions-divider {
        flex: 0 0 auto;
        width: 1px;
        height: 24px;
        margin-inline: var(--df-space-2);
        background: var(--mat-sys-outline-variant);
      }
      .headline {
        flex: 0 1 auto;
        min-width: 0;
        font: var(--mat-sys-body-large);
        color: var(--mat-sys-on-surface-variant);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: min(42vw, 520px);
      }
      .spacer {
        flex: 1 1 auto;
      }
      .actions {
        display: inline-flex;
        align-items: center;
        gap: 2px;
      }
      .chat-toggle.active {
        background: var(--mat-sys-secondary-container);
        color: var(--mat-sys-on-secondary-container);
      }
      .app-nav {
        display: inline-flex;
        align-self: stretch;
        align-items: stretch;
        gap: 2px;
        min-width: 0;
        margin-left: var(--df-space-2);
      }
      .nav-tab {
        position: relative;
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 0 var(--df-space-3);
        border-radius: var(--df-radius-sm) var(--df-radius-sm) 0 0;
        color: var(--mat-sys-on-surface-variant);
        text-decoration: none;
        font: var(--mat-sys-label-large);
        white-space: nowrap;
        cursor: pointer;
      }
      .nav-tab:hover {
        background: color-mix(in srgb, var(--mat-sys-on-surface) 6%, transparent);
        color: var(--mat-sys-on-surface);
      }
      .nav-tab:focus-visible {
        outline: 2px solid var(--mat-sys-primary);
        outline-offset: -2px;
      }
      .nav-tab.active {
        color: var(--mat-sys-primary);
      }
      .nav-tab.active::after {
        content: '';
        position: absolute;
        left: var(--df-space-2);
        right: var(--df-space-2);
        bottom: 0;
        height: 3px;
        border-radius: 3px 3px 0 0;
        background: var(--mat-sys-primary);
      }
      .nav-tab mat-icon {
        width: 20px;
        height: 20px;
        font-size: 20px;
      }
      .tab-badge {
        min-width: 16px;
        height: 16px;
        padding: 0 4px;
        border-radius: 8px;
        font: var(--mat-sys-label-small);
        line-height: 16px;
        text-align: center;
        color: var(--mat-sys-on-error);
        background: var(--mat-sys-error);
      }
      .tab-badge.warning {
        background: var(--mat-sys-tertiary);
        color: var(--mat-sys-on-tertiary);
      }
      .menu-heading {
        padding: var(--df-space-2) var(--df-space-4) 0;
        font: var(--mat-sys-label-medium);
        color: var(--mat-sys-on-surface-variant);
      }
      @media (max-width: 1100px) {
        .headline,
        .brand-divider {
          display: none;
        }
      }
      @media (max-width: 900px) {
        .nav-tab .tab-label {
          display: none;
        }
        /* The active tab keeps its label while there is room for it. */
        .nav-tab.active .tab-label {
          display: inline;
        }
        .nav-tab {
          gap: 4px;
          padding: 0 8px;
        }
        .nav-tab.active {
          padding-inline: var(--df-space-3);
        }
      }
      @media (max-width: 720px) {
        .df-app-header {
          flex-wrap: wrap;
          row-gap: var(--df-space-1);
        }
        /* Material's single-row rule also sets padding, so match its weight. */
        .df-app-header.mat-toolbar {
          padding-block: var(--df-space-1);
        }
        .wordmark {
          display: none;
        }
        .spacer,
        .actions-divider {
          display: none;
        }
        /* Row 1: brand and actions; row 2: the full-width tab bar. */
        .actions {
          order: 2;
          margin-left: auto;
        }
        .app-nav {
          order: 3;
          flex-basis: 100%;
          margin-left: 0;
        }
        .nav-tab {
          justify-content: center;
          min-width: 44px;
          min-height: 44px;
        }
        .actions button,
        .actions a {
          min-width: 44px;
          min-height: 44px;
        }
      }
      @media (max-width: 480px) {
        /* Too narrow even for the active tab's label: icons only. */
        .nav-tab.active .tab-label {
          display: none;
        }
        .nav-tab.active {
          padding-inline: 8px;
        }
        .df-app-header.mat-toolbar {
          padding-inline: var(--df-space-2);
        }
        .app-nav {
          gap: 0;
        }
        .nav-tab {
          min-width: 40px;
        }
      }
    `,
  ],
})
export class AppHeaderComponent {
  private readonly pageHeadline = inject(PageHeadlineService);
  private readonly loadingIndicator = inject(LoadingIndicatorService);
  private readonly router = inject(Router);
  readonly listReturn = inject(ListReturnService);
  readonly prefs = inject(UiPreferencesService);
  readonly lint = inject(LintService);
  readonly changes = inject(ChangesService);
  readonly chat = inject(ChatStateService);
  readonly chatWindow = inject(ChatWindowService);
  private readonly dialog = inject(MatDialog);

  readonly headline = this.pageHeadline.headline;
  readonly canRefresh = this.pageHeadline.canRefresh;
  readonly anyLoading = this.loadingIndicator.anyLoading;
  private readonly currentPath = toSignal(
    this.router.events.pipe(
      filter((e): e is NavigationEnd => e instanceof NavigationEnd),
      map((e) => routePath(e.urlAfterRedirects)),
      startWith(routePath(this.router.url)),
    ),
    { initialValue: routePath(this.router.url) },
  );
  readonly isAdrs = computed(() => {
    const path = this.currentPath();
    return path === '/' || path.startsWith('/adrs');
  });
  readonly isChanges = computed(() => {
    const path = this.currentPath();
    return path.startsWith('/changes') || path.startsWith('/reviews');
  });
  readonly isLint = computed(() => this.currentPath().startsWith('/lint'));
  readonly isExport = computed(() => this.currentPath().startsWith('/export'));
  readonly isSettings = computed(() => this.currentPath().startsWith('/settings'));

  constructor() {
    this.lint.start();
    void this.changes.load();
  }

  refresh(): void {
    this.pageHeadline.refresh();
  }

  toggleChat(): void {
    if (this.chatWindow.poppedOut()) {
      this.chatWindow.focusPopout();
      return;
    }
    this.chat.toggle();
  }

  openList(event: MouseEvent): void {
    this.openTab(event, this.listReturn.target());
  }

  openChanges(event: MouseEvent): void {
    this.openTab(event, '/changes');
  }

  openLint(event: MouseEvent): void {
    this.openTab(event, '/lint');
  }

  openExport(event: MouseEvent): void {
    this.openTab(event, '/export');
  }

  openSettings(event: MouseEvent): void {
    this.openTab(event, '/settings');
  }

  async openAbout(): Promise<void> {
    const { AboutDialogComponent } = await import('../../../shared/about-dialog/about-dialog.component');
    this.dialog.open(AboutDialogComponent, { width: '760px', maxWidth: '95vw', maxHeight: '90vh' });
  }

  /** Follow a nav tab as an in-app navigation, except for modified clicks. */
  private openTab(event: MouseEvent, url: string): void {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    void this.router.navigateByUrl(url);
  }

  setTheme(theme: ThemePreference): void {
    this.prefs.setTheme(theme);
  }

  setLanguage(lang: LanguagePreference): void {
    this.prefs.setLanguage(lang);
  }
}
