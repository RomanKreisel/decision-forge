import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { toSignal } from '@angular/core/rxjs-interop';
import { TranslocoPipe, translateSignal } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatDialog } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';
import { PageHeadlineService } from '../../core/page-headline.service';
import {
  ChangesService,
  type ChangeBlockBody,
  type ChangeRecordBody,
  type ChangeRecordState,
} from '../../core/changes.service';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog/confirm-dialog.component';
import { UiPreferencesService } from '../../core/ui-preferences.service';
import {
  blockDiff,
  fullFileDiff,
  trailingNewlineChange,
  type BlockDiffLine,
  type FileDiffLine,
  type NewlineChange,
} from './word-diff';

/**
 * Change review surface. The rail is one entry per file (one aggregate change
 * set per file, regardless of how many agent iterations touched it). Selecting
 * a file shows every pending block as an inline, word-highlighted diff with its
 * keep/revert actions next to the change. There is no separate forward and
 * reverse diff and no per-iteration column.
 */
@Component({
  selector: 'df-changes-page',
  standalone: true,
  imports: [TranslocoPipe, MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="changes-page df-page" data-testid="changes-page">
      <header class="page-header">
        <h1>{{ 'changes.title' | transloco }}</h1>
      </header>
      @if (changes.error(); as error) {
        <p class="error" role="alert" data-testid="changes-error">{{ error | transloco }}</p>
      }
      @if (!changes.loading() && changes.groups().length === 0) {
        <div class="empty-panel" data-testid="changes-empty">
          <mat-icon aria-hidden="true">rate_review</mat-icon>
          <div>
            <h2>{{ 'changes.emptyTitle' | transloco }}</h2>
            <p>{{ 'changes.empty' | transloco }}</p>
          </div>
        </div>
      } @else {
        <div class="bulk-bar" data-testid="changes-bulk-actions">
          <span class="bulk-count">{{ 'changes.pendingCount' | transloco: { count: changes.pendingCount() } }}</span>
          <span class="spacer"></span>
          <button
            mat-button
            type="button"
            class="bulk-keep"
            data-testid="changes-keep-all"
            [disabled]="changes.pendingCount() === 0 || changes.busy() !== null"
            (click)="keepAll()"
          >
            {{ 'changes.keepAll' | transloco }}
          </button>
          <button
            mat-stroked-button
            type="button"
            class="bulk-revert"
            data-testid="changes-revert-all"
            [disabled]="changes.pendingCount() === 0 || changes.busy() !== null"
            (click)="revertAll()"
          >
            {{ 'changes.revertAll' | transloco }}
          </button>
        </div>
        <div class="changes-layout">
          <aside class="file-rail" [attr.aria-label]="'changes.files' | transloco">
            @for (record of files(); track record.id) {
              <button
                type="button"
                class="file-row"
                [class.selected]="record.id === selectedRecordId()"
                [attr.aria-pressed]="record.id === selectedRecordId()"
                [attr.data-testid]="'changes-file-' + record.id"
                (click)="selectRecord(record.id)"
              >
                <span class="file-title" [title]="record.path">{{ fileTitle(record) }}</span>
                <span class="file-meta">
                  <span class="file-blocks">{{ 'changes.blockCount' | transloco: { count: blockCount(record) } }}</span>
                  <span class="file-state" [attr.data-testid]="'changes-state-' + record.state">{{ stateKey(record.state) | transloco }}</span>
                </span>
              </button>
            }
          </aside>

          @if (selectedRecord(); as record) {
            <section class="detail-pane" data-testid="changes-detail">
              <header class="detail-head">
                <div class="detail-title">
                  <h2>{{ fileTitle(record) }}</h2>
                  <p class="detail-path">{{ record.path }}</p>
                </div>
                <span class="detail-state" [attr.data-testid]="'changes-detail-state-' + record.state">{{ stateKey(record.state) | transloco }}</span>
                <span class="spacer"></span>
                <button
                  mat-button
                  type="button"
                  class="whole-file-toggle"
                  data-testid="changes-show-whole-file"
                  [attr.aria-pressed]="showWholeFile()"
                  (click)="toggleWholeFile()"
                >
                  {{ (showWholeFile() ? 'changes.showBlocks' : 'changes.showWholeFile') | transloco }}
                </button>
                @if (record.state === 'pending') {
                  <button mat-stroked-button type="button" class="record-keep" (click)="keepRecord(record)" data-testid="changes-record-keep">
                    {{ 'changes.keep' | transloco }}
                  </button>
                  <button mat-button type="button" class="record-revert-all" (click)="revertAllPending(record)" data-testid="changes-restore">
                    {{ 'changes.revertAllPending' | transloco }}
                  </button>
                }
              </header>

              @if (record.state !== 'pending' && record.state !== 'kept' && record.state !== 'reverted') {
                <p class="state-reason" role="status" data-testid="changes-reason">
                  {{ record.blockedReason || (reasonKey(record.state) | transloco) }}
                </p>
              }
              @if (record.state === 'blocked' && (record.blockedBy?.length ?? 0) > 0) {
                <p class="state-reason blocked-by" data-testid="changes-blocked-by">
                  {{ 'changes.blockedBy' | transloco: { records: (record.blockedBy ?? []).join(', ') } }}
                </p>
              }
              @if (record.restoreWarning) {
                <p class="state-reason restore-warning" role="status" data-testid="changes-warning">{{ record.restoreWarning }}</p>
              }

              @if (showWholeFile()) {
                <div class="whole-file" data-testid="changes-whole-file">
                  @for (line of wholeFileLines(); track $index) {
                    <div class="block-line whole-line" [attr.data-kind]="line.kind">
                      <span class="block-sign" aria-hidden="true">{{ line.kind === 'add' ? '+' : line.kind === 'del' ? '−' : line.kind === 'change' ? '±' : '' }}</span>
                      <span class="file-line-no" aria-hidden="true">{{ lineNumber(line) }}</span>
                      <span class="block-text">
                        @for (segment of line.segments; track $index) {
                          <span [class.word-del]="segment.kind === 'del'" [class.word-ins]="segment.kind === 'add'">{{ segment.text }}</span>
                        }
                      </span>
                    </div>
                  }
                  @if (wholeFileNewline(); as newline) {
                    <div
                      class="block-line whole-line newline-note"
                      [attr.data-kind]="newline === 'added' ? 'add' : 'del'"
                      data-testid="changes-whole-file-newline"
                    >
                      <span class="block-sign" aria-hidden="true">{{ newline === 'added' ? '+' : '−' }}</span>
                      <span class="file-line-no" aria-hidden="true"></span>
                      <span class="block-text">↵ {{ (newline === 'added' ? 'changes.newlineAdded' : 'changes.newlineRemoved') | transloco }}</span>
                    </div>
                  }
                </div>
              } @else if (visibleBlocks(record).length > 0) {
                @for (block of visibleBlocks(record); track block.id) {
                  <article class="block-row" [attr.data-testid]="'changes-block-' + block.id">
                    <header class="block-head">
                      <span class="block-range">
                        {{ 'changes.blockRange' | transloco: { start: block.oldStartLine, end: blockRangeEnd(block) } }}
                      </span>
                      <span class="spacer"></span>
                      @if (record.state === 'pending' && blockState(block) === 'pending') {
                        <button mat-stroked-button type="button" class="block-keep" [attr.data-testid]="'changes-block-keep-' + block.id" (click)="keepBlock(record, block)">
                          {{ 'changes.keepBlock' | transloco }}
                        </button>
                        <button mat-button type="button" class="block-revert" [attr.data-testid]="'changes-block-revert-' + block.id" (click)="revertBlock(record, block)">
                          {{ 'changes.revertBlock' | transloco }}
                        </button>
                      }
                    </header>
                    <div class="block-diff" [attr.data-testid]="'changes-block-diff-' + block.id">
                      @for (line of contextLines(block.beforeText); track $index) {
                        <div class="block-line context">
                          <span class="block-sign" aria-hidden="true"></span>
                          <span class="block-text">{{ line }}</span>
                        </div>
                      }
                      @for (line of blockLines(block); track $index) {
                        <div class="block-line" [attr.data-kind]="line.kind">
                          <span class="block-sign" aria-hidden="true">{{ line.kind === 'add' ? '+' : line.kind === 'del' ? '−' : line.kind === 'change' ? '±' : '' }}</span>
                          <span class="block-text">
                            @for (segment of line.segments; track $index) {
                              <span [class.word-del]="segment.kind === 'del'" [class.word-ins]="segment.kind === 'add'">{{ segment.text }}</span>
                            }
                          </span>
                        </div>
                      }
                      @if (newlineChange(block); as newline) {
                        <div
                          class="block-line newline-note"
                          [attr.data-kind]="newline === 'added' ? 'add' : 'del'"
                          data-testid="changes-newline-note"
                        >
                          <span class="block-sign" aria-hidden="true">{{ newline === 'added' ? '+' : '−' }}</span>
                          <span class="block-text">↵ {{ (newline === 'added' ? 'changes.newlineAdded' : 'changes.newlineRemoved') | transloco }}</span>
                        </div>
                      }
                      @for (line of contextLines(block.afterText); track $index) {
                        <div class="block-line context">
                          <span class="block-sign" aria-hidden="true"></span>
                          <span class="block-text">{{ line }}</span>
                        </div>
                      }
                    </div>
                  </article>
                }
              }
            </section>
          }
        </div>
      }
    </section>
  `,
  styles: [
    `
      :host { display: block; height: 100%; min-height: 0; }
      .changes-page { display: flex; flex-direction: column; gap: var(--df-space-3); height: 100%; min-height: 0; box-sizing: border-box; }
      .page-header h1 { margin: 0; font: var(--mat-sys-headline-small); color: var(--mat-sys-on-surface); }
      .empty-panel { display: flex; align-items: flex-start; gap: var(--df-space-3); padding: var(--df-space-5); border: 1px dashed var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); }
      .empty-panel mat-icon { flex: 0 0 auto; color: var(--mat-sys-primary); }
      .empty-panel h2 { margin: 0 0 var(--df-space-1); font: var(--mat-sys-title-medium); }
      .empty-panel p { margin: 0; color: var(--mat-sys-on-surface-variant); }
      .bulk-bar { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); padding: 4px var(--df-space-3); background: var(--mat-sys-surface-container-lowest); }
      .bulk-count { font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .changes-layout { flex: 1 1 auto; min-height: 0; display: grid; grid-template-columns: minmax(260px, 0.4fr) minmax(0, 1fr); gap: var(--df-space-3); align-items: stretch; }
      .file-rail { display: flex; flex-direction: column; gap: 4px; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); padding: var(--df-space-2); background: var(--mat-sys-surface-container-lowest); height: 100%; min-height: 0; overflow-y: auto; }
      .file-row { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; text-align: left; border: 1px solid transparent; border-radius: var(--df-radius-sm); background: transparent; padding: var(--df-space-2); cursor: pointer; color: var(--mat-sys-on-surface); }
      .file-row:hover { background: var(--mat-sys-surface-container); }
      .file-row.selected { border-color: var(--mat-sys-secondary); background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); }
      .file-row:focus-visible { outline: var(--df-focus-ring); }
      .file-title { width: 100%; font: var(--mat-sys-title-small); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
      .file-meta { display: flex; gap: var(--df-space-2); flex-wrap: wrap; font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); }
      .file-state { margin-left: auto; color: var(--mat-sys-primary); }
      .detail-pane { border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-lowest); padding: var(--df-space-3); min-width: 0; min-height: 0; overflow-y: auto; }
      .detail-head { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; }
      .detail-title { min-width: 0; }
      .detail-head h2 { margin: 0; font: var(--mat-sys-title-small); overflow-wrap: anywhere; }
      .detail-path { margin: 1px 0 0; font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); overflow-wrap: anywhere; }
      .spacer { flex: 1 1 auto; }
      .detail-state { border-radius: 999px; padding: 2px 10px; background: var(--mat-sys-surface-container-high); font: var(--mat-sys-label-medium); }
      .state-reason { margin: var(--df-space-2) 0; color: var(--df-warning-fg); font: var(--mat-sys-body-small); }
      .block-row { margin-top: var(--df-space-3); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); overflow: hidden; background: var(--mat-sys-surface); }
      .block-head { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; padding: 4px var(--df-space-3); background: var(--mat-sys-surface-container); }
      .block-range { font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); }
      .block-keep, .block-revert { min-height: 30px; padding: 0 var(--df-space-2); font: var(--mat-sys-label-medium); }
      .block-diff { overflow: auto; max-height: 45vh; padding: var(--df-space-2) 0; font: 12px/1.6 ui-monospace, monospace; background: var(--mat-sys-surface-container-high); }
      .block-line { display: grid; grid-template-columns: 1.6em minmax(0, 1fr); white-space: pre-wrap; padding: 0 var(--df-space-3) 0 0; }
      .block-sign { text-align: center; color: var(--mat-sys-on-surface-variant); user-select: none; }
      .block-text { overflow-wrap: anywhere; }
      .block-line[data-kind='add'], .block-line[data-kind='change'] { background: var(--df-diff-add-bg); }
      .block-line[data-kind='del'] { background: var(--df-diff-del-bg); }
      .block-line[data-kind='add'] .block-sign { color: var(--df-diff-add-fg); }
      .block-line[data-kind='del'] .block-sign { color: var(--df-diff-del-fg); }
      .word-del { background: color-mix(in srgb, var(--df-diff-del-fg) 22%, transparent); color: var(--df-diff-del-fg); text-decoration: line-through; }
      .word-ins { background: color-mix(in srgb, var(--df-diff-add-fg) 22%, transparent); color: var(--df-diff-add-fg); }
      .block-line.context { opacity: 0.72; background: transparent; }
      .newline-note .block-text { font-style: italic; opacity: 0.8; }
      .whole-file { margin: var(--df-space-3) 0 0; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); padding: var(--df-space-2) 0; background: var(--mat-sys-surface-container-high); font: 12px/1.6 ui-monospace, monospace; overflow: auto; max-height: 60vh; }
      .whole-line { grid-template-columns: 1.6em 5.2em minmax(0, 1fr); white-space: pre-wrap; padding-right: var(--df-space-3); }
      .file-line-no { text-align: right; padding-right: var(--df-space-2); color: var(--mat-sys-on-surface-variant); opacity: 0.7; user-select: none; }
      .error { color: var(--mat-sys-error); }
      .empty { color: var(--mat-sys-on-surface-variant); }
      @media (max-width: 900px) {
        .changes-page { height: auto; }
        .changes-layout { flex: 0 0 auto; grid-template-columns: 1fr; }
        .file-rail { height: auto; max-height: 220px; }
        .detail-pane { overflow: visible; }
      }
    `,
  ],
})
export class ChangesPageComponent {
  readonly changes = inject(ChangesService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly dialog = inject(MatDialog);
  private readonly headline = inject(PageHeadlineService);
  private readonly title = inject(Title);
  private readonly prefs = inject(UiPreferencesService);
  private readonly tHeadline = translateSignal('changes.title');
  private readonly tPageTitle = translateSignal('changes.pageTitle');

  readonly selectedRecordId = signal<string | undefined>(undefined);
  /** The persisted review surface: per-block diffs or the complete file. */
  readonly showWholeFile = computed(() => this.prefs.reviewMode() === 'file');

  /** The complete file as a red/green diff with word-level highlights. */
  readonly wholeFileLines = computed<FileDiffLine[]>(() => {
    const record = this.selectedRecord();
    return record === undefined ? [] : fullFileDiff(record.oldContent ?? '', record.newContent ?? '');
  });

  readonly wholeFileNewline = computed<NewlineChange | null>(() => {
    const record = this.selectedRecord();
    if (record === undefined) {
      return null;
    }
    const fromContent = trailingNewlineChange(record.oldContent ?? '', record.newContent ?? '');
    if (fromContent !== null) {
      return fromContent;
    }
    // The block carries the exact hunk even if the detail content is still loading.
    for (const block of record.blocks ?? []) {
      const fromBlock = trailingNewlineChange(block.oldText, block.newText);
      if (fromBlock !== null) {
        return fromBlock;
      }
    }
    return null;
  });

  private readonly queryParams = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });

  /** One entry per file change set, newest first. */
  readonly files = computed<ChangeRecordBody[]>(() =>
    [...this.changes.records()].sort((a, b) => b.timestamp.localeCompare(a.timestamp)),
  );

  readonly selectedRecord = computed<ChangeRecordBody | undefined>(() => {
    const id = this.selectedRecordId();
    const record = this.changes.record(id ?? '') ?? this.files()[0];
    if (record === undefined) {
      return undefined;
    }
    const detail = this.changes.detail(record.id);
    return detail === undefined ? record : { ...record, ...detail };
  });

  constructor() {
    effect(() => this.headline.setHeadline(this.tHeadline()));
    effect(() => this.title.setTitle(this.tPageTitle()));

    effect(() => {
      const changeId = this.queryParams().get('change');
      untracked(() => this.applyQuerySelection(changeId));
    });

    void this.init();

    // The list carries no blocks or content; load the selected file's detail
    // once and keep it cached until the list reloads.
    effect(() => {
      const record = this.selectedRecord();
      if (record !== undefined) {
        void this.changes.loadDetail(record.id);
      }
    });
  }

  private async init(): Promise<void> {
    await this.changes.load();
    this.applyQuerySelection(this.queryParams().get('change'));
  }

  private applyQuerySelection(changeId: string | null): void {
    if (changeId !== null && changeId !== '') {
      const record = this.changes.record(changeId);
      if (record !== undefined) {
        this.selectedRecordId.set(record.id);
        return;
      }
    }
    const selected = this.selectedRecordId();
    if (selected !== undefined && this.changes.record(selected) !== undefined) {
      return;
    }
    this.selectedRecordId.set(this.files()[0]?.id);
  }

  selectRecord(recordId: string): void {
    if (this.changes.record(recordId) === undefined) {
      return;
    }
    this.selectedRecordId.set(recordId);
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { change: recordId, group: null },
      queryParamsHandling: 'merge',
    });
  }

  /** Rail label: the current ADR title, or a readable filename fallback. */
  fileTitle(record: ChangeRecordBody): string {
    const title = record.title?.trim();
    if (title) {
      return title;
    }
    const base = record.path.split(/[\\/]/).pop() ?? record.path;
    return base.replace(/\.[^.]+$/, '');
  }

  /** Up to two context lines, without the trailing empty split element. */
  contextLines(text: string | undefined): string[] {
    if (!text) {
      return [];
    }
    const lines = text.split('\n');
    if (lines.length > 0 && lines[lines.length - 1] === '') {
      lines.pop();
    }
    return lines;
  }

  toggleWholeFile(): void {
    this.prefs.setReviewMode(this.showWholeFile() ? 'blocks' : 'file');
  }

  blockCount(record: ChangeRecordBody): number {
    return record.blockCount ?? this.visibleBlocks(record).length;
  }

  /** A block whose only change is the final newline needs an explicit marker. */
  newlineChange(block: ChangeBlockBody): NewlineChange | null {
    return trailingNewlineChange(block.oldText, block.newText);
  }

  /** One number for unchanged lines; old·new only when the shift differs. */
  lineNumber(line: FileDiffLine): string {
    if (line.oldLine !== undefined && line.newLine !== undefined) {
      return line.oldLine === line.newLine ? String(line.oldLine) : `${line.oldLine}·${line.newLine}`;
    }
    return String(line.oldLine ?? line.newLine ?? '');
  }

  blockRangeEnd(block: ChangeBlockBody): number {
    return block.oldStartLine + Math.max(1, block.oldLineCount) - 1;
  }

  stateKey(state: ChangeRecordState): string {
    switch (state) {
      case 'pending':
        return 'changes.state.pending';
      case 'kept':
        return 'changes.state.kept';
      case 'reverted':
        return 'changes.state.reverted';
      case 'stale':
        return 'changes.state.stale';
      case 'blocked':
        return 'changes.state.blocked';
      case 'pruned':
        return 'changes.state.pruned';
      case 'settled':
        return 'changes.state.settled';
      default:
        return 'changes.state.pending';
    }
  }

  reasonKey(state: ChangeRecordState): string {
    switch (state) {
      case 'stale':
        return 'changes.staleReason';
      case 'blocked':
        return 'changes.blockedReason';
      case 'pruned':
        return 'changes.prunedReason';
      case 'settled':
        return 'changes.settledReason';
      case 'pending':
      case 'kept':
      case 'reverted':
        return 'changes.settledReason';
      default:
        return 'changes.settledReason';
    }
  }

  blockState(block: ChangeBlockBody): ChangeRecordState {
    return block.state ?? 'pending';
  }

  /** A reverted block is done: hide it instead of offering a second revert. */
  visibleBlocks(record: ChangeRecordBody): ChangeBlockBody[] {
    return (record.blocks ?? []).filter((block) => (block.state ?? 'pending') !== 'reverted');
  }

  /** Word-highlighted lines for one block's before/after text. */
  blockLines(block: ChangeBlockBody): BlockDiffLine[] {
    return blockDiff(block.oldText ?? '', block.newText ?? '');
  }

  async keepRecord(record: ChangeRecordBody): Promise<void> {
    await this.changes.keep(record.id);
  }

  async keepBlock(record: ChangeRecordBody, block: ChangeBlockBody): Promise<void> {
    await this.changes.keepBlock(record.id, block.id);
  }

  async revertBlock(record: ChangeRecordBody, block: ChangeBlockBody): Promise<void> {
    await this.changes.revertBlock(record.id, block.id);
  }

  /** Keeps every pending change across all files and discards all undo records. */
  async keepAll(): Promise<void> {
    const count = this.changes.pendingCount();
    if (count === 0) {
      return;
    }
    const confirmed = await this.confirm({
      titleKey: 'changes.keepAllTitle',
      messageKey: 'changes.confirmKeepAll',
      messageParams: { count },
      confirmKey: 'changes.keepAll',
      confirmColor: 'primary',
    });
    if (confirmed) {
      await this.changes.keepAll();
    }
  }

  /** Reverts every pending change across all files, newest-first. */
  async revertAll(): Promise<void> {
    const count = this.changes.pendingCount();
    if (count === 0) {
      return;
    }
    const confirmed = await this.confirm({
      titleKey: 'changes.revertAllTitle',
      messageKey: 'changes.confirmRevertAll',
      messageParams: { count },
      confirmKey: 'changes.revertAll',
      confirmColor: 'warn',
    });
    if (confirmed) {
      await this.changes.revertAll();
    }
  }

  /** Reverts every undecided block in the file; kept content stays. */
  async revertAllPending(record: ChangeRecordBody): Promise<void> {
    const confirmed = await this.confirm({
      titleKey: 'changes.revertAllPendingTitle',
      messageKey: 'changes.confirmRevertAllPending',
      messageParams: { record: record.path },
      confirmKey: 'changes.revertAllPending',
      confirmColor: 'warn',
    });
    if (!confirmed) {
      return;
    }
    await this.changes.revert(record.id);
  }

  private async confirm(data: {
    titleKey: string;
    messageKey: string;
    messageParams: Record<string, string | number>;
    confirmKey: string;
    confirmColor: 'primary' | 'warn';
  }): Promise<boolean> {
    const ref = this.dialog.open(ConfirmDialogComponent, { width: '480px', data });
    const result = (await firstValueFrom(ref.afterClosed())) as boolean | undefined;
    return result === true;
  }
}
