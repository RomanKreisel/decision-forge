import { Component, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { TranslocoPipe } from '@jsverse/transloco';

/** One read-only server-owned prompt passed to the dialog. */
export interface ServerPrompt {
  id: string;
  content: string;
}

/** Read-only viewer for the built-in and fixed AI prompts. */
@Component({
  selector: 'df-builtin-prompts-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'settings.serverPromptsTitle' | transloco }}</h2>
    <mat-dialog-content class="prompt-dialog">
      <p class="hint">{{ 'settings.serverPromptsHint' | transloco }}</p>
      @for (prompt of data; track prompt.id) {
        <section class="prompt">
          <h3>{{ ('settings.serverPrompts.' + prompt.id) | transloco }}</h3>
          <pre>{{ prompt.content }}</pre>
        </section>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" [mat-dialog-close]="true">{{ 'settings.serverPromptsClose' | transloco }}</button>
    </mat-dialog-actions>
  `,
  styles: [
    `
      .prompt-dialog { display: flex; flex-direction: column; gap: 18px; max-height: 70vh; }
      .prompt-dialog .hint { margin: 0; }
      .prompt h3 { margin: 0 0 6px; font: var(--mat-sys-title-small); }
      .prompt pre {
        margin: 0;
        padding: 12px;
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-surface-container);
        color: var(--mat-sys-on-surface);
        white-space: pre-wrap;
        overflow-wrap: anywhere;
        font-family: ui-monospace, monospace;
        font-size: 12px;
        line-height: 1.5;
      }
    `,
  ],
})
export class BuiltinPromptsDialogComponent {
  readonly data = inject<ServerPrompt[]>(MAT_DIALOG_DATA);
}
