import { Component, DestroyRef, computed, effect, inject, input, signal } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { AdrService } from '../../../core/adr.service';
import { AdrPreviewService } from '../../../core/adr-preview.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { ExportService } from '../../../core/export.service';
import { printWhenReady } from '../../../core/print-view';
import { UiPreferencesService } from '../../../core/ui-preferences.service';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { adrEditPath, adrReadPath, parseAdrId } from '../../../core/adr-route';
import { parseAdrReference } from '../../../core/adr-reference';
import { statusStyle } from '../../../shared/adr-status';
import { summarizeRoles } from '../../../shared/role-summary';
import { MarkdownComponent } from '../../../shared/markdown/markdown.component';
import { SkeletonComponent } from '../../../shared/skeleton/skeleton.component';
import { AiAnswerCardComponent } from '../../../shared/ai-answer-card/ai-answer-card.component';
import { LabelChipComponent } from '../../../shared/label-chip/label-chip.component';
import type { AdrDetail, AdrRole, RoleMember } from '../../../core/model/adr.model';
import { ADR_ROLES } from '../../../core/model/adr.model';

/**
 * Reading surface for one ADR. Rendering is the same Markdown pipeline the
 * editor preview uses, so `adr://` links, attachments, and code blocks behave
 * identically. Metadata stays out of the reading flow and lives in a collapsed
 * block below the document.
 */
@Component({
  selector: 'df-adr-detail',
  standalone: true,
  imports: [
    RouterLink,
    TranslocoPipe,
    MatButtonModule,
    MatIconModule,
    MatProgressSpinnerModule,
    MarkdownComponent,
    SkeletonComponent,
    AiAnswerCardComponent,
    LabelChipComponent,
  ],
  templateUrl: './adr-detail.component.html',
  styles: [
    `
      :host { display: block; width: 100%; max-width: var(--df-content-max); margin: 0 auto; padding: var(--df-space-6); box-sizing: border-box; }
      @media (max-width: 720px) { :host { padding: var(--df-space-4); } }
      .detail-page { margin: 0 auto; }
      .detail-state { display: flex; flex-direction: column; align-items: center; gap: var(--df-space-3); padding: 64px var(--df-space-4); color: var(--mat-sys-on-surface-variant); }
      .detail-state.error { color: var(--mat-sys-error); }
      .skeleton { align-items: stretch; max-width: 820px; margin: 0 auto; }
      .skeleton-summary,
      .skeleton-toc { display: flex; flex-direction: column; gap: var(--df-space-2); padding: var(--df-space-3) var(--df-space-4); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-low); }
      .skeleton-summary { border-style: dashed; }
      .detail-head { max-width: 860px; margin: 0 auto var(--df-space-6); }
      .title-row { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--df-space-4); flex-wrap: wrap; }
      .title-row h1 { margin: 0; font: var(--mat-sys-headline-medium); color: var(--mat-sys-on-surface); }
      .title-actions { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; }
      .title-actions button { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
      .export-error { margin: var(--df-space-3) 0 0; padding: 8px 12px; border-radius: var(--df-radius-sm); background: var(--mat-sys-error-container); color: var(--mat-sys-on-error-container); font: var(--mat-sys-body-small); }
      .export-error .detail { display: block; opacity: 0.8; }
      .meta-row { display: flex; align-items: center; gap: var(--df-space-3); flex-wrap: wrap; margin-top: var(--df-space-3); font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .label-row { display: flex; flex-wrap: wrap; gap: 6px; margin-top: var(--df-space-2); }
      .meta-item { display: inline-flex; align-items: center; gap: 4px; }
      .meta-item mat-icon { font-size: 16px; width: 16px; height: 16px; }
      .meta-item code { font-size: 12px; color: var(--mat-sys-on-surface-variant); }
      .pill { display: inline-flex; align-items: center; padding: 2px 10px; border-radius: 999px; color: var(--df-pill-fg, var(--mat-sys-on-surface)); background: var(--df-pill-bg, var(--mat-sys-surface-container-high)); font: var(--mat-sys-label-medium); }
      .superseded-note { margin: var(--df-space-3) 0 0; padding: 8px 12px; border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-high); color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-body-small); }
      .superseded-note a { color: var(--mat-sys-primary); }
      .markdown-surface { max-width: 860px; margin: 0 auto; }
      .preview-card { display: block; max-width: 860px; margin: 0 auto var(--df-space-3); }
      .preview-text { margin: 0; }
      .preview-error { margin: 0; color: var(--mat-sys-error); }
      .markdown-surface df-markdown { display: block; }
      .empty-body { color: var(--mat-sys-on-surface-variant); font-style: italic; }
      .metadata { max-width: 860px; margin: var(--df-space-7) auto 0; border-top: 1px solid var(--mat-sys-outline-variant); padding-top: var(--df-space-3); }
      .metadata summary { cursor: pointer; font: var(--mat-sys-label-large); color: var(--mat-sys-on-surface-variant); }
      .metadata summary:hover { color: var(--mat-sys-on-surface); }
      .metadata-body { display: flex; flex-direction: column; gap: var(--df-space-4); padding: var(--df-space-3) 0; }
      .metadata-body h2 { margin: 0 0 4px; font: var(--mat-sys-title-small); color: var(--mat-sys-on-surface); }
      .metadata-body h3 { margin: 0 0 2px; font: var(--mat-sys-label-large); color: var(--mat-sys-on-surface-variant); }
      .metadata-body p { margin: 0; white-space: pre-wrap; }
      .metadata-body ul { margin: 0; padding-left: 20px; }
      .metadata-body li { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
      .metadata-body code { font-size: 12px; }
      .role-group { margin-bottom: var(--df-space-2); }
      .role-pill { font-size: 12px; padding: 1px 8px; border-radius: 999px; color: var(--df-pill-fg, var(--mat-sys-on-surface-variant)); background: var(--df-pill-bg, var(--mat-sys-surface-container-high)); }
    `,
  ],
})
export class AdrDetailComponent {
  readonly idSlug = input<string>();

  private readonly routerTitle = inject(Title);
  private readonly pageHeadline = inject(PageHeadlineService);
  private readonly adrService = inject(AdrService);
  private readonly previewService = inject(AdrPreviewService);
  readonly chat = inject(ChatStateService);
  readonly prefs = inject(UiPreferencesService);
  readonly exportService = inject(ExportService);
  private readonly transloco = inject(TranslocoService);
  private readonly destroyRef = inject(DestroyRef);

  readonly preview = signal('');
  readonly previewLoading = signal(false);
  readonly previewError = signal('');
  private previewSeq = 0;
  private cancelPrint?: () => void;

  readonly uuid = computed(() => parseAdrId(this.idSlug() ?? ''));
  private readonly adrRes = this.adrService.getAdrResource(this.uuid);

  readonly detail = computed<AdrDetail | undefined>(() =>
    this.adrRes.hasValue() ? this.adrRes.value()?.detail : undefined,
  );
  readonly loading = computed(() => this.adrRes.isLoading());
  readonly errorCode = computed<string | null>(() => {
    const err = this.adrRes.error();
    if (err === null || err === undefined) {
      return null;
    }
    return err instanceof Error ? err.message : String(err);
  });

  readonly editPath = computed(() => {
    const adr = this.detail();
    return adr ? adrEditPath(adr.id, adr.title) : '/';
  });

  readonly roleGroups = computed<readonly { role: AdrRole; members: readonly RoleMember[] }[]>(() => {
    const adr = this.detail();
    if (!adr) {
      return [];
    }
    return ADR_ROLES.map(role => ({ role, members: adr[role] ?? [] })).filter(
      group => group.members.length > 0,
    );
  });
  readonly roleSummary = computed(() => summarizeRoles(this.roleGroups().flatMap(group => group.members)));

  readonly superseded = computed<{ title: string; path: string } | null>(() => {    const adr = this.detail();
    const ref = adr ? parseAdrReference(adr.supersededBy ?? '') : null;
    if (!ref) {
      return null;
    }
    const adrs = this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : [];
    const target = adrs.find(candidate => candidate.id === ref.uuid);
    return {
      title: target?.title ?? ref.uuid,
      path: target ? adrReadPath(target.id, target.title) : adrReadPath(ref.uuid, ref.slug),
    };
  });

  readonly statusStyle = statusStyle;

  constructor() {
    effect(() => {
      const adr = this.detail();
      if (adr) {
        this.pageHeadline.setHeadline(adr.title);
        this.routerTitle.setTitle(`${adr.title} — DecisionForge`);
      }
    });

    effect(() => {
      const adr = this.detail();
      const available = this.chat.available();
      const seq = ++this.previewSeq;
      if (!adr || !available) {
        this.preview.set('');
        this.previewLoading.set(false);
        this.previewError.set('');
        return;
      }
      this.preview.set('');
      this.previewError.set('');
      this.previewLoading.set(true);
      void this.previewService
        .preview(adr.id)
        .then((text) => {
          if (seq === this.previewSeq) this.preview.set(text);
        })
        .catch((err: unknown) => {
          if (seq === this.previewSeq) {
            this.preview.set('');
            this.previewError.set(previewErrorMessage(err));
          }
        })
        .finally(() => {
          if (seq === this.previewSeq) this.previewLoading.set(false);
        });
    });

    this.pageHeadline.registerRefresh(() => this.retry());
    this.destroyRef.onDestroy(() => {
      this.previewSeq++;
      this.cancelPrint?.();
      this.exportService.cancelPrintOne();
      this.pageHeadline.registerRefresh(null);
    });
  }

  retry(): void {
    this.adrRes.reload();
  }

  /** Prepare one ADR's print view, keep the page, and open it in a new tab. */
  async exportPdf(): Promise<void> {
    const adr = this.detail();
    if (!adr || this.exportService.printStarting()) {
      return;
    }
    this.exportService.clearPrintError();
    const tab = typeof window === 'undefined' ? null : window.open('', '_blank');
    if (tab) {
      tab.opener = null;
      this.showPreparingTab(tab);
    }
    const language = this.transloco.getActiveLang() === 'de' ? 'de' : 'en';
    const url = await this.exportService.printOne(adr.id, language);
    if (url === undefined) {
      tab?.close();
      return;
    }
    if (tab === null) {
      if (typeof window !== 'undefined') {
        const opened = window.open(url, '_blank');
        if (opened) {
          opened.opener = null;
          this.cancelPrint = printWhenReady(opened);
        }
      }
      return;
    }
    this.cancelPrint = printWhenReady(tab);
    tab.location.href = url;
  }

  /** Replace the blank popup with a short status message while the job runs. */
  private showPreparingTab(tab: Window): void {
    try {
      const doc = tab.document;
      if (!doc?.body) {
        return;
      }
      doc.title = 'DecisionForge';
      const message = doc.createElement('p');
      message.textContent = this.transloco.translate('adr.detail.exportPdfStarting');
      message.style.cssText = 'font: 16px/1.5 system-ui, sans-serif; padding: 2rem; color: #333;';
      doc.body.replaceChildren(message);
    } catch {
      // Blocked or cross-origin: the tab still navigates when the job finishes.
    }
  }
}

/** Extracts the server's safe error detail from an Angular HTTP failure. */
function previewErrorMessage(err: unknown): string {
  const candidate = err as {
    error?: { detail?: unknown; message?: unknown };
    message?: unknown;
  };
  const detail = candidate?.error?.detail;
  if (typeof detail === 'string' && detail.trim() !== '') {
    return detail;
  }
  const message = candidate?.error?.message ?? candidate?.message;
  return typeof message === 'string' ? message : 'unknown error';
}
