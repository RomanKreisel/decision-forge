import { ChangeDetectionStrategy, Component, computed, DestroyRef, effect, inject, input, signal, viewChild, type ElementRef } from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatDialog } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog/confirm-dialog.component';
import { SkeletonComponent } from '../../shared/skeleton/skeleton.component';
import { ChatStateService, chatRunErrorKey, type DirtyTargetPrompt, type StreamingTurn } from './chat-state.service';
import { ChatWindowService } from './chat-window.service';
import { ChatMessageComponent } from './chat-message.component';
import { ChatMarkdownComponent } from './chat-markdown.component';
import { ChatToolGroupComponent } from './chat-tool-group.component';
import { groupTurnParts } from './chat-timeline';
import { DirtyTargetDialogComponent, type DirtyTargetDialogResult } from './dirty-target-dialog.component';
import { ChatAskUserComponent } from './ask-user-card.component';
import type { ChatModePreference } from '../../core/ui-preferences.service';

/** Context percentage thresholds for the header indicator. */
const CONTEXT_WARN_PERCENT = 60;
const CONTEXT_CRITICAL_PERCENT = 85;
const PERCENT_SCALE = 100;

function formatContextTokens(value: number): string {
  return new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(value);
}

/**
 * Global chat drawer: a docked right-hand panel with the conversation, the
 * composer, and the clear action. Applied changes are reviewed on the Changes
 * page instead of being duplicated inline. It is opened from the top-bar
 * assistant toggle, reduces the app's available width instead of blocking it
 * behind a scrim, and can be popped out into a standalone window that keeps
 * the main window's route and editor context.
 */
@Component({
  selector: 'df-chat-drawer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.window-mode]': 'windowMode()' },
  imports: [
    FormsModule,
    MatAutocompleteModule,
    MatButtonModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatProgressSpinnerModule,
    MatTooltipModule,
    TranslocoPipe,
    SkeletonComponent,
    ChatMessageComponent,
    ChatMarkdownComponent,
    ChatToolGroupComponent,
    ChatAskUserComponent,
  ],
  template: `
    @if (chat.drawerOpen()) {
      <aside class="drawer" role="complementary" [attr.aria-label]="'chat.title' | transloco" data-testid="chat-drawer">
        <header class="drawer-header">
          <span class="assistant-badge" aria-hidden="true"><mat-icon>auto_awesome</mat-icon></span>
          <div class="drawer-heading">
            <h2>{{ 'chat.title' | transloco }}</h2>
            @if (chat.headerModel(); as model) {
              <button
                type="button"
                class="model-button"
                (click)="toggleModelPicker()"
                [matTooltip]="'chat.model.change' | transloco"
                [attr.aria-expanded]="modelPickerOpen()"
                [attr.aria-label]="'chat.model.change' | transloco"
                data-testid="chat-model-button"
              >
                <span class="model-name" data-testid="chat-model">{{ model }}</span>
                <mat-icon class="model-caret" aria-hidden="true">arrow_drop_down</mat-icon>
              </button>
            }
          </div>
          <span class="spacer"></span>
          <div class="header-actions">
            @if (contextUsageLabel(); as label) {
              <span
                class="context-usage"
                [class.warn]="contextUsageLevel() === 'warn'"
                [class.critical]="contextUsageLevel() === 'critical'"
                [matTooltip]="contextUsageTooltip()"
                data-testid="chat-context-usage"
              >
                <mat-icon aria-hidden="true">data_usage</mat-icon>
                <span>{{ label }}</span>
              </span>
            }
            @if (windowMode()) {
              <button
                mat-icon-button
                type="button"
                class="dock-chat"
                [class.is-disabled]="chat.running()"
                (click)="dockBack()"
                [matTooltip]="(chat.running() ? 'chat.dockBusy' : 'chat.dockBack') | transloco"
                [attr.aria-label]="(chat.running() ? 'chat.dockBusy' : 'chat.dockBack') | transloco"
                [aria-disabled]="chat.running()"
                data-testid="chat-dock"
              >
                <mat-icon>picture_in_picture_alt</mat-icon>
              </button>
            } @else {
              <button
                mat-icon-button
                type="button"
                class="popout-chat"
                [class.is-disabled]="chat.running()"
                (click)="popOut()"
                [matTooltip]="(chat.running() ? 'chat.popoutBusy' : 'chat.popout') | transloco"
                [attr.aria-label]="(chat.running() ? 'chat.popoutBusy' : 'chat.popout') | transloco"
                [aria-disabled]="chat.running()"
                data-testid="chat-popout"
              >
                <mat-icon>open_in_new</mat-icon>
              </button>
            }
            <button
              mat-icon-button
              type="button"
              class="clear-chat"
              (click)="clearConversation()"
              [matTooltip]="'chat.clear' | transloco"
              [attr.aria-label]="'chat.clear' | transloco"
            >
              <mat-icon>delete_sweep</mat-icon>
            </button>
            <button
              mat-icon-button
              type="button"
              class="close-drawer"
              [class.is-disabled]="windowMode() && chat.running()"
              (click)="closeDrawer()"
              [matTooltip]="(windowMode() && chat.running() ? 'chat.closeBusy' : 'chat.close') | transloco"
              [attr.aria-label]="(windowMode() && chat.running() ? 'chat.closeBusy' : 'chat.close') | transloco"
              [aria-disabled]="windowMode() && chat.running()"
            >
              <mat-icon>close</mat-icon>
            </button>
          </div>
        </header>

        @if (chat.chatModelUnavailable()) {
          <div class="model-required" role="alert" data-testid="chat-model-required">
            <mat-icon aria-hidden="true">warning</mat-icon>
            <span>{{ 'chat.model.unavailable' | transloco }}</span>
            <button mat-stroked-button type="button" (click)="toggleModelPicker()">
              {{ 'chat.model.choose' | transloco }}
            </button>
          </div>
        }

        @if (modelPickerOpen()) {
          <section class="model-panel" data-testid="chat-model-panel">
            <mat-form-field appearance="outline" subscriptSizing="dynamic" class="model-field">
              <mat-label>{{ 'chat.model.label' | transloco }}</mat-label>
              <input
                matInput
                id="chatModel"
                type="text"
                autocomplete="off"
                [value]="modelDraft()"
                [matAutocomplete]="chatModelAuto"
                [placeholder]="'chat.model.searchPlaceholder' | transloco"
                [attr.aria-label]="'chat.model.label' | transloco"
                (input)="onModelInput($event)"
                data-testid="chat-model-input"
              />
              <button
                matSuffix
                mat-icon-button
                type="button"
                (click)="applyModel()"
                [disabled]="chat.modelSaving()"
                [attr.aria-label]="'chat.model.apply' | transloco"
                [matTooltip]="'chat.model.apply' | transloco"
                data-testid="chat-model-apply"
              >
                <mat-icon>check</mat-icon>
              </button>
              <mat-autocomplete #chatModelAuto="matAutocomplete" (optionSelected)="selectModel($event.option.value)">
                @for (model of filteredModels(); track model.id) {
                  <mat-option [value]="model.id" [disabled]="model.available === false">
                    <span class="model-option-name">{{ model.name }}</span>
                    <span class="model-option-id">{{ model.id }}</span>
                  </mat-option>
                }
              </mat-autocomplete>
            </mat-form-field>
            <p class="model-hint">{{ 'chat.model.hint' | transloco }}</p>
            @if (chat.modelCatalogLoading()) {
              <p class="model-hint" role="status">{{ 'chat.model.loading' | transloco }}</p>
            }
            @if (chat.modelCatalogError()) {
              <p class="model-error" role="alert">{{ 'chat.model.catalogUnavailable' | transloco }}</p>
            }
            @if (chat.modelNotice(); as notice) {
              <p class="model-error" role="alert">{{ notice | transloco }}</p>
            }
          </section>
        }

        <div #messageList class="message-list" (scroll)="onScroll()">
          <div #messageContent class="message-content">
          @if (chat.historyLoading() && !chat.loaded()) {
            <div class="history-skeleton" aria-busy="true">
              <df-skeleton height="48px"></df-skeleton>
              <df-skeleton height="72px"></df-skeleton>
            </div>
          }
          @if (chat.loaded() && chat.turns().length === 0 && !chat.running()) {
            <section class="chat-intro" data-testid="chat-intro">
              <div class="intro-hero">
                <span class="intro-badge" aria-hidden="true"><mat-icon>auto_awesome</mat-icon></span>
                <p class="intro-greeting">{{ 'chat.intro.greeting' | transloco }}</p>
              </div>
              <ul class="intro-skills">
                <li><mat-icon aria-hidden="true">help_outline</mat-icon><span>{{ 'chat.intro.ask' | transloco }}</span></li>
                <li><mat-icon aria-hidden="true">search</mat-icon><span>{{ 'chat.intro.search' | transloco }}</span></li>
                <li><mat-icon aria-hidden="true">edit</mat-icon><span>{{ 'chat.intro.edit' | transloco }}</span></li>
                <li><mat-icon aria-hidden="true">check_circle</mat-icon><span>{{ 'chat.intro.lint' | transloco }}</span></li>
              </ul>
            </section>
          }
          <!-- Track by turn timestamp: reloading history replaces the array
               with new objects, and index tracking would rebuild every
               message (dropping text selections mid-stream). -->
          @for (turn of chat.turns(); track turn.timestamp) {
            <df-chat-message [turn]="turn" />
          }
          @if (streaming(); as live) {
            <div class="turn assistant-turn" data-testid="chat-streaming">
              @for (block of liveBlocks(); track block.key) {
                @if (block.kind === 'text') {
                  @if (block.text) {
                    <div class="bubble assistant-bubble">
                      <df-chat-markdown [markdown]="block.text ?? ''" [streaming]="chat.running()" (adrOpen)="chat.openAdr($event)" />
                    </div>
                  }
                } @else {
                  <df-chat-tool-group [entries]="block.entries ?? []" [running]="chat.running()" />
                }
              }
              @if (chat.question(); as question) {
                <df-chat-ask-user
                  [question]="question"
                  [submitting]="chat.isAnswering(question.questionId)"
                  [draft]="chat.draftFor(question.questionId)"
                  (draftChange)="chat.setQuestionDraft(question.questionId, $event)"
                  (answer)="chat.answerQuestion($event)"
                />
              }
              @if (live.error) {
                <div class="bubble assistant-bubble error" role="alert">
                  <strong>{{ errorKey(live.error.code) | transloco }}</strong>
                  <span class="error-detail">{{ live.error.message }}</span>
                </div>
              } @else if (live.parts.length === 0) {
                <div class="typing-indicator" data-testid="chat-typing" aria-live="polite">
                  <span class="dot"></span><span class="dot"></span><span class="dot"></span>
                  <span class="df-sr-only">{{ 'chat.thinking' | transloco }}</span>
                </div>
              } @else if (chat.running()) {
                <div class="typing-indicator typing-inline" data-testid="chat-typing" aria-live="polite">
                  <span class="dot"></span><span class="dot"></span><span class="dot"></span>
                  <span class="df-sr-only">{{ 'chat.typing' | transloco }}</span>
                </div>
              }
              @if (chat.agentWriting()) {
                <p class="writing-indicator" role="status" data-testid="chat-agent-writing">
                  {{ 'chat.agentWriting' | transloco }}
                </p>
              }
            </div>
          }
          @for (card of chat.navCards(); track card.id) {
            <div class="nav-card" data-testid="chat-nav-card">
              <mat-icon aria-hidden="true">open_in_new</mat-icon>
              <span class="nav-label">{{ card.label || ('chat.nav.open' | transloco) }}</span>
              <span class="nav-url">{{ card.url }}</span>
              <button mat-stroked-button type="button" (click)="chat.openNavCard(card)" data-testid="chat-nav-open">
                {{ 'chat.nav.open' | transloco }}
              </button>
              <button mat-button type="button" (click)="chat.dismissNavCard(card)" data-testid="chat-nav-dismiss">
                {{ 'chat.nav.dismiss' | transloco }}
              </button>
            </div>
          }
          @if (chat.runNotice(); as notice) {
            <p class="run-notice" role="alert" data-testid="chat-run-notice">{{ notice | transloco }}</p>
          }
          </div>
        </div>

        @if (chat.queuedMessages().length > 0) {
          <div class="composer-queue" data-testid="chat-queue" aria-live="polite">
            @for (message of chat.queuedMessages(); track $index) {
              <span class="queue-item" data-testid="chat-queue-item">
                <mat-icon aria-hidden="true">schedule</mat-icon>
                <span class="queue-text">{{ message }}</span>
                <button
                  type="button"
                  class="queue-remove"
                  (click)="removeQueued($index)"
                  [attr.aria-label]="'chat.queueRemove' | transloco"
                >
                  <mat-icon aria-hidden="true">close</mat-icon>
                </button>
              </span>
            }
          </div>
        }

        <form class="composer" (submit)="send()">
          <div class="composer-box">
            <textarea
              #composerInput
              [ngModel]="draft()"
              (ngModelChange)="draft.set($event)"
              name="message"
              rows="2"
              [placeholder]="'chat.placeholder' | transloco"
              [attr.aria-label]="'chat.placeholder' | transloco"
              [disabled]="chat.chatModelUnavailable()"
              (keydown)="onKeydown($event)"
              data-testid="chat-input"
            ></textarea>
            <div class="composer-toolbar">
              <div class="composer-mode" role="group" [attr.aria-label]="'chat.mode.label' | transloco">
                <button
                  type="button"
                  class="mode-read"
                  [class.selected]="chat.chatMode() === 'read'"
                  [attr.aria-pressed]="chat.chatMode() === 'read'"
                  [matTooltip]="'chat.mode.readHint' | transloco"
                  [attr.aria-label]="'chat.mode.readHint' | transloco"
                  (click)="setChatMode('read')"
                  data-testid="chat-mode-read"
                >
                  <mat-icon>visibility</mat-icon>
                </button>
                <button
                  type="button"
                  class="mode-edit"
                  [class.selected]="chat.chatMode() === 'edit'"
                  [attr.aria-pressed]="chat.chatMode() === 'edit'"
                  [matTooltip]="'chat.mode.editHint' | transloco"
                  [attr.aria-label]="'chat.mode.editHint' | transloco"
                  (click)="setChatMode('edit')"
                  data-testid="chat-mode-edit"
                >
                  <mat-icon>edit</mat-icon>
                </button>
              </div>
              <span class="spacer"></span>
              @if (chat.running()) {
                <button mat-icon-button type="button" class="cancel-run" color="warn" (click)="chat.cancel()" [attr.aria-label]="'chat.cancel' | transloco" data-testid="chat-cancel">
                  <mat-icon>stop_circle</mat-icon>
                </button>
              } @else {
                <button
                  mat-icon-button
                  class="send-button"
                  type="submit"
                  [disabled]="draft().trim() === '' || chat.chatModelUnavailable()"
                  [attr.aria-label]="'chat.send' | transloco"
                  data-testid="chat-send"
                >
                  <mat-icon>send</mat-icon>
                </button>
              }
            </div>
          </div>
        </form>
        <p class="composer-hint">
          @if (chat.chatModelUnavailable()) {
            {{ 'chat.model.unavailableHint' | transloco }}
          } @else {
            {{ (chat.queuedMessages().length >= chat.queueLimit ? 'chat.queueAtLimit' : 'chat.queueHint') | transloco }}
          }
        </p>
      </aside>
    }
  `,
  styles: [
    `
      :host { display: flex; flex: 0 0 auto; min-height: 0; margin: var(--df-space-2); }
      :host(.window-mode) { flex: 1 1 auto; min-width: 0; width: 100%; height: 100%; margin: 0; }
      .drawer { --drawer-pad: var(--df-space-3); --drawer-content-max: 860px; position: relative; height: 100%; width: min(460px, calc(100vw - 2 * var(--df-space-2))); flex: 0 0 auto; background: var(--mat-sys-surface); color: var(--mat-sys-on-surface); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); overflow: hidden; display: flex; flex-direction: column; box-shadow: 0 8px 24px color-mix(in srgb, var(--mat-sys-shadow, #000) 14%, transparent), 0 1px 3px color-mix(in srgb, var(--mat-sys-shadow, #000) 10%, transparent); transition: width 200ms var(--df-ease-standard, ease); }
      :host(.window-mode) .drawer { width: 100%; border: 0; border-radius: 0; box-shadow: none; }
      :host(.window-mode) .drawer-header,
      :host(.window-mode) .model-panel,
      :host(.window-mode) .composer-queue,
      :host(.window-mode) .composer,
      :host(.window-mode) .composer-hint { padding-inline: max(var(--df-space-4), calc((100% - var(--drawer-content-max)) / 2)); }
      :host(.window-mode) .message-content { max-width: var(--drawer-content-max); width: 100%; margin-inline: auto; }
      .popout-chat.is-disabled,
      .dock-chat.is-disabled,
      .close-drawer.is-disabled { opacity: 0.38; cursor: default; }
      .drawer-header { display: flex; align-items: center; gap: var(--df-space-2); min-height: 56px; padding: var(--df-space-2) var(--drawer-pad); border-bottom: 1px solid var(--mat-sys-outline-variant); }
      .assistant-badge { display: inline-flex; align-items: center; justify-content: center; flex: 0 0 auto; width: 32px; height: 32px; border-radius: 50%; background: var(--mat-sys-primary-container); color: var(--mat-sys-on-primary-container); }
      .assistant-badge mat-icon { font-size: 18px; width: 18px; height: 18px; }
      .drawer-heading { display: flex; flex-direction: column; min-width: 0; flex: 0 1 auto; }
      .drawer-header h2 { margin: 0; font: var(--mat-sys-title-medium); line-height: 1.2; flex: 0 0 auto; }
      .model-name { font: var(--mat-sys-label-small); font-family: ui-monospace, monospace; color: var(--mat-sys-on-surface-variant); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .model-button { display: inline-flex; align-items: center; gap: 0; max-width: 170px; min-width: 0; padding: 0 2px; border: 0; border-radius: var(--df-radius-sm); background: transparent; color: var(--mat-sys-on-surface-variant); cursor: pointer; text-align: left; }
      .model-button:hover { background: var(--mat-sys-surface-container-low); color: var(--mat-sys-on-surface); }
      .model-button:focus-visible { outline: var(--df-focus-ring); outline-offset: var(--df-focus-offset); }
      .model-caret { font-size: 16px; width: 16px; height: 16px; flex: 0 0 auto; }
      .header-actions { display: inline-flex; align-items: center; gap: 0; flex: 0 0 auto; }
      .model-panel { padding: var(--df-space-3) var(--drawer-pad); border-bottom: 1px solid var(--mat-sys-outline-variant); background: var(--mat-sys-surface-container-lowest); }
      .model-required { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; margin: var(--df-space-2) var(--drawer-pad) 0; padding: var(--df-space-2) var(--df-space-3); border: 1px solid color-mix(in srgb, var(--mat-sys-error) 45%, transparent); border-radius: var(--df-radius-sm); background: color-mix(in srgb, var(--mat-sys-error-container) 55%, transparent); color: var(--mat-sys-on-error-container); font: var(--mat-sys-body-small); }
      .model-required button { margin-left: auto; }
      .model-field { width: 100%; }
      .model-hint { margin: 6px 0 0; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .model-error { margin: 6px 0 0; font: var(--mat-sys-body-small); color: var(--mat-sys-error); }
      .model-option-name { margin-right: 8px; }
      .model-option-id { font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); }
      .spacer { flex: 1 1 auto; }
      .context-usage { display: inline-flex; align-items: center; gap: 2px; flex: 0 0 auto; margin-right: 4px; padding: 2px 6px; border-radius: 999px; border: 1px solid var(--mat-sys-outline-variant); background: transparent; color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-label-small); }
      .context-usage mat-icon { font-size: 15px; width: 15px; height: 15px; }
      .context-usage.warn { color: var(--df-warning-fg); border-color: color-mix(in srgb, var(--df-warning-fg) 45%, var(--mat-sys-outline-variant)); }
      .context-usage.critical { color: var(--mat-sys-error); border-color: color-mix(in srgb, var(--mat-sys-error) 55%, var(--mat-sys-outline-variant)); }
      .message-list { flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: var(--df-space-4) var(--drawer-pad) var(--df-space-3); user-select: text; -webkit-user-select: text; }
      .message-content { display: flex; flex-direction: column; gap: var(--df-space-4); min-height: 100%; }
      .chat-intro { display: flex; flex-direction: column; gap: var(--df-space-4); padding-top: var(--df-space-4); }
      .intro-hero { display: flex; flex-direction: column; align-items: center; gap: var(--df-space-2); text-align: center; }
      .intro-badge { display: inline-flex; align-items: center; justify-content: center; width: 44px; height: 44px; border-radius: 50%; background: var(--mat-sys-primary-container); color: var(--mat-sys-on-primary-container); }
      .intro-badge mat-icon { font-size: 24px; width: 24px; height: 24px; }
      .intro-greeting { margin: 0; font: var(--mat-sys-title-small); color: var(--mat-sys-on-surface); }
      .intro-skills { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--df-space-2); }
      .intro-skills li { display: flex; align-items: flex-start; gap: 10px; padding: 10px 12px; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-low); font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .intro-skills mat-icon { flex: 0 0 auto; font-size: 18px; width: 18px; height: 18px; color: var(--mat-sys-primary); }
      .history-skeleton { display: flex; flex-direction: column; gap: var(--df-space-2); }
      .run-notice { margin: 0; font: var(--mat-sys-body-small); color: var(--mat-sys-error); }
      .writing-indicator { margin: 0; font: var(--mat-sys-body-small); color: var(--df-warning-fg); }
      .nav-card { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; padding: var(--df-space-2) var(--df-space-3); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-low); }
      .nav-label { font: var(--mat-sys-label-large); }
      .nav-url { font-family: ui-monospace, monospace; font-size: 11px; color: var(--mat-sys-on-surface-variant); overflow-wrap: anywhere; }
      .bubble { padding: var(--df-space-2) var(--df-space-3); border-radius: var(--df-radius-md); max-width: 92%; user-select: text; }
      .assistant-bubble { background: transparent; color: var(--mat-sys-on-surface); align-self: stretch; max-width: 100%; padding: 0; }
      .assistant-bubble.error { background: color-mix(in srgb, var(--mat-sys-error-container) 65%, var(--mat-sys-surface)); color: var(--mat-sys-on-error-container); border: 1px solid color-mix(in srgb, var(--mat-sys-error) 30%, var(--mat-sys-outline-variant)); padding: var(--df-space-2) var(--df-space-3); border-radius: var(--df-radius-md); display: flex; flex-direction: column; gap: 4px; }
      .error-detail { font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); overflow-wrap: anywhere; }
      .typing-indicator { display: inline-flex; gap: 4px; align-items: center; align-self: flex-start; padding: 8px 12px; border-radius: 999px; background: var(--mat-sys-surface-container-low); }
      .typing-inline { margin-top: var(--df-space-1); padding: 4px 0 0; background: transparent; }
      .typing-inline .dot { background: currentColor; opacity: 0.75; }
      .typing-indicator .dot { width: 6px; height: 6px; border-radius: 50%; background: var(--mat-sys-on-surface-variant); animation: chat-bounce 1.2s infinite ease-in-out; }
      .typing-indicator .dot:nth-child(2) { animation-delay: 0.15s; }
      .typing-indicator .dot:nth-child(3) { animation-delay: 0.3s; }
      @keyframes chat-bounce { 0%, 60%, 100% { transform: translateY(0); opacity: 0.5; } 30% { transform: translateY(-4px); opacity: 1; } }
      @media (prefers-reduced-motion: reduce) { .typing-indicator .dot { animation: none; opacity: 0.7; } }
      .composer-queue { display: flex; flex-wrap: wrap; gap: 6px; padding: var(--df-space-2) var(--drawer-pad); border-top: 1px solid var(--mat-sys-outline-variant); background: var(--mat-sys-surface-container-low); }
      .composer-queue + .composer { border-top: 0; padding-top: var(--df-space-2); }
      .queue-item { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; padding: 2px 4px 2px 8px; border-radius: 999px; background: var(--mat-sys-surface-container-high); color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-label-small); }
      .queue-item > mat-icon { font-size: 14px; width: 14px; height: 14px; }
      .queue-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 280px; }
      .queue-remove { display: inline-flex; align-items: center; justify-content: center; border: 0; background: transparent; color: inherit; padding: 4px; min-width: 32px; min-height: 32px; cursor: pointer; border-radius: 999px; }
      .queue-remove:hover { background: var(--mat-sys-surface-container-highest); }
      .queue-remove mat-icon { font-size: 16px; width: 16px; height: 16px; }
      .composer-hint { margin: 0; padding: 0 var(--drawer-pad) var(--df-space-2); color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-label-small); text-align: center; }
      .composer { display: block; padding: var(--df-space-3) var(--drawer-pad) var(--df-space-1); border-top: 1px solid var(--mat-sys-outline-variant); }
      .composer-box { display: flex; flex-direction: column; gap: var(--df-space-1); padding: var(--df-space-2) var(--df-space-2) var(--df-space-1); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-lg); background: var(--mat-sys-surface-container-lowest); transition: border-color var(--df-motion-fast) var(--df-ease-standard), box-shadow var(--df-motion-fast) var(--df-ease-standard); }
      .composer-box:focus-within { border-color: var(--mat-sys-primary); box-shadow: 0 0 0 1px var(--mat-sys-primary); }
      .composer-toolbar { display: flex; align-items: center; gap: var(--df-space-2); min-height: 36px; }
      .composer-mode { display: inline-flex; align-items: center; gap: 2px; padding: 2px; border-radius: 999px; background: var(--mat-sys-surface-container-low); flex: 0 0 auto; }
      .composer-mode button { display: inline-flex; align-items: center; justify-content: center; width: 32px; height: 32px; border: 0; border-radius: 999px; background: transparent; color: var(--mat-sys-on-surface-variant); padding: 0; cursor: pointer; }
      .composer-mode button:hover { background: var(--mat-sys-surface-container-high); color: var(--mat-sys-on-surface); }
      .composer-mode button.selected { background: var(--mat-sys-primary-container); color: var(--mat-sys-on-primary-container); }
      .composer-mode button:focus-visible { outline: var(--df-focus-ring); outline-offset: -2px; }
      .composer-mode mat-icon { font-size: 18px; width: 18px; height: 18px; }
      .send-button { width: 36px; height: 36px; min-width: 36px; flex: 0 0 auto; background: var(--mat-sys-primary); color: var(--mat-sys-on-primary); }
      .send-button:hover:not(:disabled) { background: color-mix(in srgb, var(--mat-sys-primary) 88%, var(--mat-sys-on-primary)); }
      .send-button:disabled { background: var(--mat-sys-surface-container-high); color: var(--mat-sys-on-surface-variant); }
      .send-button mat-icon { font-size: 20px; width: 20px; height: 20px; }
      .cancel-run { width: 36px; height: 36px; min-width: 36px; flex: 0 0 auto; }
      .composer textarea { width: 100%; resize: none; min-height: 44px; max-height: 140px; padding: var(--df-space-1); border: 0; background: transparent; color: var(--mat-sys-on-surface); font: var(--mat-sys-body-medium); }
      .composer textarea:focus-visible { outline: none; }
      .composer textarea::placeholder { color: var(--mat-sys-on-surface-variant); }
      .composer textarea:disabled { opacity: 0.6; }
      @media (max-width: 720px), (pointer: coarse) {
        .composer-mode button, .send-button, .cancel-run, .queue-remove { width: 44px; height: 44px; min-width: 44px; min-height: 44px; }
      }
    `,
  ],
})
export class ChatDrawerComponent {
  protected readonly chat = inject(ChatStateService);
  private readonly windows = inject(ChatWindowService);
  /** True when rendered inside the detached chat window. */
  readonly windowMode = input(false);
  /** Template-exposed shared run-error code → i18n key mapping. */
  protected readonly errorKey = chatRunErrorKey;
  private readonly dialog = inject(MatDialog);
  private readonly transloco = inject(TranslocoService);
  private readonly messageList = viewChild<ElementRef<HTMLDivElement>>('messageList');
  private readonly messageContent = viewChild<ElementRef<HTMLDivElement>>('messageContent');
  private readonly composerInput = viewChild<ElementRef<HTMLTextAreaElement>>('composerInput');

  protected readonly draft = signal('');
  protected readonly pinnedToBottom = signal(true);
  private static readonly SCROLL_PIN_THRESHOLD = 48; // eslint-disable-line @typescript-eslint/no-magic-numbers -- scroll slack in px
  protected readonly modelPickerOpen = signal(false);
  protected readonly modelDraft = signal('');
  private readonly modelFilter = signal('');
  private dirtyDialogOpen = false;

  protected readonly filteredModels = computed(() => {
    const query = this.modelFilter().trim().toLowerCase();
    const models = this.chat.modelOptions();
    if (query === '') {
      return models;
    }
    return models.filter((model) => model.id.toLowerCase().includes(query) || model.name.toLowerCase().includes(query));
  });

  protected readonly contextUsageLabel = computed(() => {
    const usage = this.chat.contextUsage();
    if (usage === null) {
      return '';
    }
    if (usage.limitTokens <= 0) {
      return '—';
    }
    const percent = (usage.usedTokens / usage.limitTokens) * PERCENT_SCALE;
    const formatted = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(percent);
    return `${formatted}%`;
  });

  protected readonly contextUsageLevel = computed(() => {
    const usage = this.chat.contextUsage();
    if (usage === null || usage.limitTokens <= 0) {
      return '';
    }
    const percent = (usage.usedTokens / usage.limitTokens) * PERCENT_SCALE;
    if (percent >= CONTEXT_CRITICAL_PERCENT) {
      return 'critical';
    }
    if (percent >= CONTEXT_WARN_PERCENT) {
      return 'warn';
    }
    return '';
  });

  protected readonly contextUsageTooltip = computed(() => {
    const usage = this.chat.contextUsage();
    if (usage === null) {
      return '';
    }
    if (usage.limitTokens <= 0) {
      return this.transloco.translate('chat.context.unavailable');
    }
    const key = usage.estimated ? 'chat.context.estimatedTooltip' : 'chat.context.tooltip';
    return this.transloco.translate(key, {
      used: formatContextTokens(usage.usedTokens),
      limit: formatContextTokens(usage.limitTokens),
    });
  });

  /** Streaming turn proxied as a ChatTurnBody-ish shape for the message UI. */
  protected readonly streaming = computed<StreamingTurn | null>(() => this.chat.streaming());
  protected readonly liveBlocks = computed(() => groupTurnParts(this.streaming()?.parts ?? []));

  constructor() {
    const destroyRef = inject(DestroyRef);
    const document = inject(DOCUMENT);
    const onKeydown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        this.onEscape();
      }
    };
    document.addEventListener('keydown', onKeydown, true);
    destroyRef.onDestroy(() => document.removeEventListener('keydown', onKeydown, true));

    let wasOpen = false;
    effect(() => {
      const open = this.chat.drawerOpen();
      const count = this.chat.turns().length;
      const running = this.chat.running();
      if (open && !wasOpen) {
        this.pinnedToBottom.set(true);
      }
      wasOpen = open;
      if (open && (count > 0 || running)) {
        queueMicrotask(() => this.scrollToBottom());
      }
    });

    effect(() => {
      const target = this.chat.dirtyTarget();
      if (target !== null && !this.dirtyDialogOpen) {
        void this.openDirtyTargetDialog(target);
      }
    });

    // A question card is the only actionable part of the run; bring it into
    // view even when the user had scrolled up while reading earlier messages.
    effect(() => {
      const question = this.chat.question();
      if (question === null || !this.chat.drawerOpen()) {
        return;
      }
      this.pinnedToBottom.set(true);
      queueMicrotask(() => this.scrollToBottom());
    });

    // If the saved chat model disappeared, open the picker immediately and keep
    // the composer blocked until a valid model is chosen.
    effect(() => {
      if (this.chat.drawerOpen() && this.chat.chatModelUnavailable() && !this.modelPickerOpen()) {
        this.toggleModelPicker();
      }
    });

    // Follow the stream: the turn count only changes when a message starts or
    // ends, so the transcript also has to react to each content/tool delta.
    effect(() => {
      const live = this.chat.streaming();
      if (!this.chat.drawerOpen() || live === null) {
        return;
      }
      const content = live.content;
      const tools = live.tools?.length ?? 0;
      if (content.length === 0 && tools === 0) {
        return;
      }
      if (this.pinnedToBottom()) {
        queueMicrotask(() => this.scrollToBottom());
      }
    });

    // Content grows after the signal effect (Markdown rendering, a wrapped
    // line, a tool chip, or a loaded image). Observe the transcript content
    // itself so the viewport follows every height change while the user is
    // pinned to the bottom.
    effect((onCleanup) => {
      const element = this.messageContent()?.nativeElement;
      if (element === undefined || typeof ResizeObserver === 'undefined') {
        return;
      }
      const observer = new ResizeObserver(() => {
        if (this.chat.drawerOpen() && this.pinnedToBottom()) {
          this.scrollToBottom();
        }
      });
      observer.observe(element);
      onCleanup(() => observer.disconnect());
    });
  }

  protected setChatMode(mode: ChatModePreference): void {
    this.chat.setChatMode(mode);
  }

  protected async openDirtyTargetDialog(target: DirtyTargetPrompt): Promise<void> {
    this.dirtyDialogOpen = true;
    try {
      const ref = this.dialog.open<DirtyTargetDialogComponent, { adrTitle?: string }, DirtyTargetDialogResult>(DirtyTargetDialogComponent, {
        width: '460px',
        data: { adrTitle: target.adrTitle },
        disableClose: true,
      });
      const result = await firstValueFrom(ref.afterClosed());
      await this.chat.resolveDirtyTarget(result === 'save' ? 'save' : 'decline');
    } finally {
      this.dirtyDialogOpen = false;
    }
  }

  protected popOut(): void {
    if (this.windowMode() || this.chat.running()) {
      return;
    }
    if (this.windows.openPopout()) {
      this.chat.close();
    }
  }

  protected async dockBack(): Promise<void> {
    if (!this.windowMode() || this.chat.running()) {
      return;
    }
    await this.windows.dockBackToHost();
  }

  protected closeDrawer(): void {
    if (this.windowMode()) {
      if (this.chat.running()) {
        return;
      }
      this.windows.closePopout();
      return;
    }
    this.chat.close();
  }

  protected toggleModelPicker(): void {
    const open = !this.modelPickerOpen();
    this.modelPickerOpen.set(open);
    if (!open) {
      return;
    }
    this.chat.modelNotice.set(null);
    this.modelDraft.set(this.chat.headerModel() ?? '');
    this.modelFilter.set('');
    void this.chat.refreshModelOptions();
  }

  protected onModelInput(event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.modelDraft.set(value);
    this.modelFilter.set(value);
  }

  protected async applyModel(): Promise<void> {
    const model = this.modelDraft().trim();
    if (model === '') {
      return;
    }
    if (await this.chat.setChatModel(model)) {
      this.modelDraft.set(model);
      this.modelPickerOpen.set(false);
    }
  }

  protected async selectModel(modelId: string): Promise<void> {
    this.modelDraft.set(modelId);
    if (await this.chat.setChatModel(modelId)) {
      this.modelPickerOpen.set(false);
    }
  }

  protected send(): void {
    if (this.chat.running() || this.chat.chatModelUnavailable()) {
      return;
    }
    const message = this.draft().trim();
    if (message === '') {
      return;
    }
    this.clearComposer();
    this.focusComposer();
    void this.chat.send(message);
  }

  /** Ctrl/Cmd+Enter queues while a run is active; idle messages send at once. */
  protected queue(): void {
    if (this.chat.chatModelUnavailable()) {
      return;
    }
    const message = this.draft().trim();
    if (message === '') {
      return;
    }
    if (this.chat.queueMessage(message) === 'full') {
      return;
    }
    this.clearComposer();
    this.focusComposer();
  }

  protected removeQueued(index: number): void {
    this.chat.removeQueued(index);
  }

  /**
   * Clears both the signal and the native textarea. Angular may not run change
   * detection between typing and Enter, so clearing only the signal can leave
   * the model bound at "" and the DOM value unchanged; the next keystroke would
   * then append to the sent message.
   */
  private clearComposer(): void {
    const input = this.composerInput()?.nativeElement;
    if (input !== undefined) {
      input.value = '';
    }
    this.draft.set('');
  }

  private focusComposer(): void {
    this.composerInput()?.nativeElement.focus();
  }

  protected onEscape(): void {
    if (this.dialog.openDialogs.length > 0 || this.windowMode()) {
      return;
    }
    if (this.chat.drawerOpen()) {
      this.chat.close();
    }
  }

  protected onKeydown(event: KeyboardEvent): void {
    if (event.key !== 'Enter') {
      return;
    }
    this.onEnter(event);
  }

  protected onEnter(event: Event): void {
    const keyboard = event as KeyboardEvent;
    if (keyboard.ctrlKey || keyboard.metaKey) {
      event.preventDefault();
      this.queue();
      return;
    }
    if (keyboard.shiftKey) {
      return;
    }
    event.preventDefault();
    this.send();
  }

  protected async clearConversation(): Promise<void> {
    const pending = this.chat.pendingChangeCount();
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '420px',
      data: {
        titleKey: 'chat.clearTitle',
        messageKey: 'chat.change.clearKeepsConfirm',
        messageParams: { count: pending },
        confirmKey: 'chat.clear',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (!confirmed) {
      return;
    }
    await this.chat.clear();
  }

  protected onScroll(): void {
    const element = this.messageList()?.nativeElement;
    if (element === undefined) {
      return;
    }
    this.pinnedToBottom.set(element.scrollHeight - element.scrollTop - element.clientHeight < ChatDrawerComponent.SCROLL_PIN_THRESHOLD);
  }

  private scrollToBottom(): void {
    const element = this.messageList()?.nativeElement;
    if (element !== undefined && this.pinnedToBottom()) {
      element.scrollTop = element.scrollHeight;
    }
  }
}
