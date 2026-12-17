import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * Shared shell for AI-generated reading surfaces (semantic-search answers and
 * the single-ADR preview). Styling is deliberately one component so both
 * surfaces stay visually identical and share the persisted collapse state.
 */
@Component({
  selector: 'df-ai-answer-card',
  standalone: true,
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <article class="answer-card" [class.collapsed]="collapsed()" data-testid="ai-answer-card">
      <header class="answer-head">
        <button
          type="button"
          class="answer-toggle"
          (click)="toggled.emit()"
          [attr.aria-expanded]="!collapsed()"
          [attr.data-testid]="'ai-answer-toggle'"
        >
          <mat-icon aria-hidden="true">{{ collapsed() ? 'expand_more' : 'expand_less' }}</mat-icon>
          <span class="answer-title">{{ title() }}</span>
        </button>
        <span class="answer-badge">
          <mat-icon aria-hidden="true">auto_awesome</mat-icon>
          {{ badge() }}
        </span>
      </header>
      @if (!collapsed()) {
        <div class="answer-body"><ng-content /></div>
        @if (grounded(); as note) {
          <p class="answer-grounded">{{ note }}</p>
        }
      }
    </article>
  `,
  styles: [
    `
      :host {
        display: block;
      }
      .answer-card {
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-md);
        background: var(--mat-sys-surface-container-lowest);
        padding: var(--df-space-3);
        margin-bottom: var(--df-space-3);
      }
      .answer-card.collapsed {
        padding-bottom: var(--df-space-2);
      }
      .answer-head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--df-space-2);
        flex-wrap: wrap;
      }
      .answer-toggle {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        border: 0;
        background: transparent;
        color: inherit;
        padding: 0;
        cursor: pointer;
        text-align: left;
      }
      .answer-toggle:focus-visible {
        outline: 2px solid var(--mat-sys-primary);
        outline-offset: 2px;
        border-radius: var(--df-radius-sm);
      }
      .answer-toggle mat-icon {
        font-size: 18px;
        width: 18px;
        height: 18px;
        color: var(--mat-sys-on-surface-variant);
      }
      .answer-title {
        font: var(--mat-sys-title-small);
      }
      .answer-badge {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        font: var(--mat-sys-label-small);
        letter-spacing: 0.04em;
        text-transform: uppercase;
        color: var(--mat-sys-primary);
      }
      .answer-badge mat-icon {
        font-size: 16px;
        width: 16px;
        height: 16px;
      }
      .answer-body {
        margin-top: var(--df-space-2);
      }
      .answer-grounded {
        margin: var(--df-space-2) 0 0;
        font: var(--mat-sys-label-small);
        color: var(--mat-sys-on-surface-variant);
      }
    `,
  ],
})
export class AiAnswerCardComponent {
  readonly title = input.required<string>();
  readonly badge = input.required<string>();
  readonly grounded = input<string | null>(null);
  readonly collapsed = input(false);
  readonly toggled = output<void>();
}
