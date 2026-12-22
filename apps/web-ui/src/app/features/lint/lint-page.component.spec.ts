import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { MatDialog } from '@angular/material/dialog';
import { provideRouter } from '@angular/router';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { of } from 'rxjs';
import { translocoProviders } from '../../core/transloco.config';
import { LintService } from '../../core/lint.service';
import { AttachmentService } from '../../core/attachment.service';
import { PageHeadlineService } from '../../core/page-headline.service';
import type { FixLintBody, LintFileBody, LintFindingBody } from '../../core/api/generated';
import { LintPageComponent } from './lint-page.component';

function finding(overrides: Partial<LintFindingBody> = {}): LintFindingBody {
  return {
    code: 'titleRequired',
    severity: 'error',
    message: 'raw message',
    field: 'title',
    target: 'ADR',
    line: 1,
    autoFixable: false,
    ...overrides,
  };
}

function file(overrides: Partial<LintFileBody> = {}): LintFileBody {
  return {
    path: 'docs/adr/one.md',
    adrUuid: 'adr-1',
    findings: [finding()],
    ...overrides,
  };
}

describe('LintPageComponent', () => {
  let start: ReturnType<typeof vi.fn>;
  let fix: ReturnType<typeof vi.fn>;
  let refreshNow: ReturnType<typeof vi.fn>;
  let deleteAttachment: ReturnType<typeof vi.fn>;
  let openDialog: ReturnType<typeof vi.fn>;
  let dialogResult: unknown;
  let setHeadline: ReturnType<typeof vi.fn>;

  let errors: ReturnType<typeof signal<number>>;
  let warnings: ReturnType<typeof signal<number>>;
  let fixable: ReturnType<typeof signal<number>>;
  let fixing: ReturnType<typeof signal<boolean>>;
  let loaded: ReturnType<typeof signal<boolean>>;
  let clean: ReturnType<typeof signal<boolean>>;
  let files: ReturnType<typeof signal<LintFileBody[]>>;
  let lastFixReport: ReturnType<typeof signal<FixLintBody | undefined>>;

  beforeEach(() => {
    start = vi.fn();
    fix = vi.fn(async () => undefined);
    refreshNow = vi.fn();
    deleteAttachment = vi.fn(async () => undefined);
    dialogResult = true;
    openDialog = vi.fn(() => ({ afterClosed: () => of(dialogResult) }));
    setHeadline = vi.fn();
    errors = signal(2);
    warnings = signal(1);
    fixable = signal(1);
    fixing = signal(false);
    loaded = signal(true);
    clean = signal(false);
    files = signal([file()]);
    lastFixReport = signal<FixLintBody | undefined>(undefined);

    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        provideRouter([]),
        {
          provide: LintService,
          useValue: {
            errorCount: errors,
            warningCount: warnings,
            fixableCount: fixable,
            totalCount: signal(3),
            fixing,
            loaded,
            clean,
            files,
            lastFixReport,
            start,
            fix,
            refreshNow,
          },
        },
        { provide: AttachmentService, useValue: { delete: deleteAttachment } as unknown as AttachmentService },
        { provide: PageHeadlineService, useValue: { setHeadline } as unknown as PageHeadlineService },
        { provide: MatDialog, useValue: { open: openDialog } as unknown as MatDialog },
      ],
    });
  });

  function render() {
    const fixture = TestBed.createComponent(LintPageComponent);
    fixture.detectChanges();
    return {
      fixture,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('starts linting and publishes the page headline', () => {
    const { element } = render();

    expect(start).toHaveBeenCalledTimes(1);
    expect(setHeadline).toHaveBeenCalled();
    expect(element.querySelector('[data-testid="lint-summary"]')?.textContent).toContain('2 error(s)');
    expect(element.querySelector('[data-testid="lint-summary"]')?.textContent).toContain('1 warning(s)');
  });

  it('shows a loading state until the first report arrives', () => {
    loaded.set(false);
    const { element } = render();

    expect(element.querySelector('[data-testid="lint-loading"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="lint-empty"]')).toBeNull();
  });

  it('shows the empty state for a clean corpus', () => {
    clean.set(true);
    const { element } = render();

    expect(element.querySelector('[data-testid="lint-empty"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="lint-file-docs/adr/one.md"]')).toBeNull();
  });

  it('groups findings by file, shows severities, auto-fixable badges, and edit links', () => {
    files.set([
      file({
        findings: [
          finding({ code: 'titleRequired', autoFixable: true }),
          finding({ code: 'brandNewRule', severity: 'warning', message: 'Server message', field: 'status' }),
        ],
      }),
    ]);
    const { element } = render();
    const article = element.querySelector('[data-testid="lint-file-docs/adr/one.md"]') as HTMLElement;
    const rows = article.querySelectorAll('tbody tr');

    expect(rows).toHaveLength(2);
    expect(rows[0]?.classList.contains('auto-fixable')).toBe(true);
    expect(article.querySelector('[data-testid="lint-fixable-0"]')).toBeTruthy();
    expect(rows[0]?.textContent).toContain('A title is required');
    expect(rows[1]?.textContent).toContain('Server message');
    expect(rows[1]?.querySelector('.severity.error')).toBeNull();
    const edit = article.querySelector('[data-testid="lint-edit-docs/adr/one.md-0"]') as HTMLAnchorElement;
    expect(edit.getAttribute('href')).toContain('/adrs/adr-1/edit');
    expect(edit.getAttribute('href')).toContain('focus=title');
  });

  it('offers deletion for attachment findings and refreshes after confirmed deletion', async () => {
    files.set([
      file({
        findings: [
          finding({
            code: 'attachmentUnreferenced',
            action: 'delete-attachment',
            attachmentOwner: 'adr-1',
            attachmentFilename: 'old.png',
          }),
        ],
      }),
    ]);
    const { fixture, element } = render();

    (element.querySelector('[data-testid="lint-delete-docs/adr/one.md-0"]') as HTMLButtonElement).click();
    await fixture.whenStable();

    expect(openDialog).toHaveBeenCalled();
    expect(deleteAttachment).toHaveBeenCalledWith('adr-1', 'old.png');
    expect(refreshNow).toHaveBeenCalledTimes(1);
  });

  it('does not delete an attachment when the confirmation is cancelled', async () => {
    files.set([
      file({
        findings: [
          finding({
            code: 'attachmentUnreferenced',
            action: 'delete-attachment',
            attachmentOwner: 'adr-1',
            attachmentFilename: 'old.png',
          }),
        ],
      }),
    ]);
    dialogResult = false;
    const { fixture, element } = render();

    (element.querySelector('[data-testid="lint-delete-docs/adr/one.md-0"]') as HTMLButtonElement).click();
    await fixture.whenStable();

    expect(deleteAttachment).not.toHaveBeenCalled();
    expect(refreshNow).not.toHaveBeenCalled();
  });

  it('invokes the fixer and refresh actions from the header', async () => {
    const { fixture, element } = render();

    (element.querySelector('[data-testid="lint-refresh"]') as HTMLButtonElement).click();
    expect(refreshNow).toHaveBeenCalledTimes(1);

    (element.querySelector('[data-testid="lint-fix"]') as HTMLButtonElement).click();
    await fixture.whenStable();
    expect(fix).toHaveBeenCalledTimes(1);
  });

  it('disables the fix button when nothing is fixable or a fix is running', () => {
    fixable.set(0);
    let { fixture, element } = render();
    expect((element.querySelector('[data-testid="lint-fix"]') as HTMLButtonElement).disabled).toBe(true);
    fixture.destroy();

    fixable.set(1);
    fixing.set(true);
    ({ fixture, element } = render());
    expect((element.querySelector('[data-testid="lint-fix"]') as HTMLButtonElement).disabled).toBe(true);
  });

  it('renders the last fix report for renames and rewritten references', () => {
    lastFixReport.set({
      corpusRevision: 2,
      errorCount: 0,
      warningCount: 0,
      remaining: [],
      renamed: [{ uuid: 'u-1', from: 'old.md', to: 'new.md' }],
      referencesRewritten: ['docs/adr/b.md'],
    });
    const { element } = render();
    const report = element.querySelector('[data-testid="lint-fix-report"]');

    expect(report?.textContent).toContain('old.md');
    expect(report?.textContent).toContain('new.md');
    expect(report?.textContent).toContain('docs/adr/b.md');
  });

  it('renders an empty fix report when nothing changed', () => {
    lastFixReport.set({
      corpusRevision: 2,
      errorCount: 0,
      warningCount: 0,
      remaining: [],
      renamed: [],
      referencesRewritten: [],
    });
    const { element } = render();

    expect(element.querySelector('[data-testid="lint-fix-report"]')?.textContent).toContain(
      'Nothing to auto-fix.',
    );
  });

  it('falls back to the server message for codes without a translation', () => {
    const { fixture } = render();
    const component = fixture.componentInstance;

    expect(component.lintMessage(finding({ code: 'brandNewRule', message: 'Server message' }))).toBe(
      'Server message',
    );
    expect(component.lintMessage(finding({ code: 'titleRequired', message: 'raw' }))).toContain(
      'A title is required',
    );
  });
});
