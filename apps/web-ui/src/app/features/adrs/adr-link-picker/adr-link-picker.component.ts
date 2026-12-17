import { Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { TranslocoPipe } from '@jsverse/transloco';
import type { AdrLinkOption } from '../adr-link-option.model';

@Component({
  selector: 'df-adr-link-picker',
  standalone: true,
  imports: [
    MatButtonModule,
    MatDialogModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    TranslocoPipe,
  ],
  template: `
    <h2 mat-dialog-title class="dialog-title">
      <mat-icon class="title-icon" aria-hidden="true">link</mat-icon>
      <span>{{ 'adr.linkPicker.title' | transloco }}</span>
    </h2>

    <mat-dialog-content class="dialog-content">
      <mat-form-field appearance="outline" class="search-field">
        <mat-icon matPrefix aria-hidden="true">search</mat-icon>
        <mat-label>{{ 'adr.linkPicker.search' | transloco }}</mat-label>
        <input matInput [value]="searchTerm()" (input)="searchTerm.set($any($event).target.value)" />
        @if (searchTerm()) {
          <button
            mat-icon-button
            matSuffix
            type="button"
            (click)="searchTerm.set('')"
            [attr.aria-label]="'adr.linkPicker.clearSearch' | transloco"
          >
            <mat-icon>close</mat-icon>
          </button>
        }
      </mat-form-field>

      @if (filtered().length === 0) {
        <p class="empty-state">{{ 'adr.linkPicker.empty' | transloco }}</p>
      } @else {
        <div class="option-list" role="listbox">
          @for (option of filtered(); track option.id) {
            <button type="button" class="option" role="option" aria-selected="false" (click)="select(option)">
              <span class="option-icon" aria-hidden="true">
                <mat-icon>article</mat-icon>
              </span>
              <span class="option-text">
                <span class="option-title">{{ option.title }}</span>
              </span>
              <mat-icon class="option-arrow" aria-hidden="true">chevron_right</mat-icon>
            </button>
          }
        </div>
      }
    </mat-dialog-content>

    <mat-dialog-actions align="end">
      <button mat-button [mat-dialog-close]="undefined">{{ 'adr.linkPicker.cancel' | transloco }}</button>
    </mat-dialog-actions>
  `,
  styles: [
    `
      .dialog-title {
        display: flex;
        align-items: center;
        gap: 10px;
        margin: 0;
        padding: 20px 24px 0;
        font-size: 18px;
        font-weight: 500;
        letter-spacing: 0.2px;
      }
      .title-icon {
        color: var(--mat-sys-primary);
      }
      .dialog-content {
        padding: 20px 24px 16px;
      }
      /* Material zeroes the content's top padding when it follows the title,
         which clips the floating search label; restore room above the field. */
      .mat-mdc-dialog-title + .mat-mdc-dialog-content.dialog-content {
        padding-top: 20px;
      }
      .search-field {
        width: 100%;
        margin-bottom: 12px;
      }
      .option-list {
        display: flex;
        flex-direction: column;
        gap: 4px;
        max-height: 320px;
        overflow-y: auto;
        padding: 4px 2px;
      }
      .option {
        display: flex;
        align-items: center;
        gap: 14px;
        width: 100%;
        padding: 10px 12px;
        border: none;
        border-radius: 10px;
        background: transparent;
        color: var(--mat-sys-on-surface);
        font-family: inherit;
        font-size: 14px;
        text-align: left;
        cursor: pointer;
        transition: background-color 120ms ease;
      }
      .option:hover {
        background: color-mix(in srgb, var(--mat-sys-on-surface) 8%, transparent);
      }
      .option:active {
        background: color-mix(in srgb, var(--mat-sys-on-surface) 12%, transparent);
      }
      .option:focus-visible {
        outline: 2px solid var(--mat-sys-primary);
        outline-offset: -2px;
      }
      .option-icon {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex: none;
        width: 38px;
        height: 38px;
        border-radius: 50%;
        background: var(--mat-sys-secondary-container);
        color: var(--mat-sys-primary);
      }
      .option-icon .mat-icon {
        width: 20px;
        height: 20px;
        font-size: 20px;
      }
      .option-text {
        display: flex;
        flex-direction: column;
        gap: 2px;
        flex: 1;
        min-width: 0;
      }
      .option-title {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        font-weight: 500;
      }
      .option-arrow {
        flex: none;
        color: var(--mat-sys-outline);
        transition: color 120ms ease;
      }
      .option:hover .option-arrow {
        color: var(--mat-sys-on-surface-variant);
      }
      .empty-state {
        padding: 32px 8px;
        text-align: center;
        color: var(--mat-sys-on-surface-variant);
        font-size: 14px;
      }
    `,
  ],
})
export class AdrLinkPickerComponent {
  private readonly dialogRef = inject(MatDialogRef<AdrLinkPickerComponent, AdrLinkOption>);
  private readonly data = inject(MAT_DIALOG_DATA) as AdrLinkOption[];

  readonly searchTerm = signal<string>('');

  readonly filtered = computed(() => {
    const q = this.searchTerm().toLowerCase().trim();
    const options = this.data;
    if (!q) {
      return options;
    }
    return options.filter(
      opt => opt.title.toLowerCase().includes(q) || opt.id.toLowerCase().includes(q),
    );
  });

  select(option: AdrLinkOption): void {
    this.dialogRef.close(option);
  }
}
