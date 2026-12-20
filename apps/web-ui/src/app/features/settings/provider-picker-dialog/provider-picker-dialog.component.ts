import { Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule, MatDialogRef, MAT_DIALOG_DATA } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import type { AiProviderDescriptor } from '../../../core/model/config.model';

export interface ProviderPickerResult {
  provider: string;
  plan: string;
}

export interface ProviderPickerData {
  providers: AiProviderDescriptor[];
}

/**
 * First-enable (and legacy-config repair) picker. It only stages a choice; the
 * caller updates the form state and the normal Save action persists it.
 */
@Component({
  selector: 'df-provider-picker-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, MatFormFieldModule, MatSelectModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'settings.providerPickerTitle' | transloco }}</h2>
    <mat-dialog-content>
      <p class="hint">{{ 'settings.providerPickerHint' | transloco }}</p>
      <div class="provider-options" role="radiogroup" [attr.aria-label]="'settings.aiProviderLabel' | transloco">
        @for (provider of options(); track provider.id) {
          <button
            type="button"
            class="provider-option"
            [class.selected]="provider.id === selected()"
            [attr.data-provider]="provider.id"
            role="radio"
            [attr.aria-checked]="provider.id === selected()"
            (click)="select(provider.id)"
          >
            <strong>{{ providerLabel(provider) }}</strong>
          </button>
        }
      </div>
      @if (selectedDescriptor(); as descriptor) {
        @if (plans().length > 0) {
          <mat-form-field appearance="outline" class="plan-field" subscriptSizing="dynamic">
            <mat-label>{{ 'settings.opencodePlanLabel' | transloco }}</mat-label>
            <mat-select class="opencode-plan" [value]="plan()" (selectionChange)="plan.set($event.value)">
              @for (option of plans(); track option) {
                <mat-option [value]="option">{{ planLabel(descriptor, option) }}</mat-option>
              }
            </mat-select>
            <mat-hint>{{ 'settings.opencodePlanHint' | transloco }}</mat-hint>
          </mat-form-field>
        }
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" class="provider-picker-cancel" (click)="cancel()">
        {{ 'settings.providerPickerCancel' | transloco }}
      </button>
      <button mat-flat-button color="primary" type="button" class="provider-picker-confirm" (click)="confirm()">
        {{ 'settings.providerPickerConfirm' | transloco }}
      </button>
    </mat-dialog-actions>
  `,
  styles: [
    `
      .provider-options { display: flex; gap: var(--df-space-3, 12px); flex-wrap: wrap; margin: 12px 0; }
      .provider-option { flex: 1 1 180px; padding: 16px; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md, 12px); background: var(--mat-sys-surface); color: var(--mat-sys-on-surface); cursor: pointer; text-align: left; }
      .provider-option.selected { border-color: var(--mat-sys-primary); box-shadow: 0 0 0 1px var(--mat-sys-primary) inset; }
      .plan-field { width: 100%; }
    `,
  ],
})
export class ProviderPickerDialogComponent {
  private readonly ref = inject(MatDialogRef) as MatDialogRef<ProviderPickerDialogComponent, ProviderPickerResult | undefined>;
  private readonly transloco = inject(TranslocoService);
  readonly data = inject<ProviderPickerData>(MAT_DIALOG_DATA);

  readonly options = computed(() => this.data.providers.filter(provider => provider.selectable));
  readonly selected = signal<string>(this.options()[0]?.id ?? '');
  readonly selectedDescriptor = computed(() =>
    this.options().find(provider => provider.id === this.selected()),
  );
  readonly plans = computed(() => this.selectedDescriptor()?.plans ?? []);
  readonly plan = signal<string>(this.defaultPlanFor(this.selected()));

  select(providerID: string): void {
    this.selected.set(providerID);
    this.plan.set(this.defaultPlanFor(providerID));
  }

  providerLabel(provider: AiProviderDescriptor): string {
    return provider.labelKey ? this.transloco.translate(provider.labelKey) : provider.id;
  }

  planLabel(descriptor: AiProviderDescriptor, plan: string): string {
    const key = descriptor.planLabelKeys?.[plan];
    return key ? this.transloco.translate(key) : plan;
  }

  confirm(): void {
    this.ref.close({ provider: this.selected(), plan: this.plan() });
  }

  cancel(): void {
    this.ref.close(undefined);
  }

  private defaultPlanFor(providerID: string): string {
    const descriptor = this.options().find(provider => provider.id === providerID);
    if (!descriptor) {
      return '';
    }
    const plans = descriptor.plans ?? [];
    if (descriptor.defaultPlan && plans.includes(descriptor.defaultPlan)) {
      return descriptor.defaultPlan;
    }
    return plans[0] ?? '';
  }
}
