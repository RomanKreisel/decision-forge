import { Component, ChangeDetectionStrategy, computed, inject, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { TranslocoPipe } from '@jsverse/transloco';
import { ChatStateService, chatRunErrorKey, type UiChatTurn } from './chat-state.service';
import { ChatMarkdownComponent } from './chat-markdown.component';
import { ChatToolGroupComponent } from './chat-tool-group.component';
import { groupTurnParts } from './chat-timeline';

/**
 * One conversation turn: user bubble, assistant markdown, and grouped tool
 * calls. Applied changes are reviewed on the Changes page, not repeated inline.
 * The user's message is a right-aligned tinted bubble; the assistant answers
 * as plain selectable text on the drawer surface so long markdown stays
 * readable. Text is plain selectable content (no copy buttons): Ctrl+C on a
 * mouse selection is the copy path, and the streaming renderer pauses while a
 * selection is active so it cannot be wiped by the next delta.
 */
@Component({
  selector: 'df-chat-message',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule, TranslocoPipe, ChatMarkdownComponent, ChatToolGroupComponent],
  template: `
    @if (turn().role === 'user') {
      <div class="turn user-turn" data-testid="chat-turn-user">
        <div class="message-row user-row">
          <div class="bubble user-bubble">{{ turn().content }}</div>
        </div>
      </div>
    } @else if (turn().role === 'summary') {
      <div class="turn summary-turn">
        <div class="summary-mark">
          <mat-icon aria-hidden="true">compress</mat-icon>
          <span>{{ 'chat.summaryMarker' | transloco }}</span>
        </div>
        <div class="message-row">
          <div class="bubble assistant-bubble">
            <df-chat-markdown [markdown]="turn().content" (adrOpen)="chat.openAdr($event)" />
          </div>
        </div>
      </div>
    } @else {
      <div class="turn assistant-turn" data-testid="chat-turn-assistant">
        @for (block of blocks(); track block.key) {
          @if (block.kind === 'text') {
            @if (block.text) {
              <div class="message-row">
                <div class="bubble assistant-bubble">
                  <df-chat-markdown [markdown]="block.text ?? ''" (adrOpen)="chat.openAdr($event)" />
                </div>
              </div>
            }
          } @else {
            <df-chat-tool-group [entries]="block.entries ?? []" />
          }
        }
        @if (turn().cancelled) {
          <p class="cancelled-mark" role="status">{{ 'chat.cancelledMark' | transloco }}</p>
        }
        @if (turn().error) {
          <div class="bubble assistant-bubble error" role="alert">
            <strong>{{ errorKey(turn().error?.code) | transloco }}</strong>
            <span class="error-detail">{{ turn().error?.message }}</span>
          </div>
        }
      </div>
    }
  `,
  styles: [
    `
      .turn { display: flex; flex-direction: column; gap: var(--df-space-2); }
      .message-row { display: flex; align-items: flex-end; gap: 4px; width: 100%; }
      .user-row { justify-content: flex-end; }
      .bubble { max-width: 88%; padding: var(--df-space-2) var(--df-space-3); border-radius: var(--df-radius-md); user-select: text; -webkit-user-select: text; }
      .message-row { user-select: text; -webkit-user-select: text; }
      .user-bubble { background: var(--mat-sys-primary-container); color: var(--mat-sys-on-primary-container); white-space: pre-wrap; overflow-wrap: anywhere; border-radius: var(--df-radius-lg) var(--df-radius-lg) var(--df-space-1) var(--df-radius-lg); }
      .assistant-bubble { background: transparent; color: var(--mat-sys-on-surface); align-self: stretch; max-width: 100%; padding: 0; }
      .assistant-bubble.error { background: color-mix(in srgb, var(--mat-sys-error-container) 65%, var(--mat-sys-surface)); color: var(--mat-sys-on-error-container); border: 1px solid color-mix(in srgb, var(--mat-sys-error) 30%, var(--mat-sys-outline-variant)); padding: var(--df-space-2) var(--df-space-3); border-radius: var(--df-radius-md); display: flex; flex-direction: column; gap: 4px; }
      .error-detail { font: var(--mat-sys-body-small); opacity: 0.85; overflow-wrap: anywhere; }
      .summary-turn { align-items: stretch; }
      .summary-mark { display: flex; align-items: center; gap: 6px; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .summary-mark mat-icon { font-size: 16px; width: 16px; height: 16px; }
      .cancelled-mark { margin: 0; font: var(--mat-sys-label-medium); color: var(--df-warning-fg); }
    `,
  ],
})
export class ChatMessageComponent {
  readonly turn = input.required<UiChatTurn>();

  protected readonly chat = inject(ChatStateService);
  /** Template-exposed shared run-error code → i18n key mapping. */
  protected readonly errorKey = chatRunErrorKey;
  protected readonly blocks = computed(() => groupTurnParts(this.turn().parts ?? []));
}
