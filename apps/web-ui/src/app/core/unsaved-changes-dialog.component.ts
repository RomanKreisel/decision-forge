import { Component } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule } from '@angular/material/dialog';
import { TranslocoPipe } from '@jsverse/transloco';

@Component({
  selector: 'df-unsaved-changes-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'adr.form.unsavedChangesTitle' | transloco }}</h2>
    <mat-dialog-content>{{ 'adr.form.unsavedChangesMessage' | transloco }}</mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button [mat-dialog-close]="'stay'">{{ 'adr.form.unsavedStay' | transloco }}</button>
      <button mat-flat-button color="primary" [mat-dialog-close]="'leave'">
        {{ 'adr.form.unsavedLeave' | transloco }}
      </button>
    </mat-dialog-actions>
  `,
})
export class UnsavedChangesDialogComponent {}
