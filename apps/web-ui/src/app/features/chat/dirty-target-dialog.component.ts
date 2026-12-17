import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { TranslocoPipe } from '@jsverse/transloco';

export interface DirtyTargetDialogData {
  adrTitle?: string;
}

export type DirtyTargetDialogResult = 'save' | 'decline';

/**
 * The run paused because a change set targets the open, unsaved ADR. Saving
 * writes the form first and tells the tool to re-read and retry; cancelling
 * declines the whole change set.
 */
@Component({
  selector: 'df-dirty-target-dialog',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'chat.dirtyTarget.title' | transloco }}</h2>
    <mat-dialog-content>
      <p>{{ 'chat.dirtyTarget.message' | transloco: { title: data.adrTitle || '' } }}</p>
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" [mat-dialog-close]="'decline'" data-testid="dirty-target-cancel">
        {{ 'chat.dirtyTarget.cancel' | transloco }}
      </button>
      <button mat-flat-button color="primary" type="button" [mat-dialog-close]="'save'" data-testid="dirty-target-save">
        {{ 'chat.dirtyTarget.save' | transloco }}
      </button>
    </mat-dialog-actions>
  `,
})
export class DirtyTargetDialogComponent {
  readonly data = inject<DirtyTargetDialogData>(MAT_DIALOG_DATA);
}
