import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { TranslocoPipe } from '@jsverse/transloco';

export interface TextInputDialogData {
  titleKey: string;
  labelKey: string;
  hintKey?: string;
  confirmKey: string;
  initialValue?: string;
}

/** A small localized single-field dialog used for renames and alt text. */
@Component({
  selector: 'df-text-input-dialog',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, MatFormFieldModule, MatInputModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ data.titleKey | transloco }}</h2>
    <mat-dialog-content>
      <mat-form-field appearance="outline" class="full-width">
        <mat-label>{{ data.labelKey | transloco }}</mat-label>
        <input
          matInput
          class="text-input-dialog-field"
          [value]="value()"
          [attr.aria-label]="data.labelKey | transloco"
          (input)="setValue($event)"
          (keydown.enter)="submit()"
        />
        @if (data.hintKey) {
          <mat-hint>{{ data.hintKey | transloco }}</mat-hint>
        }
      </mat-form-field>
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" [mat-dialog-close]="undefined">{{ 'adr.form.cancel' | transloco }}</button>
      <button mat-flat-button color="primary" type="button" (click)="submit()" [disabled]="value().trim() === ''">
        {{ data.confirmKey | transloco }}
      </button>
    </mat-dialog-actions>
  `,
  styles: ['.full-width { width: 100%; }'],
})
export class TextInputDialogComponent {
  readonly data = inject<TextInputDialogData>(MAT_DIALOG_DATA);
  private readonly dialogRef = inject(MatDialogRef<TextInputDialogComponent>);
  readonly value = signal(this.data.initialValue ?? '');

  setValue(event: Event): void {
    this.value.set((event.target as HTMLInputElement).value);
  }

  submit(): void {
    const next = this.value().trim();
    if (next !== '') {
      this.dialogRef.close(next);
    }
  }
}
