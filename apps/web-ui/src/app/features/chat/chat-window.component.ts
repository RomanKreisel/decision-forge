import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { ChatDrawerComponent } from './chat-drawer.component';
import { ChatStateService } from './chat-state.service';

/**
 * Standalone shell for the detached chat window (`/chat-window`). It renders
 * the same chat surface as the drawer, full-window, with the host window
 * bridge providing route context, editor saves, and navigation.
 */
@Component({
  selector: 'df-chat-window',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChatDrawerComponent],
  template: `<df-chat-drawer [windowMode]="true" />`,
  styles: [
    `
      :host {
        display: flex;
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        height: 100%;
      }
    `,
  ],
})
export class ChatWindowComponent {
  constructor() {
    inject(ChatStateService).open();
  }
}
