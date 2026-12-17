import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/**
 * Shared loading placeholder (plan A5/C6/F4). Usage:
 * `<df-skeleton width="100%" height="20px" />` or `<df-skeleton [lines]="3" />`
 * Decorative only: rendered with aria-hidden and a tokenized shimmer.
 */
@Component({
  selector: 'df-skeleton',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (lineCount() > 1) {
      <div class="df-skeleton-lines" aria-hidden="true">
        @for (i of lineIndexes(); track i) {
          <span class="df-skeleton df-skeleton--text" [style.width]="i === lineCount() - 1 ? '72%' : '100%'"></span>
        }
      </div>
    } @else {
      <span
        class="df-skeleton"
        [class.df-skeleton--circle]="shape() === 'circle'"
        [class.df-skeleton--text]="shape() === 'text'"
        [style.width]="resolvedWidth()"
        [style.height]="resolvedHeight()"
        aria-hidden="true"
      ></span>
    }
  `,
  styles: [
    `
      :host {
        display: block;
      }
      .df-skeleton-lines {
        display: flex;
        flex-direction: column;
        gap: var(--df-space-2);
      }
      .df-skeleton {
        display: block;
        width: 100%;
        height: 1em;
        border-radius: var(--df-radius-sm);
        background: linear-gradient(
          90deg,
          var(--mat-sys-surface-container-highest) 25%,
          color-mix(in srgb, var(--mat-sys-surface-container-high) 55%, var(--mat-sys-surface)) 50%,
          var(--mat-sys-surface-container-highest) 75%
        );
        background-size: 200% 100%;
        /* A calm linear sweep; motion tokens are for transitions, not loops. */
        animation: df-skeleton-shimmer var(--df-skeleton-shimmer-duration, 2400ms) linear infinite;
      }
      .df-skeleton--circle {
        border-radius: 999px;
      }
      .df-skeleton--text {
        height: 0.9em;
        border-radius: 6px;
      }
      @keyframes df-skeleton-shimmer {
        0% {
          background-position: 150% 0;
        }
        100% {
          background-position: -50% 0;
        }
      }
      @media (prefers-reduced-motion: reduce) {
        .df-skeleton {
          animation: none;
          opacity: 0.72;
        }
      }
    `,
  ],
})
export class SkeletonComponent {
  readonly width = input<string>('100%');
  readonly height = input<string>('1em');
  readonly shape = input<'rect' | 'circle' | 'text'>('rect');
  readonly lines = input<number>(1);

  readonly lineCount = computed(() => Math.max(1, Math.trunc(this.lines())));
  readonly lineIndexes = computed(() => Array.from({ length: this.lineCount() }, (_, i) => i));
  readonly resolvedWidth = computed(() => (this.shape() === 'circle' ? this.height() : this.width()));
  readonly resolvedHeight = computed(() => this.height());
}
