import { Component, DestroyRef, inject } from '@angular/core';
import { NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { filter } from 'rxjs';
import { AppHeaderComponent } from './features/shell/app-header/app-header.component';
import { IntroOverlayComponent } from './features/shell/intro-overlay/intro-overlay.component';
import { IntroStateService } from './features/shell/intro-overlay/intro-state.service';
import { ChatDrawerComponent } from './features/chat/chat-drawer.component';
import { NetworkStatusService } from './core/network-status.service';
import { WebLifecycleService } from './core/web-lifecycle.service';
import { ChatStateService } from './features/chat/chat-state.service';
import { ChatWindowService } from './features/chat/chat-window.service';
import { ListReturnService } from './core/list-return.service';
import { TranslocoPipe } from '@jsverse/transloco';
import { focusMainContent } from './core/route-focus';

@Component({
  selector: 'df-root',
  imports: [AppHeaderComponent, RouterOutlet, IntroOverlayComponent, ChatDrawerComponent, TranslocoPipe],
  templateUrl: './app.html',
  styles: [
    `
      :host {
        display: flex;
        flex-direction: column;
        height: 100vh;
        height: 100dvh;
        overflow: hidden;
      }
      .df-chat-window-shell {
        display: flex;
        flex: 1 1 auto;
        min-height: 0;
      }
      .df-shell-header {
        position: sticky;
        top: 0;
        z-index: 10;
      }
      .df-app-shell {
        display: flex;
        flex-direction: column;
        flex: 1 1 auto;
        min-height: 0;
        overflow: hidden;
      }
      .df-app-shell[inert] {
        opacity: 0.55;
        filter: saturate(0.6);
        pointer-events: none;
        user-select: none;
      }
      .df-skip-link {
        position: absolute;
        left: var(--df-space-4);
        top: -48px;
        z-index: 20;
        padding: var(--df-space-2) var(--df-space-3);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-primary);
        color: var(--mat-sys-on-primary);
        text-decoration: none;
        transition: top var(--df-motion-fast) var(--df-ease-standard);
      }
      .df-skip-link:focus {
        top: var(--df-space-2);
      }
      .df-shell-body {
        --df-chat-drawer-width: 0px;
        display: flex;
        flex: 1 1 auto;
        min-height: 0;
        overflow: hidden;
      }
      @media (min-width: 721px) {
        .df-shell-body.chat-open {
          --df-chat-drawer-width: min(calc(460px + 2 * var(--df-space-2)), 100vw);
        }
      }
      .df-content {
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        overflow: auto;
        outline: none;
      }
      .network-banner {
        background: var(--mat-sys-error);
        color: var(--mat-sys-on-error);
        padding: var(--df-space-2) var(--df-space-4);
        font: var(--mat-sys-label-large);
        text-align: center;
      }
      .shutdown-banner {
        background: var(--mat-sys-surface-container-high, #333);
        color: var(--mat-sys-on-surface, #fff);
        padding: var(--df-space-6) var(--df-space-4);
        text-align: center;
        font: var(--mat-sys-body-large);
      }
      @media (prefers-reduced-motion: reduce) {
        .df-skip-link {
          transition: none;
        }
      }
    `,
  ],
})
export class AppComponent {
  private readonly introState = inject(IntroStateService);
  private readonly networkStatus = inject(NetworkStatusService);
  private readonly lifecycle = inject(WebLifecycleService);
  protected readonly chat = inject(ChatStateService);
  protected readonly chatWindow = inject(ChatWindowService);
  private readonly router = inject(Router);
  // Keep the return-state subscription alive for the app lifetime; the service
  // also seeds itself from the current URL when the first route is the list.
  readonly listReturn = inject(ListReturnService);
  private readonly destroyRef = inject(DestroyRef);

  readonly introDone = this.introState.done;
  readonly unreachable = this.networkStatus.unreachable;
  readonly shutdown = this.lifecycle.shutdown;
  readonly authRequired = this.lifecycle.authRequired;

  constructor() {
    const sub = this.router.events
      .pipe(filter((e): e is NavigationEnd => e instanceof NavigationEnd))
      .subscribe((e) => focusMainContent(e.urlAfterRedirects));
    this.destroyRef.onDestroy(() => sub.unsubscribe());
  }
}
