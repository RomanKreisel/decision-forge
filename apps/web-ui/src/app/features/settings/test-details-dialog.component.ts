import { Component, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { TranslocoPipe } from '@jsverse/transloco';
import type { AiTestResult } from '../../core/model/config.model';

export interface TestDetailsData {
  mode: 'credentials' | 'completion';
  result: AiTestResult;
}

/** Sanitized connection-test diagnostics. The API already removes key material. */
@Component({
  selector: 'df-test-details-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'settings.testDetailsTitle' | transloco }}</h2>
    <mat-dialog-content>
      <dl class="test-detail-grid">
        <dt>{{ 'settings.testDetailMode' | transloco }}</dt>
        <dd>{{ data.mode }}</dd>
        <dt>{{ 'settings.testDetailStatus' | transloco }}</dt>
        <dd>{{ data.result.ok ? 'OK' : data.result.code || 'error' }}</dd>
        <dt>{{ 'settings.testDetailProvider' | transloco }}</dt>
        <dd>{{ data.result.provider }} · {{ data.result.plan || '—' }}</dd>
        <dt>{{ 'settings.testDetailModel' | transloco }}</dt>
        <dd>{{ data.result.model || '—' }}</dd>
        <dt>{{ 'settings.testDetailLatency' | transloco }}</dt>
        <dd>{{ data.result.latencyMs }} ms</dd>
      </dl>
      @if (data.result.message) {
        <p class="detail-message">{{ data.result.message }}</p>
      }
      @if (data.result.detail) {
        <pre class="detail-text">{{ data.result.detail }}</pre>
      } @else {
        <p class="hint">{{ 'settings.testDetailNoDetails' | transloco }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-flat-button type="button" (click)="close()">{{ 'settings.testDetailsClose' | transloco }}</button>
    </mat-dialog-actions>
  `,
  styles: [
    `
      .test-detail-grid { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0; }
      .test-detail-grid dt { font-weight: 600; }
      .test-detail-grid dd { margin: 0; font-family: ui-monospace, monospace; }
      .detail-message { margin: 16px 0 8px; }
      .detail-text { max-height: 40vh; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; padding: 12px; border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container); font: var(--mat-sys-body-small); }
    `,
  ],
})
export class TestDetailsDialogComponent {
  readonly data = inject<TestDetailsData>(MAT_DIALOG_DATA);
  private readonly ref = inject(MatDialogRef) as MatDialogRef<TestDetailsDialogComponent>;

  close(): void {
    this.ref.close();
  }
}
