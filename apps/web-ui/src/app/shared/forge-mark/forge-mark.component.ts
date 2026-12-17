import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * The assistant mark: a hammer striking the anvil, with the spark leaving to
 * the right, derived from the product logo.
 *
 * It appears in the top-bar toggle only; the drawer header names the assistant
 * in its heading, so the mark is not repeated there.
 *
 * Decorative only: the surrounding control supplies the accessible name.
 */
@Component({
  selector: 'df-forge-mark',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor" aria-hidden="true" focusable="false">
      <path d="M1.2 9.6 H19.6 V11.6 H15.6 L15.1 15.2 H17.6 L20.6 18.4 H3.4 L6.4 15.2 H8.9 L8.4 11.6 H3.4 Z" transform="translate(3.9 10.0) scale(0.54)" />
      <g transform="translate(10.0 10.6) rotate(216) scale(0.63)">
        <rect x="0" y="-0.85" width="13" height="1.7" rx="0.85" />
        <path d="M-1.4 -3.9 H1.4 A0.7 0.7 0 0 1 2.1 -3.2 V3.5 A0.4 0.4 0 0 1 1.7 3.9 H-1.7 A0.4 0.4 0 0 1 -2.1 3.5 V-3.2 A0.7 0.7 0 0 1 -1.4 -3.9 Z" />
      </g>
      <path d="M16.9 5.8 C17.33 9.22 17.98 9.87 21.4 10.3 C17.98 10.73 17.33 11.38 16.9 14.8 C16.47 11.38 15.82 10.73 12.4 10.3 C15.82 9.87 16.47 9.22 16.9 5.8 Z" />
    </svg>
  `,
  styles: [
    `
      :host {
        display: inline-flex;
        flex: 0 0 auto;
      }
      svg {
        display: block;
      }
    `,
  ],
})
export class ForgeMarkComponent {}
