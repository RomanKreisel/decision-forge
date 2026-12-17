import { ChangeDetectionStrategy, Component, effect, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslocoPipe, translateSignal } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { AttachmentService } from '../../core/attachment.service';
import type { LintFindingBody } from '../../core/api/generated';
import { LintService } from '../../core/lint.service';
import { PageHeadlineService } from '../../core/page-headline.service';

/** Corpus lint page: findings grouped by file, Edit navigation, and Fix. */
@Component({
  selector: 'df-lint-page',
  standalone: true,
  imports: [RouterLink, TranslocoPipe, MatButtonModule, MatIconModule, MatProgressSpinnerModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="lint-page" data-testid="lint-page">
      <header class="lint-header">
        <h1>{{ 'lint.title' | transloco }}</h1>
        <div class="summary" data-testid="lint-summary">
          <span class="errors">{{ 'lint.errors' | transloco: { count: lint.errorCount() } }}</span>
          <span class="warnings">{{ 'lint.warnings' | transloco: { count: lint.warningCount() } }}</span>
        </div>
        <button
          mat-flat-button
          type="button"
          data-testid="lint-fix"
          [disabled]="lint.fixableCount() === 0 || lint.fixing()"
          (click)="fix()"
        >
          @if (lint.fixing()) {
            <mat-progress-spinner mode="indeterminate" diameter="18" aria-hidden="true"></mat-progress-spinner>
          }
          {{ 'lint.fixCount' | transloco: { fixable: lint.fixableCount(), total: lint.totalCount() } }}
        </button>
        <button mat-stroked-button type="button" data-testid="lint-refresh" (click)="lint.refreshNow()">
          <mat-icon>refresh</mat-icon>
          {{ 'lint.refresh' | transloco }}
        </button>
      </header>

      @if (lint.lastFixReport(); as report) {
        <div class="fix-report" role="status" data-testid="lint-fix-report">
          @if ((report.renamed ?? []).length === 0 && (report.referencesRewritten ?? []).length === 0) {
            <p>{{ 'lint.fixNone' | transloco }}</p>
          } @else {
            @for (rename of report.renamed ?? []; track rename.uuid) {
              <p>{{ 'lint.fixReport.renamed' | transloco: { from: rename.from, to: rename.to } }}</p>
            }
            @for (path of report.referencesRewritten ?? []; track path) {
              <p>{{ 'lint.fixReport.rewritten' | transloco: { path } }}</p>
            }
          }
        </div>
      }

      @if (!lint.loaded()) {
        <p class="empty" data-testid="lint-loading">{{ 'lint.loading' | transloco }}</p>
      } @else if (lint.clean()) {
        <p class="empty" data-testid="lint-empty">{{ 'lint.empty' | transloco }}</p>
      } @else {
        @for (file of lint.files(); track file.path) {
          <article class="lint-file" [attr.data-testid]="'lint-file-' + file.path">
            <h2>{{ file.path }}</h2>
            <table class="findings">
              <thead>
                <tr>
                  <th>{{ 'lint.severity' | transloco }}</th>
                  <th>{{ 'lint.message' | transloco }}</th>
                  <th>{{ 'lint.code' | transloco }}</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                @for (finding of file.findings; track $index) {
                  <tr [class.auto-fixable]="finding.autoFixable">
                    <td>
                      <span class="severity" [class.error]="finding.severity === 'error'">
                        {{ finding.severity }}
                      </span>
                    </td>
                    <td>
                      {{ finding.message }}
                      @if (finding.autoFixable) {
                        <span class="fixable" [attr.data-testid]="'lint-fixable-' + $index">
                          {{ 'lint.autoFixable' | transloco }}
                        </span>
                      }
                    </td>
                    <td><code>{{ finding.code }}</code></td>
                    <td>
                      @if (finding.action === 'delete-attachment') {
                        <button
                          mat-button
                          type="button"
                          class="danger"
                          [attr.data-testid]="'lint-delete-' + file.path + '-' + $index"
                          (click)="deleteAttachment(finding)"
                        >
                          {{ 'lint.deleteAttachment' | transloco }}
                        </button>
                      }
                      @if (file.adrUuid) {
                        <a
                          mat-button
                          [routerLink]="['/adrs', file.adrUuid, 'edit']"
                          [queryParams]="{ focus: finding.field || finding.code }"
                          [attr.data-testid]="'lint-edit-' + file.path + '-' + $index"
                        >
                          {{ 'lint.edit' | transloco }}
                        </a>
                      }
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </article>
        }
      }
    </section>
  `,
  styles: [
    `
      .lint-page {
        padding: var(--df-space-4);
        display: grid;
        gap: var(--df-space-4);
      }
      .lint-header {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--df-space-3);
      }
      .lint-header h1 {
        margin: 0;
        font: var(--mat-sys-headline-small);
      }
      .summary {
        display: inline-flex;
        gap: var(--df-space-2);
      }
      .summary .errors {
        color: var(--mat-sys-error);
      }
      .summary .warnings {
        color: var(--mat-sys-tertiary);
      }
      .lint-file {
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-md, 8px);
        padding: var(--df-space-3);
      }
      .lint-file h2 {
        margin: 0 0 var(--df-space-2);
        font: var(--mat-sys-title-small);
      }
      table {
        width: 100%;
        border-collapse: collapse;
      }
      th,
      td {
        text-align: left;
        padding: var(--df-space-1) var(--df-space-2);
        border-bottom: 1px solid var(--mat-sys-outline-variant);
      }
      .severity.error {
        color: var(--mat-sys-error);
        font-weight: 600;
      }
      .fixable {
        margin-left: var(--df-space-2);
        font: var(--mat-sys-label-small);
        color: var(--mat-sys-primary);
      }
      .empty {
        color: var(--mat-sys-on-surface-variant);
      }
      .fix-report {
        padding: var(--df-space-2);
        border-inline-start: 3px solid var(--mat-sys-primary);
        background: var(--mat-sys-surface-container);
      }
      .danger {
        color: var(--mat-sys-error);
      }
    `,
  ],
})
export class LintPageComponent {
  readonly lint = inject(LintService);
  private readonly attachments = inject(AttachmentService);
  private readonly headline = inject(PageHeadlineService);
  private readonly tHeadline = translateSignal('lint.title');

  constructor() {
    effect(() => this.headline.setHeadline(this.tHeadline()));
    this.lint.start();
  }

  async fix(): Promise<void> {
    await this.lint.fix();
  }

  async deleteAttachment(finding: LintFindingBody): Promise<void> {
    const owner = finding.attachmentOwner ?? '';
    const filename = finding.attachmentFilename ?? '';
    if (owner === '' || filename === '') {
      return;
    }
    const confirmed = globalThis.confirm?.(`Delete ${filename}?`);
    if (confirmed !== true) {
      return;
    }
    try {
      await this.attachments.delete(owner, filename);
    } finally {
      this.lint.refreshNow();
    }
  }
}
