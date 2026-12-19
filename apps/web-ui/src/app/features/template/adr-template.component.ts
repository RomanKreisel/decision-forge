import { Component, DestroyRef, computed, effect, inject, input, signal, type OnInit } from '@angular/core';
import { form, FormField } from '@angular/forms/signals';
import { Router } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { translateSignal, TranslocoPipe } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { firstValueFrom } from 'rxjs';
import { AdrService } from '../../core/adr.service';
import { AdrTemplateService, type AdrTemplateResource } from '../../core/adr-template.service';
import { adrReference } from '../../core/adr-reference';
import { AdrValidationRejectedError, PreconditionFailedError } from '../../core/errors';
import { installBeforeUnloadPrompt } from '../../core/before-unload';
import type { CanDeactivateComponent, UnsavedChangesDialogResult } from '../../core/has-unsaved-changes.guard';
import { PageHeadlineService } from '../../core/page-headline.service';
import { UnsavedChangesDialogComponent } from '../../core/unsaved-changes-dialog.component';
import type { AdrLinkOption } from '../adrs/adr-link-option.model';
import { LintFindingsComponent } from '../../shared/lint-findings/lint-findings.component';
import { MarkdownComponent } from '../../shared/markdown/markdown.component';
import type { Finding } from '../../core/model/adr.model';

type ResetDialogResult = 'reset' | 'cancel';

const VALIDATE_DEBOUNCE_MS = 3000;

@Component({
  selector: 'df-reset-template-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'adr.template.resetTitle' | transloco }}</h2>
    <mat-dialog-content>{{ 'adr.template.resetMessage' | transloco }}</mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button [mat-dialog-close]="'cancel'">{{ 'adr.form.cancel' | transloco }}</button>
      <button mat-flat-button color="warn" [mat-dialog-close]="'reset'">{{ 'adr.template.resetConfirm' | transloco }}</button>
    </mat-dialog-actions>
  `,
})
export class ResetTemplateDialogComponent {}

@Component({
  selector: 'df-adr-template',
  standalone: true,
  imports: [
    FormField,
    MatButtonModule,
    TranslocoPipe,
    MarkdownComponent,
    LintFindingsComponent,
  ],
  templateUrl: './adr-template.component.html',
  host: { '[class.dialog-mode]': 'dialogMode()' },
  styles: [
    `
      :host { display: block; padding: 24px; max-width: 1400px; margin: 0 auto; }
      :host.dialog-mode { padding: 0; max-width: none; }
      :host.dialog-mode .editor-pane { height: 55vh; min-height: 320px; }
      .template-card { padding: 24px; }
      .template-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; flex-wrap: wrap; margin-bottom: 16px; }
      .template-head h2 { margin: 0 0 4px; }
      .template-hint { margin: 0; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); max-width: 760px; }
      .template-path { margin: 4px 0 0; font-family: ui-monospace, monospace; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .template-actions { display: flex; gap: 8px; flex-wrap: wrap; }
      .editor-pane { display: flex; flex-direction: column; height: calc(100vh - 260px); min-height: 480px; }
      .editor-pane df-markdown { flex: 1 1 auto; }
      .error-state { text-align: center; padding: 48px; color: var(--mat-sys-error); }
      .error-state button { margin: 8px; }
    `,
  ],
})
export class AdrTemplateComponent implements OnInit, CanDeactivateComponent {
  /** Renders the editor without page chrome when it is hosted in a dialog. */
  readonly dialogMode = input(false);

  private readonly templateService = inject(AdrTemplateService);
  private readonly adrService = inject(AdrService);
  private readonly router = inject(Router);
  private readonly snackBar = inject(MatSnackBar);
  private readonly dialog = inject(MatDialog);
  private readonly dialogRef = inject<MatDialogRef<unknown>>(MatDialogRef, { optional: true });
  private readonly pageTitle = inject(Title);
  private readonly pageHeadline = inject(PageHeadlineService);

  readonly templateRes = this.templateService.template;

  readonly template = computed(() => (this.templateRes.hasValue() ? this.templateRes.value()?.template : undefined));
  readonly errorCode = computed<string | null>(() => {
    const err = this.templateRes.error();
    if (err === null || err === undefined) {
      return null;
    }
    return err instanceof Error ? err.message : String(err);
  });

  readonly model = signal({ content: '' });
  readonly form = form(this.model);
  readonly findings = signal<Finding[]>([]);

  readonly adrLinks = computed<AdrLinkOption[]>(() =>
    (this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : []).map(adr => ({
      id: adr.id,
      title: adr.title,
      linkPath: adrReference(adr.id, adr.title),
    })),
  );

  private readonly tPageTitle = translateSignal('adr.template.pageTitle');
  private readonly tHeadline = translateSignal('adr.template.title');
  private readonly tSaved = translateSignal('adr.template.saved');
  private readonly tSaveFailed = translateSignal('adr.template.saveFailed');
  private readonly tValidationBlocked = translateSignal('adr.template.validationBlocked');
  private readonly tValidationRejected = translateSignal('adr.template.validationRejected');
  private readonly tConflict = translateSignal('adr.template.conflict');
  private readonly tResetFailed = translateSignal('adr.template.resetFailed');

  private initialSnapshot = '';
  private snapshotReady = false;
  private discarding = false;
  private forcePrefill = false;
  private appliedEtag: string | null = null;
  private readonly validateToken = signal(0);

  constructor() {
    effect(() => {
      const loaded = this.templateRes.hasValue() ? this.templateRes.value() : undefined;
      if (!loaded || loaded.etag === this.appliedEtag) {
        return;
      }
      const dirty = this.snapshotReady && this.serialize() !== this.initialSnapshot;
      if (dirty && !this.forcePrefill) {
        return;
      }
      this.forcePrefill = false;
      this.appliedEtag = loaded.etag;
      this.form.content().value.set(loaded.template.content);
      this.findings.set([]);
      this.takeSnapshot();
    });

    effect((onCleanup) => {
      this.model();
      if (!this.snapshotReady || !this.form().dirty()) {
        return;
      }
      const timer = setTimeout(() => {
        void this.runValidate();
      }, VALIDATE_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });

    effect(() => {
      if (this.dialogMode()) {
        return;
      }
      this.pageHeadline.setHeadline(this.tHeadline());
      this.pageTitle.setTitle(this.tPageTitle());
    });

    const removeBeforeUnload = installBeforeUnloadPrompt(
      () => this.snapshotReady && this.serialize() !== this.initialSnapshot,
    );
    inject(DestroyRef).onDestroy(removeBeforeUnload);
  }

  ngOnInit(): void {
    if (this.dialogMode()) {
      return;
    }
    this.pageHeadline.registerRefresh(() => {
      void this.refresh();
    });
  }

  canDeactivate(): boolean {
    if (this.discarding || !this.snapshotReady) {
      return true;
    }
    return this.serialize() === this.initialSnapshot;
  }

  async save(event?: Event): Promise<void> {
    event?.preventDefault();
    const content = this.model().content;

    let findings: Finding[];
    try {
      findings = await this.templateService.validateTemplate(content);
    } catch {
      findings = [];
    }
    this.findings.set(findings);
    if (findings.some(finding => finding.severity === 'error')) {
      this.snackBar.open(this.tValidationBlocked(), undefined, { duration: 4000 });
      return;
    }

    const current = this.templateRes.hasValue() ? this.templateRes.value() : undefined;
    if (!current) {
      this.snackBar.open(this.tSaveFailed(), undefined, { duration: 4000 });
      return;
    }

    try {
      const updated = await this.templateService.updateTemplate(content, current.etag);
      this.applySaved(updated);
      this.snackBar.open(this.tSaved(), undefined, { duration: 3000 });
    } catch (error) {
      if (error instanceof PreconditionFailedError) {
        this.snackBar.open(this.tConflict(), undefined, { duration: 5000 });
        return;
      }
      if (error instanceof AdrValidationRejectedError) {
        void this.runValidate();
        this.snackBar.open(this.tValidationRejected(), undefined, { duration: 4000 });
        return;
      }
      this.snackBar.open(this.tSaveFailed(), undefined, { duration: 4000 });
    }
  }

  async reset(): Promise<void> {
    const dialogRef = this.dialog.open(ResetTemplateDialogComponent, { width: '420px' });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as ResetDialogResult | undefined;
    if (result !== 'reset') {
      return;
    }
    try {
      const updated = await this.templateService.resetTemplate();
      this.applySaved(updated);
      this.snackBar.open(this.tSaved(), undefined, { duration: 3000 });
    } catch {
      this.snackBar.open(this.tResetFailed(), undefined, { duration: 4000 });
    }
  }

  async cancel(): Promise<void> {
    if (this.dialogRef) {
      if (!this.canDeactivate() && !(await this.confirmDiscard())) {
        return;
      }
      this.dialogRef.close();
      return;
    }
    this.discarding = true;
    void this.router.navigate(['/']);
  }

  retry(): void {
    this.appliedEtag = null;
    this.forcePrefill = true;
    this.templateRes.reload();
  }

  async refresh(): Promise<void> {
    if (this.canDeactivate() || (await this.confirmDiscard())) {
      this.retry();
    }
  }

  private async confirmDiscard(): Promise<boolean> {
    const dialogRef = this.dialog.open(UnsavedChangesDialogComponent, { width: '420px' });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as UnsavedChangesDialogResult | undefined;
    return result === 'leave';
  }

  private applySaved(updated: AdrTemplateResource): void {
    this.form.content().value.set(updated.template.content);
    this.findings.set([]);
    this.takeSnapshot();
    this.appliedEtag = updated.etag;
    this.templateRes.set(updated);
  }

  private serialize(): string {
    return this.model().content;
  }

  private takeSnapshot(): void {
    this.initialSnapshot = this.serialize();
    this.snapshotReady = true;
  }

  private async runValidate(): Promise<void> {
    const token = this.validateToken() + 1;
    this.validateToken.set(token);
    try {
      const findings = await this.templateService.validateTemplate(this.model().content);
      if (this.validateToken() !== token) {
        return;
      }
      this.findings.set(findings);
    } catch {
      // Keep the last-known findings; save-time validation is the backstop.
    }
  }
}
