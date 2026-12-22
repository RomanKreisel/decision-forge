import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { signal, type WritableSignal } from '@angular/core';
import { of } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatDialog } from '@angular/material/dialog';
import { TranslocoPipe } from '@jsverse/transloco';

import { ChangesPageComponent } from './changes-page.component';
import { ChangesService, type ChangeBlockBody, type ChangeGroupBody, type ChangeRecordBody } from '../../core/changes.service';
import { PageHeadlineService } from '../../core/page-headline.service';
import { UiPreferencesService } from '../../core/ui-preferences.service';
import { translocoProviders } from '../../core/transloco.config';

function block(id: string, state: ChangeBlockBody['state'] = 'pending', oldText = 'old', newText = 'new'): ChangeBlockBody {
  return {
    id,
    path: 'docs/adr/wal.md',
    oldStartLine: 1,
    oldLineCount: 1,
    newStartLine: 1,
    newLineCount: 1,
    oldText,
    newText,
    beforeText: "context above",
    afterText: "context below",
    state,
  };
}

type FixtureRecord = ChangeRecordBody & {
  oldContent: string;
  newContent: string;
};

function record(
  id: string,
  state: ChangeRecordBody['state'],
  path = 'docs/adr/wal.md',
  timestamp = '2026-11-21T10:00:00Z',
  blocks: ChangeBlockBody[] = [block(`${id}-b1`)],
  title = `Title ${id}`,
): FixtureRecord {
  return {
    id,
    chainId: `chain-${id}`,
    groupId: 'g1',
    runId: 'r1',
    turnId: 't1',
    timestamp,
    target: 'adr',
    operation: 'update',
    path,
    title,
    adrUuid: id,
    state,
    blocked: state === 'blocked',
    blockCount: blocks.length,
    revertible: state === 'pending',
    sequence: 1,
    stale: state === 'stale',
    added: 1,
    removed: 1,
    blocks,
    oldContent: 'first content\n',
    newContent: 'final content\n',
  };
}

const recordA = record('c1', 'pending', 'docs/adr/wal.md', '2026-11-21T10:00:00Z', [
  block('c1-b1', 'pending', 'We use SQLite for storage.\n', 'We use DuckDB for storage.\n'),
  block('c1-b2'),
]);
const recordB = record('c2', 'pending', 'docs/adr/queue.md', '2026-11-21T10:05:00Z');

function group(records: ChangeRecordBody[]): ChangeGroupBody {
  return {
    id: 'g1',
    summary: 'Update the WAL decision',
    runId: 'r1',
    turnId: 't1',
    timestamp: '2026-11-21T10:00:00Z',
    records,
  };
}

describe('ChangesPageComponent', () => {
  let fixture: ComponentFixture<ChangesPageComponent>;
  let page: ChangesPageComponent;
  let groups: WritableSignal<ChangeGroupBody[]>;
  let error: WritableSignal<string | null>;
  let dialogResult: boolean | undefined;
  const reviewMode = signal<'blocks' | 'file'>('blocks');
  let dialogData: unknown[];
  let serviceMock: {
    load: ReturnType<typeof vi.fn>;
    keep: ReturnType<typeof vi.fn>;
    revert: ReturnType<typeof vi.fn>;
    keepBlock: ReturnType<typeof vi.fn>;
    revertBlock: ReturnType<typeof vi.fn>;
    keepAll: ReturnType<typeof vi.fn>;
    revertAll: ReturnType<typeof vi.fn>;
    pendingCount: () => number;
    busy: () => null;
    records: () => ChangeRecordBody[];
    record: (id: string) => ChangeRecordBody | undefined;
    detail: () => undefined;
    loadDetail: ReturnType<typeof vi.fn>;
  };

  beforeEach(() => {
    groups = signal<ChangeGroupBody[]>([group([recordA, recordB])]);
    error = signal<string | null>(null);
    dialogResult = true;
    reviewMode.set('blocks');
    dialogData = [];
    serviceMock = {
      load: vi.fn(async () => undefined),
      keep: vi.fn(async () => true),
      revert: vi.fn(async () => true),
      keepBlock: vi.fn(async () => true),
      revertBlock: vi.fn(async () => true),
      keepAll: vi.fn(async () => true),
      revertAll: vi.fn(async () => true),
      pendingCount: () => groups().flatMap((entry) => entry.records).filter((entry) => entry.state === 'pending').length,
      busy: () => null,
      records: () => groups().flatMap((entry) => entry.records),
      record: (id: string) => groups().flatMap((entry) => entry.records).find((candidate) => candidate.id === id),
      detail: () => undefined,
      loadDetail: vi.fn(async () => undefined),
    };

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        provideRouter([]),
        { provide: ChangesService, useValue: { ...serviceMock, groups, loading: signal(false), error } as unknown as ChangesService },
        { provide: UiPreferencesService, useValue: { reviewMode, setReviewMode: (mode: 'blocks' | 'file') => reviewMode.set(mode) } as unknown as UiPreferencesService },
        {
          provide: PageHeadlineService,
          useValue: { setHeadline: vi.fn(), registerRefresh: vi.fn() },
        },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: convertToParamMap({}) }, queryParamMap: of(convertToParamMap({})) },
        },
        {
          provide: MatDialog,
          useValue: {
            open: vi.fn((_component: unknown, config: { data: unknown }) => {
              dialogData.push(config.data);
              return { afterClosed: () => of(dialogResult) };
            }),
          },
        },
      ],
    });

    TestBed.overrideComponent(ChangesPageComponent, {
      set: { imports: [TranslocoPipe, MatButtonModule, MatIconModule] },
    });

    fixture = TestBed.createComponent(ChangesPageComponent);
    page = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('shows one selectable row per file and selects the newest first', () => {
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-testid="changes-file-c1"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="changes-file-c2"]')).toBeTruthy();
    expect(page.selectedRecordId()).toBe('c2');
    expect(element.querySelector('select')).toBeNull();
  });

  it('shows the ADR title in the rail and the context around a block', () => {
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-testid="changes-file-c2"]')?.textContent).toContain('Title c2');
    page.selectRecord('c1');
    fixture.detectChanges();
    const diff = element.querySelector('[data-testid="changes-block-diff-c1-b1"]') as HTMLElement;
    expect(diff.querySelectorAll('.context')).toHaveLength(2);
    expect(diff.textContent).toContain('context above');
    expect(diff.textContent).toContain('context below');
  });

  it('can switch from block diffs to the whole file', () => {
    page.selectRecord('c1');
    fixture.detectChanges();
    const toggle = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="changes-show-whole-file"]') as HTMLButtonElement;
    toggle.click();
    fixture.detectChanges();
    const whole = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="changes-whole-file"]') as HTMLElement;
    expect(whole.textContent).toContain('final content');
    expect(whole.querySelector('.word-del')?.textContent).toContain('first');
    expect(whole.querySelector('.word-ins')?.textContent).toContain('final');
  });

  it('detects a block that only adds or removes the final newline', () => {
    expect(page.newlineChange(block('n1', 'pending', 'line\n', 'line'))).toBe('removed');
    expect(page.newlineChange(block('n2', 'pending', 'line', 'line\n'))).toBe('added');
  });

  it('shows one line number for unchanged rows and both only when shifted', () => {
    expect(page.lineNumber({ kind: 'same', segments: [], oldLine: 12, newLine: 12 })).toBe('12');
    expect(page.lineNumber({ kind: 'change', segments: [], oldLine: 12, newLine: 13 })).toBe('12·13');
    expect(page.lineNumber({ kind: 'add', segments: [], newLine: 5 })).toBe('5');
    expect(page.lineNumber({ kind: 'del', segments: [], oldLine: 5 })).toBe('5');
  });

  it('selects a file through the change query parameter', () => {
    page.selectRecord('c1');
    fixture.detectChanges();
    expect(page.selectedRecordId()).toBe('c1');
    expect((fixture.nativeElement as HTMLElement).querySelector('[data-testid="changes-detail"]')).toBeTruthy();
  });

  it('renders block diffs with word-level highlighting', () => {
    page.selectRecord('c1');
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    const diff = element.querySelector('[data-testid="changes-block-diff-c1-b1"]') as HTMLElement;
    expect(diff).toBeTruthy();
    expect(diff.querySelector('.word-del')?.textContent).toContain('SQLite');
    expect(diff.querySelector('.word-ins')?.textContent).toContain('DuckDB');
    expect(diff.textContent).toContain('We use');
    expect(element.querySelector('[data-testid="changes-block-keep-c1-b1"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="changes-block-revert-c1-b1"]')).toBeTruthy();
  });

  it('keeps and reverts a block through the shared service', async () => {
    await page.keepBlock(recordA, recordA.blocks?.[0]!);
    await page.revertBlock(recordA, recordA.blocks?.[1]!);
    expect(serviceMock.keepBlock).toHaveBeenCalledWith('c1', 'c1-b1');
    expect(serviceMock.revertBlock).toHaveBeenCalledWith('c1', 'c1-b2');
  });

  it('keeps the whole file and reverts all undecided changes through the shared service', async () => {
    await page.keepRecord(recordA);
    await page.revertAllPending(recordA);
    expect(serviceMock.keep).toHaveBeenCalledWith('c1');
    expect(dialogData).toHaveLength(1);
    expect(dialogData[0]).toMatchObject({ messageKey: 'changes.confirmRevertAllPending' });
    expect(serviceMock.revert).toHaveBeenCalledWith('c1');
  });

  it('keeps or reverts every pending change after confirmation', async () => {
    await page.keepAll();
    expect(dialogData[0]).toMatchObject({ messageKey: 'changes.confirmKeepAll', messageParams: { count: 2 } });
    expect(serviceMock.keepAll).toHaveBeenCalledTimes(1);

    await page.revertAll();
    expect(dialogData[1]).toMatchObject({ messageKey: 'changes.confirmRevertAll', messageParams: { count: 2 } });
    expect(serviceMock.revertAll).toHaveBeenCalledTimes(1);
  });

  it('hides a reverted block instead of offering a second revert', () => {
    groups.set([group([{ ...recordA, blocks: [block('keep-b', 'pending'), block('revert-b', 'reverted')] }])]);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-testid="changes-block-keep-b"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="changes-block-revert-b"]')).toBeNull();
  });

  it('shows the stale reason and no block actions for a withdrawn file', () => {
    groups.set([group([{ ...recordA, state: 'stale' }])]);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-testid="changes-reason"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="changes-block-keep-c1-b1"]')).toBeNull();
  });

  it('shows the empty state when nothing is pending', () => {
    groups.set([]);
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('[data-testid="changes-empty"]')).toBeTruthy();
  });

  it('surfaces a journal error banner', () => {
    error.set('errors.chat.changesFailed');
    fixture.detectChanges();
    const banner = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="changes-error"]');
    expect(banner).toBeTruthy();
    expect(banner?.getAttribute('role')).toBe('alert');
  });

  it('falls back to a readable filename when a record has no title', () => {
    expect(page.fileTitle({ ...recordA, title: undefined })).toBe('wal');
    expect(page.fileTitle({ ...recordA, title: '  ' })).toBe('wal');
  });

  it('shows blocked-by references and restore warnings', () => {
    groups.set([
      group([
        {
          ...recordA,
          state: 'blocked',
          blocked: true,
          blockedBy: ['c2'],
          blockedReason: 'A later edit conflicts.',
          restoreWarning: 'This removes two lines.',
        },
      ]),
    ]);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[data-testid="changes-blocked-by"]')?.textContent).toContain('c2');
    expect(element.querySelector('[data-testid="changes-warning"]')?.textContent).toContain(
      'This removes two lines.',
    );
    expect(element.querySelector('[data-testid="changes-reason"]')?.textContent).toContain(
      'A later edit conflicts.',
    );
  });

  it('marks a trailing newline change in a block and in the whole file', () => {
    groups.set([
      group([
        record('newline', 'pending', 'docs/adr/newline.md', '2026-11-21T10:00:00Z', [
          block('newline-b', 'pending', 'line\n', 'line'),
        ]),
      ]),
    ]);
    groups()[0]!.records[0]!.oldContent = 'line\n';
    groups()[0]!.records[0]!.newContent = 'line';
    fixture.detectChanges();
    (
      (fixture.nativeElement as HTMLElement).querySelector(
        '[data-testid="changes-show-whole-file"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[data-testid="changes-whole-file-newline"]')?.textContent).toContain(
      'newline',
    );
  });

  it('marks a trailing newline change when only the block carries it', () => {
    groups.set([
      group([
        record('newline', 'pending', 'docs/adr/newline.md', '2026-11-21T10:00:00Z', [
          block('newline-b', 'pending', 'line\n', 'line'),
        ]),
      ]),
    ]);
    const onlyRecord = groups()[0]!.records[0]!;
    onlyRecord.oldContent = '';
    onlyRecord.newContent = '';
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[data-testid="changes-newline-note"]')?.textContent).toContain('newline');
  });

  it('does not confirm or mutate bulk actions when nothing is pending', async () => {
    groups.set([group([{ ...recordA, state: 'kept', blocks: [] }])]);
    fixture.detectChanges();
    dialogData = [];

    await page.keepAll();
    await page.revertAll();

    expect(dialogData).toHaveLength(0);
    expect(serviceMock.keepAll).not.toHaveBeenCalled();
    expect(serviceMock.revertAll).not.toHaveBeenCalled();
  });

  it('does not mutate when the user cancels a confirmation', async () => {
    dialogResult = false;

    await page.keepAll();
    await page.keepRecord(recordA);
    await page.revertAllPending(recordA);
    await page.revertAll();

    expect(serviceMock.keepAll).not.toHaveBeenCalled();
    expect(serviceMock.revert).not.toHaveBeenCalled();
    expect(serviceMock.revertAll).not.toHaveBeenCalled();
    // Whole-file keep does not require confirmation.
    expect(serviceMock.keep).toHaveBeenCalledWith('c1');
  });

  it('ignores selection of an unknown record id', () => {
    page.selectRecord('does-not-exist');
    fixture.detectChanges();
    expect(page.selectedRecordId()).toBe('c2');
  });
});
