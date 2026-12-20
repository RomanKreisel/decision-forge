import { Component, input } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';
import type { Finding } from '../../core/model/adr.model';

@Component({
  selector: 'df-lint-findings',
  standalone: true,
  imports: [TranslocoPipe],
  template: `
    @for (finding of findings(); track finding) {
      <div
        class="lint-finding"
        tabindex="-1"
        [class.lint-error]="finding.severity === 'error'"
        [class.lint-warning]="finding.severity === 'warning'"
        [attr.role]="finding.severity === 'error' ? 'alert' : undefined"
      >
        @if (targetCodes.has(finding.code)) {
          {{ 'adr.form.lint.' + finding.code | transloco: { target: finding.target } }}
        } @else {
          {{ 'adr.form.lint.' + finding.code | transloco }}
        }
      </div>
    }
  `,
  styles: [
    `
      .lint-finding {
        font-size: 12px;
        line-height: 1.4;
        margin: 0;
      }
      .lint-error {
        color: var(--mat-sys-error);
      }
      .lint-warning {
        color: var(--df-warning-fg);
      }
    `,
  ],
})
export class LintFindingsComponent {
  readonly findings = input<Finding[]>([]);
  readonly targetCodes = new Set([
    'bodyLinkTargetNotFound',
    'bodyLinkNotRelative',
    'bodyLinkUsesHttpAdrUrl',
    'bodyLinkAmbiguousAdrUrl',
    'attachmentTargetNotFound',
    'attachmentCrossAdr',
    'attachmentOwnerNotFound',
    'attachmentUnreferenced',
  ]);
}
