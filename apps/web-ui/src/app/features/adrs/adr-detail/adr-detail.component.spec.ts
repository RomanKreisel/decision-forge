import { Component, input, signal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { provideRouter, RouterLink } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdrDetailComponent } from './adr-detail.component';
import { AdrService } from '../../../core/adr.service';
import { AdrPreviewService } from '../../../core/adr-preview.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { UiPreferencesService } from '../../../core/ui-preferences.service';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { ExportService } from '../../../core/export.service';
import { translocoProviders } from '../../../core/transloco.config';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { TranslocoPipe } from '@jsverse/transloco';
import { SkeletonComponent } from '../../../shared/skeleton/skeleton.component';
import { AiAnswerCardComponent } from '../../../shared/ai-answer-card/ai-answer-card.component';
import type { AdrDetailResource } from '../../../core/adr.service';
import type { AdrDetail, AdrListItem } from '../../../core/model/adr.model';

const UUID = '11111111-1111-4111-8111-111111111111';
const TARGET_UUID = '22222222-2222-4222-8222-222222222222';

@Component({
  selector: 'df-markdown',
  standalone: true,
  template: '<div class="md-stub">{{ markdown() }}</div>',
})
class MarkdownStubComponent {
  readonly markdown = input<string>('');
}

const adr: AdrDetail = {
  id: UUID,
  title: 'Use SQLite for local storage',
  status: 'accepted',
  supersededBy: `adr://${TARGET_UUID}/new-storage.md`,
  date: '2026-11-01',
  'decision-makers': [{ name: 'Alice', email: 'alice@test.com', stance: 'agree' }],
  notes: 'Keep it local.',
  body: '## Context\n\nThe ADR body.',
};

class ResourceMock<T> {
  readonly reload = vi.fn();
  private readonly valueSignal = signal<T | undefined>(undefined);
  private readonly errorSignal = signal<unknown>(undefined);
  private readonly loadingSignal = signal(false);

  value = (): T | undefined => this.valueSignal();
  error = (): unknown => this.errorSignal();
  isLoading = (): boolean => this.loadingSignal();
  hasValue = (): boolean => this.valueSignal() !== undefined && this.errorSignal() === undefined;
  status = (): string => (this.valueSignal() === undefined ? 'loading' : 'resolved');
  setValue(value: T | undefined): void {
    this.valueSignal.set(value);
  }
  setLoading(value: boolean): void {
    this.loadingSignal.set(value);
  }
  setError(value: unknown): void {
    this.errorSignal.set(value);
  }
}

describe('AdrDetailComponent', () => {
  const resource = new ResourceMock<AdrDetailResource>();
  const adrList = signal<AdrListItem[]>([]);
  const headline = { setHeadline: vi.fn(), registerRefresh: vi.fn() };
  const chatAvailable = signal(false);
  const preview = vi.fn(async () => 'A short AI preview.');
  const prefs = { adrPreviewCollapsed: signal(false), setAdrPreviewCollapsed: vi.fn() };
  const printStarting = signal(false);
  const printError = signal<{ key: string; message?: string } | null>(null);
  const printOne = vi.fn(async (_id: string, _lang: string): Promise<string | undefined> => undefined);
  const clearPrintError = vi.fn();
  const cancelPrintOne = vi.fn();
  const exportService = {
    printStarting,
    printError,
    printOne,
    clearPrintError,
    cancelPrintOne,
  };

  beforeEach(() => {
    vi.restoreAllMocks();
    resource.reload.mockClear();
    resource.setValue(undefined);
    resource.setLoading(false);
    resource.setError(undefined);
    adrList.set([]);
    headline.setHeadline.mockClear();
    headline.registerRefresh.mockClear();
    chatAvailable.set(false);
    preview.mockClear();
    prefs.adrPreviewCollapsed.set(false);
    prefs.setAdrPreviewCollapsed.mockClear();
    printStarting.set(false);
    printError.set(null);
    printOne.mockReset();
    printOne.mockResolvedValue(undefined);
    clearPrintError.mockClear();
    cancelPrintOne.mockClear();

    const adrService = {
      adrs: { value: adrList, isLoading: () => false, error: () => undefined, hasValue: () => true, reload: vi.fn() },
      getAdrResource: vi.fn(() => resource),
    } as unknown as AdrService;

    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        provideRouter([]),
        { provide: AdrService, useValue: adrService },
        { provide: PageHeadlineService, useValue: headline },
        { provide: AdrPreviewService, useValue: { preview } },
        { provide: ChatStateService, useValue: { available: chatAvailable } },
        { provide: UiPreferencesService, useValue: prefs },
        { provide: ExportService, useValue: exportService },
        { provide: Title, useValue: { setTitle: vi.fn() } },
      ],
    });

    TestBed.overrideComponent(AdrDetailComponent, {
      set: {
        imports: [
          MatButtonModule,
          MatIconModule,
          MatProgressSpinnerModule,
          RouterLink,
          TranslocoPipe,
          SkeletonComponent,
          AiAnswerCardComponent,
          MarkdownStubComponent,
        ],
      },
    });
  });

  function create(idSlug = `${UUID}_use-sqlite-for-local-storage`): ComponentFixture<AdrDetailComponent> {
    const fixture = TestBed.createComponent(AdrDetailComponent);
    fixture.componentRef.setInput('idSlug', idSlug);
    fixture.detectChanges();
    return fixture;
  }

  it('shows skeleton blocks for the AI summary and TOC while the ADR loads', () => {
    chatAvailable.set(true);
    resource.setLoading(true);
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[aria-busy="true"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="adr-loading-ai"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="adr-loading-toc"]')).toBeTruthy();
  });

  it('omits the AI skeleton when AI is unavailable', () => {
    resource.setLoading(true);
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[data-testid="adr-loading-toc"]')).toBeTruthy();
    expect(element.querySelector('[data-testid="adr-loading-ai"]')).toBeNull();
  });

  it('shows a collapsible AI preview when chat is available', async () => {
    chatAvailable.set(true);
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();

    await vi.waitFor(() => {
      expect((fixture.nativeElement as HTMLElement).textContent).toContain('A short AI preview.');
    });
    expect(preview).toHaveBeenCalledWith(UUID);
    const card = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="adr-ai-preview"]') as HTMLElement;
    expect(card).toBeTruthy();
    (card.querySelector('.answer-toggle') as HTMLButtonElement).click();
    expect(prefs.setAdrPreviewCollapsed).toHaveBeenCalledWith(true);
  });

  it('shows the server reason when the AI preview fails', async () => {
    chatAvailable.set(true);
    preview.mockRejectedValueOnce({ error: { detail: 'ADR preview failed: model not found' } });
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();

    await vi.waitFor(() => {
      expect((fixture.nativeElement as HTMLElement).textContent).toContain('AI summary unavailable');
    });
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('model not found');
  });

  it('renders the title, status, date and body of the ADR', () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('h1')?.textContent).toContain('Use SQLite for local storage');
    expect(element.textContent).toContain('Accepted');
    expect(element.textContent).toContain('2026-11-01');
    expect(element.querySelector('.role-summary')?.textContent).toContain('Alice');
    expect(element.querySelector('.md-stub')?.textContent).toContain('The ADR body.');
    expect(headline.setHeadline).toHaveBeenCalledWith('Use SQLite for local storage');
  });

  it('summarizes roles like the editor header', () => {
    resource.setValue({
      detail: {
        ...adr,
        'decision-makers': [
          { name: 'Ada Lovelace', email: 'ada@example.com' },
          { name: 'Grace Hopper', email: 'grace@example.com' },
          { name: 'Alan Turing', email: 'alan@example.com' },
          { name: 'Edsger Dijkstra', email: 'edsger@example.com' },
        ],
      },
      etag: '"etag"',
    });
    const fixture = create();
    const summary = (fixture.nativeElement as HTMLElement).querySelector('.role-summary');

    expect(summary?.textContent).toContain('Ada, Grace, Alan +1');
  });

  it('shows 0 in the header when there is no role member', () => {
    resource.setValue({ detail: { ...adr, 'decision-makers': [] }, etag: '"etag"' });
    const fixture = create();
    const summary = (fixture.nativeElement as HTMLElement).querySelector('.role-summary');

    expect(summary?.textContent).toContain('0');
  });

  it('links to the canonical edit route', () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const link = (fixture.nativeElement as HTMLElement).querySelector<HTMLAnchorElement>('a.edit-link');
    expect(link?.getAttribute('href')).toBe(`/adrs/${UUID}_use-sqlite-for-local-storage/edit`);
  });

  it('resolves the superseding ADR to its read view', () => {
    adrList.set([{ id: TARGET_UUID, title: 'New storage decision', status: 'proposed', date: '2026-11-10' }]);
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const note = (fixture.nativeElement as HTMLElement).querySelector('.superseded-note');
    const link = note?.querySelector<HTMLAnchorElement>('a');

    expect(note?.textContent).toContain('Superseded by');
    expect(link?.textContent).toContain('New storage decision');
    expect(link?.getAttribute('href')).toBe(`/adrs/${TARGET_UUID}_new-storage-decision`);
  });

  it('shows notes and roles in the collapsed metadata block', () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('details.metadata')?.textContent).toContain('Keep it local.');
    expect(element.querySelector('details.metadata')?.textContent).toContain('Alice');
    expect(element.querySelector('details.metadata')?.textContent).toContain('Agree');
    expect(element.querySelector('details.metadata')?.hasAttribute('open')).toBe(false);
  });

  it('renders an error state and reloads on retry', () => {
    resource.setError(new Error('errors.adr.loadDetailFailed'));
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[role="alert"]')?.textContent).toContain('Failed to load the ADR.');
    element.querySelector<HTMLButtonElement>('button')?.click();
    expect(resource.reload).toHaveBeenCalled();
  });

  function exportTab(): {
    opener: unknown;
    location: { href: string };
    addEventListener: ReturnType<typeof vi.fn>;
    close: ReturnType<typeof vi.fn>;
    focus: ReturnType<typeof vi.fn>;
    print: ReturnType<typeof vi.fn>;
  } {
    return {
      opener: {},
      location: { href: '' },
      addEventListener: vi.fn(),
      close: vi.fn(),
      focus: vi.fn(),
      print: vi.fn(),
    };
  }

  it('prepares a print job for the ADR and opens the print view', async () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const tab = exportTab();
    const openSpy = vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window);
    printOne.mockResolvedValue('/api/export/jobs/job-1/print');

    (fixture.nativeElement as HTMLElement)
      .querySelector<HTMLButtonElement>('[data-testid="adr-export-pdf"]')
      ?.click();

    await vi.waitFor(() => expect(printOne).toHaveBeenCalledWith(UUID, 'en'));
    expect(clearPrintError).toHaveBeenCalledOnce();
    await vi.waitFor(() => expect(tab.location.href).toBe('/api/export/jobs/job-1/print'));
    expect(tab.opener).toBeNull();
    openSpy.mockRestore();
  });

  it('shows a localized error and closes the tab when the print job fails', async () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    const tab = exportTab();
    vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window);
    printError.set({ key: 'export.errors.printTooLarge', message: 'too large' });

    (fixture.nativeElement as HTMLElement)
      .querySelector<HTMLButtonElement>('[data-testid="adr-export-pdf"]')
      ?.click();

    await vi.waitFor(() => expect(tab.close).toHaveBeenCalledOnce());
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'The print view could not be prepared.',
    );
  });

  it('disables the export PDF action while a print job is running', () => {
    resource.setValue({ detail: adr, etag: '"etag"' });
    const fixture = create();
    printStarting.set(true);
    fixture.detectChanges();

    const button = (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>(
      '[data-testid="adr-export-pdf"]',
    );
    expect(button?.disabled).toBe(true);
    expect(button?.textContent).toContain('Preparing print view');
  });
});
