import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { MatIconModule } from '@angular/material/icon';
import { MatTooltipModule } from '@angular/material/tooltip';
import { TranslocoPipe } from '@jsverse/transloco';
import { ChatStateService, chatToolKey, chatToolObject } from './chat-state.service';
import { parseAdrReference } from '../../core/adr-reference';
import type { ChatToolEntry } from './chat-timeline';

const SECONDS_PER_MINUTE = 60;
const MILLISECONDS_PER_SECOND = 1000;
const CLOCK_PAD = 2;

function formatElapsed(seconds: number): string {
  if (seconds < SECONDS_PER_MINUTE) {
    return `${seconds}s`;
  }
  const minutes = Math.floor(seconds / SECONDS_PER_MINUTE);
  const remainder = String(seconds % SECONDS_PER_MINUTE).padStart(CLOCK_PAD, '0');
  return `${minutes}m ${remainder}s`;
}

function formatElapsedMs(milliseconds: number): string {
  return formatElapsed(Math.round(milliseconds / MILLISECONDS_PER_SECOND));
}

/**
 * One run of consecutive tool calls. The group collapses from the first call so
 * even a single tool stays compact; the header shows only the call count and a
 * live timer while the run is active. A group with a failed call opens by
 * default, and the failed chip expands into a bordered error panel.
 */
@Component({
  selector: 'df-chat-tool-group',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [NgTemplateOutlet, MatIconModule, MatTooltipModule, TranslocoPipe],
  host: { class: 'chat-tool-group-host' },
  template: `
    <div class="tool-group" [class.failed]="failureCount() > 0" data-testid="chat-tool-group">
      <button
        type="button"
        class="tool-group-toggle"
        (click)="toggle()"
        [attr.aria-expanded]="expanded()"
        data-testid="chat-tool-group-toggle"
      >
        <mat-icon aria-hidden="true">{{ expanded() ? 'expand_more' : 'chevron_right' }}</mat-icon>
        <span class="tool-group-label">{{ groupLabelKey() | transloco: { count: entries().length } }}</span>
        @if (groupElapsed(); as timer) {
          <span class="tool-group-timer" data-testid="chat-tool-group-timer">· {{ timer }}</span>
        }
        @if (failureCount() > 0) {
          <mat-icon class="tool-group-failure" aria-hidden="true">error_outline</mat-icon>
        }
      </button>
      @if (expanded()) {
        <div class="tool-group-body">
          @for (entry of entries(); track entry.index) {
            <ng-container *ngTemplateOutlet="chip; context: { $implicit: entry }"></ng-container>
          }
        </div>
      }
    </div>

    <ng-template #label let-tool>
      @if (chatToolObject(tool.summary); as object) {
        <span class="chip-label">
          {{ 'chat.tool.withObject' | transloco: { verb: chatToolKey(tool.name) | transloco, object: object } }}
        </span>
      } @else {
        <span class="chip-label">{{ chatToolKey(tool.name) | transloco }}</span>
      }
    </ng-template>

    <ng-template #chip let-entry>
      @if (entry.part.tool; as tool) {
        <div class="tool-call">
          <div class="tool-chip" [class.failed]="!tool.ok" data-testid="chat-tool-chip">
            <mat-icon aria-hidden="true">{{ tool.ok ? 'work_outline' : 'error_outline' }}</mat-icon>
            @if (hasDetails(tool)) {
              <button
                type="button"
                class="chip-button"
                (click)="toggleDetails(entry.index)"
                [attr.aria-expanded]="expandedDetails() === entry.index"
              >
                <ng-container *ngTemplateOutlet="label; context: { $implicit: tool }"></ng-container>
                <mat-icon class="chip-caret" aria-hidden="true">{{ expandedDetails() === entry.index ? 'expand_more' : 'chevron_right' }}</mat-icon>
              </button>
            } @else {
              <ng-container *ngTemplateOutlet="label; context: { $implicit: tool }"></ng-container>
            }
            @if (toolElapsed(entry); as timer) {
              <span class="tool-chip-timer" data-testid="chat-tool-timer">{{ timer }}</span>
            }
          </div>
          @if (expandedDetails() === entry.index) {
            @if (!tool.ok && tool.error) {
              <div class="tool-error-panel" role="alert" data-testid="chat-tool-error">
                <span class="tool-error-title">{{ 'chat.tool.failed' | transloco }}</span>
                <p>{{ tool.error }}</p>
              </div>
            }
            @if (tool.detail) {
              <div class="tool-detail-panel" data-testid="chat-tool-detail">
                <span class="tool-detail-title">{{ 'chat.tool.details' | transloco }}</span>
                <p>{{ tool.detail }}</p>
              </div>
            }
            @if (tool.results?.length) {
              <ul class="tool-results" data-testid="chat-tool-results">
                @for (result of tool.results; track result.reference) {
                  <li>
                    @if (adrTarget(result.reference); as uuid) {
                      <button
                        type="button"
                        class="result-title result-link"
                        (click)="chat.openAdr(uuid)"
                        [matTooltip]="result.reference"
                        data-testid="chat-tool-result-link"
                      >{{ result.title }}</button>
                    } @else {
                      <span class="result-title">{{ result.title }}</span>
                    }
                    @if (result.score) { <span class="result-score">{{ result.score }}</span> }
                    @if (result.snippet) { <span class="result-snippet">{{ result.snippet }}</span> }
                  </li>
                }
              </ul>
            }
          }
        </div>
      }
    </ng-template>
  `,
  styles: [
    `
      :host { display: contents; }
      .tool-group { display: flex; flex-direction: column; gap: 4px; align-self: stretch; min-width: 0; }
      .tool-group-toggle { display: flex; align-items: center; gap: 6px; align-self: flex-start; max-width: 100%; padding: 4px 10px 4px 6px; border: 1px solid var(--mat-sys-outline-variant); border-radius: 999px; background: var(--mat-sys-surface-container-low); color: var(--mat-sys-on-surface-variant); cursor: pointer; }
      .tool-group-toggle:hover { background: var(--mat-sys-surface-container-high); }
      .tool-group-toggle:focus-visible { outline: var(--df-focus-ring); }
      .tool-group-toggle mat-icon { flex: 0 0 auto; font-size: 18px; width: 18px; height: 18px; }
      .tool-group-label { font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); white-space: nowrap; }
      .tool-group-timer { font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); white-space: nowrap; font-variant-numeric: tabular-nums; }
      .tool-group.failed .tool-group-toggle { border-color: color-mix(in srgb, var(--mat-sys-error) 45%, var(--mat-sys-outline-variant)); }
      .tool-group-failure { color: var(--mat-sys-error); }
      .tool-group-body { display: flex; flex-direction: column; gap: 4px; margin-left: 8px; padding-left: 10px; border-left: 2px solid var(--mat-sys-outline-variant); }
      .tool-call { display: flex; flex-direction: column; gap: 4px; align-self: flex-start; max-width: 100%; min-width: 0; }
      .tool-chip { display: inline-flex; align-items: center; gap: 4px; align-self: flex-start; padding: 4px 8px; border: 0; border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-low); max-width: 100%; }
      .tool-chip.failed { border: 1px solid color-mix(in srgb, var(--mat-sys-error) 40%, transparent); background: color-mix(in srgb, var(--mat-sys-error-container) 45%, transparent); }
      .tool-chip mat-icon { flex: 0 0 auto; font-size: 16px; width: 16px; height: 16px; color: var(--mat-sys-on-surface-variant); }
      .tool-chip.failed mat-icon { color: var(--mat-sys-error); }
      .chip-button { display: inline-flex; align-items: center; gap: 2px; border: 0; background: transparent; padding: 0; cursor: pointer; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface); min-width: 0; text-align: left; }
      .tool-chip.failed .chip-button { color: var(--mat-sys-on-error-container); }
      .chip-caret { color: var(--mat-sys-on-surface-variant); }
      .chip-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .tool-chip-timer { flex: 0 0 auto; margin-left: 2px; font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); font-variant-numeric: tabular-nums; }
      .tool-error-panel { display: flex; flex-direction: column; gap: 2px; padding: var(--df-space-2); border: 1px solid color-mix(in srgb, var(--mat-sys-error) 50%, var(--mat-sys-outline-variant)); border-radius: var(--df-radius-sm); background: color-mix(in srgb, var(--mat-sys-error-container) 45%, transparent); }
      .tool-error-title { font: var(--mat-sys-label-small); color: var(--mat-sys-error); text-transform: uppercase; letter-spacing: 0.04em; }
      .tool-error-panel p { margin: 0; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface); overflow-wrap: anywhere; }
      .tool-detail-panel { display: flex; flex-direction: column; gap: 2px; padding: var(--df-space-2); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-lowest); }
      .tool-detail-title { font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); text-transform: uppercase; letter-spacing: 0.04em; }
      .tool-detail-panel p { margin: 0; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface); white-space: pre-wrap; overflow-wrap: anywhere; }
      .tool-results { margin: 0; padding-left: 1.2em; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); display: flex; flex-direction: column; gap: 4px; }
      .tool-results .result-title { color: var(--mat-sys-on-surface); font-weight: 500; }
      .tool-results .result-link { border: 0; background: transparent; padding: 0; font: inherit; font-weight: 500; color: var(--mat-sys-primary); text-decoration: underline; cursor: pointer; text-align: left; }
      .tool-results .result-link:hover { color: var(--mat-sys-on-surface); }
      .tool-results .result-score { margin-left: 6px; font-family: ui-monospace, monospace; font-size: 11px; }
      .tool-results .result-snippet { display: block; overflow-wrap: anywhere; }
    `,
  ],
})
export class ChatToolGroupComponent {
  readonly entries = input.required<ChatToolEntry[]>();
  readonly running = input(false);

  protected readonly chat = inject(ChatStateService);
  protected readonly chatToolKey = chatToolKey;
  protected readonly chatToolObject = chatToolObject;
  protected readonly adrTarget = (reference: string): string | null => parseAdrReference(reference)?.uuid ?? null;
  protected readonly expandedDetails = signal<number | null>(null);
  private readonly expandedOverride = signal<boolean | null>(null);
  private readonly now = signal(Date.now());
  private readonly toolStartTimes = new Map<number, number>();

  protected readonly failureCount = computed(() => this.entries().filter((entry) => entry.part.tool?.ok === false).length);
  protected readonly expanded = computed(() => this.expandedOverride() ?? this.failureCount() > 0);
  protected readonly groupLabelKey = computed(() => (this.entries().length === 1 ? 'chat.tool.groupOne' : 'chat.tool.group'));

  protected readonly groupElapsed = computed(() => {
    const entries = this.entries();
    let total = 0;
    let hasTiming = false;
    for (const entry of entries) {
      const tool = entry.part.tool;
      if (tool === undefined || tool === null) {
        continue;
      }
      if (tool.durationMs !== undefined) {
        total += tool.durationMs;
        hasTiming = true;
        continue;
      }
      const start = this.toolStartTimes.get(entry.index);
      if (start !== undefined) {
        total += Math.max(0, this.now() - start);
        hasTiming = true;
      }
    }
    return hasTiming ? formatElapsedMs(total) : '';
  });

  constructor() {
    effect((onCleanup) => {
      const entries = this.entries();
      const running = this.running();
      if (!running || entries.length === 0) {
        this.now.set(Date.now());
        return;
      }
      for (const entry of entries) {
        if (entry.part.tool && entry.part.tool.durationMs === undefined && !this.toolStartTimes.has(entry.index)) {
          this.toolStartTimes.set(entry.index, Date.now());
        }
      }
      if (entries.every((entry) => entry.part.tool?.durationMs !== undefined)) {
        this.now.set(Date.now());
        return;
      }
      const tick = (): void => this.now.set(Date.now());
      tick();
      const timer = setInterval(tick, MILLISECONDS_PER_SECOND);
      onCleanup(() => clearInterval(timer));
    });
  }

  protected toolElapsed(entry: ChatToolEntry): string {
    const tool = entry.part.tool;
    if (tool === undefined || tool === null) {
      return '';
    }
    if (tool.durationMs !== undefined) {
      return formatElapsedMs(tool.durationMs);
    }
    const start = this.toolStartTimes.get(entry.index);
    if (start === undefined) {
      return '';
    }
    return formatElapsedMs(this.now() - start);
  }

  protected hasDetails(tool: NonNullable<ChatToolEntry['part']['tool']>): boolean {
    return (!tool.ok && Boolean(tool.error)) || Boolean(tool.detail) || Boolean(tool.results?.length);
  }

  protected toggle(): void {
    this.expandedOverride.set(!this.expanded());
  }

  protected toggleDetails(index: number): void {
    this.expandedDetails.update((current) => (current === index ? null : index));
  }
}
