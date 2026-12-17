import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { labelClass } from '../label-style';

/**
 * One project-defined label: a deterministic color dot plus the label name.
 * Projected content (for example a count or a remove button) stays inside the
 * same pill, so every surface renders the label as one unit.
 */
@Component({
  selector: 'df-label-chip',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span [class]="chipClass()" [attr.title]="tooltip() || null">
      <span class="df-label-chip__dot" aria-hidden="true"></span>
      <span class="df-label-chip__name">{{ name() }}</span>
      <ng-content />
    </span>
  `,
})
export class LabelChipComponent {
  readonly name = input.required<string>();
  readonly tooltip = input<string>('');
  readonly chipClass = computed(() => labelClass(this.name()));
}
