import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
  type ElementRef,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatIconModule } from '@angular/material/icon';
import { MatTooltipModule } from '@angular/material/tooltip';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { AttachmentError, AttachmentService } from '../../../core/attachment.service';
import type { AttachmentInfo } from '../../../core/attachment.service';
import { ConfirmDialogComponent } from '../../../shared/confirm-dialog/confirm-dialog.component';
import {
  TextInputDialogComponent,
  type TextInputDialogData,
} from '../../../shared/text-input-dialog/text-input-dialog.component';

const HTTP_TOO_LARGE = 413;
const HTTP_NOT_FOUND = 404;

/**
 * Lists, uploads, inserts, replaces, renames, and deletes the attachments of
 * one ADR. Insert emits the Markdown snippet; the host form owns the cursor.
 */
@Component({
  selector: 'df-attachments-panel',
  standalone: true,
  imports: [MatButtonModule, MatIconModule, MatTooltipModule, TranslocoPipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="attachments" data-testid="attachments-panel">
      <header class="attachments-header">
        <h3>{{ 'attachments.title' | transloco }}</h3>
        <button
          mat-stroked-button
          type="button"
          data-testid="attachments-upload"
          [disabled]="busy() || adrUuid() === ''"
          [matTooltip]="adrUuid() === '' ? ('attachments.saveFirst' | transloco) : ('attachments.upload' | transloco)"
          (click)="fileInput.click()"
        >
          <mat-icon>upload</mat-icon>
          {{ 'attachments.upload' | transloco }}
        </button>
        <input #fileInput type="file" hidden multiple (change)="onUpload($event)" />
        <input #replaceInput type="file" hidden (change)="onReplace($event)" />
      </header>

      @if (adrUuid() === '') {
        <p class="attachments-empty" data-testid="attachments-save-first">{{ 'attachments.saveFirst' | transloco }}</p>
      }

      @if (error(); as key) {
        <p class="attachments-error" role="alert" data-testid="attachments-error">{{ key | transloco }}</p>
      }

      @if (loading()) {
        <p class="attachments-empty" data-testid="attachments-loading">{{ 'attachments.loading' | transloco }}</p>
      } @else if (items().length === 0) {
        <p class="attachments-empty" data-testid="attachments-empty">{{ 'attachments.empty' | transloco }}</p>
      } @else {
        <table class="attachments-table">
          <thead>
            <tr>
              <th>{{ 'attachments.name' | transloco }}</th>
              <th>{{ 'attachments.size' | transloco }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            @for (item of items(); track item.filename) {
              <tr [attr.data-testid]="'attachment-row-' + item.filename">
                <td class="name">{{ item.filename }}</td>
                <td class="size">{{ item.size }} B</td>
                <td class="actions">
                  <button
                    mat-icon-button
                    type="button"
                    [matTooltip]="'attachments.insert' | transloco"
                    [attr.aria-label]="'attachments.insert' | transloco"
                    [attr.data-testid]="'attachment-insert-' + item.filename"
                    (click)="insert(item)"
                  >
                    <mat-icon>add_link</mat-icon>
                  </button>
                  <button
                    mat-icon-button
                    type="button"
                    [matTooltip]="'attachments.replace' | transloco"
                    [attr.aria-label]="'attachments.replace' | transloco"
                    [attr.data-testid]="'attachment-replace-' + item.filename"
                    (click)="startReplace(item)"
                  >
                    <mat-icon>swap_horiz</mat-icon>
                  </button>
                  <button
                    mat-icon-button
                    type="button"
                    [matTooltip]="'attachments.rename' | transloco"
                    [attr.aria-label]="'attachments.rename' | transloco"
                    [attr.data-testid]="'attachment-rename-' + item.filename"
                    (click)="rename(item)"
                  >
                    <mat-icon>drive_file_rename_outline</mat-icon>
                  </button>
                  <button
                    mat-icon-button
                    type="button"
                    class="danger"
                    [matTooltip]="'attachments.delete' | transloco"
                    [attr.aria-label]="'attachments.delete' | transloco"
                    [attr.data-testid]="'attachment-delete-' + item.filename"
                    (click)="remove(item)"
                  >
                    <mat-icon>delete</mat-icon>
                  </button>
                </td>
              </tr>
            }
          </tbody>
        </table>
      }
    </section>
  `,
  styles: [
    `
      .attachments {
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-md, 8px);
        padding: var(--df-space-3);
        display: grid;
        gap: var(--df-space-2);
      }
      .attachments-header {
        display: flex;
        align-items: center;
        gap: var(--df-space-2);
      }
      .attachments-header h3 {
        margin: 0;
        font: var(--mat-sys-title-small);
        flex: 1;
      }
      .attachments-table {
        width: 100%;
        border-collapse: collapse;
      }
      .attachments-table th,
      .attachments-table td {
        text-align: left;
        padding: var(--df-space-1) var(--df-space-2);
        border-bottom: 1px solid var(--mat-sys-outline-variant);
      }
      .attachments-table .name {
        overflow-wrap: anywhere;
      }
      .attachments-table .size {
        white-space: nowrap;
      }
      .attachments-table .actions {
        display: flex;
        justify-content: flex-end;
        gap: 0;
      }
      .attachments-error {
        color: var(--mat-sys-error);
        margin: 0;
      }
      .attachments-empty {
        color: var(--mat-sys-on-surface-variant);
        margin: 0;
      }
      .danger {
        color: var(--mat-sys-error);
      }
    `,
  ],
})
export class AttachmentsPanelComponent {
  readonly adrUuid = input.required<string>();
  readonly insertMarkdown = output<string>();
  readonly changed = output<void>();

  private readonly attachments = inject(AttachmentService);
  private readonly replaceInput = viewChild.required<ElementRef<HTMLInputElement>>('replaceInput');

  readonly items = signal<AttachmentInfo[]>([]);
  readonly loading = signal(false);
  readonly busy = signal(false);
  readonly error = signal<string | null>(null);
  private readonly dialog = inject(MatDialog);
  private replaceTarget: AttachmentInfo | null = null;

  constructor() {
    effect(() => {
      const id = this.adrUuid();
      if (id !== '') {
        void this.load(id);
      }
    });
  }

  async load(id = this.adrUuid()): Promise<void> {
    this.loading.set(true);
    try {
      this.items.set(await this.attachments.list(id));
      this.error.set(null);
    } catch {
      this.error.set('attachments.errorLoad');
    } finally {
      this.loading.set(false);
    }
  }

  async onUpload(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = '';
    if (files.length === 0) {
      return;
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      for (const file of files) {
        await this.attachments.upload(this.adrUuid(), file);
      }
      await this.load();
      this.changed.emit();
    } catch (err) {
      this.error.set(this.errorKey(err));
    } finally {
      this.busy.set(false);
    }
  }

  startReplace(item: AttachmentInfo): void {
    this.replaceTarget = item;
    this.replaceInput().nativeElement.click();
  }

  async onReplace(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    const target = this.replaceTarget;
    this.replaceTarget = null;
    if (file === undefined || target === null) {
      return;
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.attachments.replace(this.adrUuid(), target.filename, file, target.hash);
      await this.load();
      this.changed.emit();
    } catch (err) {
      this.error.set(this.errorKey(err));
    } finally {
      this.busy.set(false);
    }
  }

  async insert(item: AttachmentInfo): Promise<void> {
    if (item.inline) {
      const fallback = item.filename.replace(/\.[^.]+$/, '');
      const alt = await this.promptText({
        titleKey: 'attachments.altTextTitle',
        labelKey: 'attachments.altTextLabel',
        hintKey: 'attachments.altTextHint',
        confirmKey: 'attachments.insert',
        initialValue: fallback,
      });
      if (alt === undefined) {
        return;
      }
      this.insertMarkdown.emit(`![${alt}](${item.path})`);
      return;
    }
    this.insertMarkdown.emit(`[${item.filename}](${item.path})`);
  }

  async rename(item: AttachmentInfo): Promise<void> {
    const name = await this.promptText({
      titleKey: 'attachments.renameTitle',
      labelKey: 'attachments.renameLabel',
      confirmKey: 'attachments.rename',
      initialValue: item.filename,
    });
    if (name === undefined || name === item.filename) {
      return;
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.attachments.rename(this.adrUuid(), item.filename, name);
      await this.load();
      this.changed.emit();
    } catch (err) {
      this.error.set(this.errorKey(err));
    } finally {
      this.busy.set(false);
    }
  }

  async remove(item: AttachmentInfo): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '420px',
      data: {
        titleKey: 'attachments.deleteTitle',
        messageKey: 'attachments.deleteConfirm',
        messageParams: { filename: item.filename },
        confirmKey: 'attachments.delete',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (confirmed !== true) {
      return;
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.attachments.delete(this.adrUuid(), item.filename);
      await this.load();
      this.changed.emit();
    } catch (err) {
      this.error.set(this.errorKey(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async promptText(data: TextInputDialogData): Promise<string | undefined> {
    const dialogRef = this.dialog.open(TextInputDialogComponent, {
      width: '420px',
      data,
    });
    return (await firstValueFrom(dialogRef.afterClosed())) as string | undefined;
  }

  private errorKey(err: unknown): string {
    if (err instanceof AttachmentError) {
      if (err.status === HTTP_TOO_LARGE) {
        return 'attachments.errorTooLarge';
      }
      if (err.status === HTTP_NOT_FOUND) {
        return 'attachments.errorNotFound';
      }
    }
    return 'attachments.errorFailed';
  }
}
