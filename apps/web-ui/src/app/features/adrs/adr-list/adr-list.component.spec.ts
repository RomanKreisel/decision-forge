import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { ActivatedRoute, Router, convertToParamMap } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { NoopAnimationsModule } from '@angular/platform-browser/animations';
import { signal } from '@angular/core';
import { BehaviorSubject } from 'rxjs';
import { AdrListComponent } from './adr-list.component';
import { AdrService } from '../../../core/adr.service';
import { ConfigService } from '../../../core/config.service';
import { AiSearchService } from '../../../core/ai-search.service';
import { CLOCK, SystemClock } from '../../../core/clock.token';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { UiPreferencesService } from '../../../core/ui-preferences.service';
import { translocoProviders } from '../../../core/transloco.config';
import type { AdrListItem } from '../../../core/model/adr.model';

const UUID_A = '11111111-1111-4111-8111-111111111111';
const UUID_B = '22222222-2222-4222-8222-222222222222';
const UUID_C = '33333333-3333-4333-8333-333333333333';
const UUID_D = '44444444-4444-4444-8444-444444444444';

const items: AdrListItem[] = [
  { id: UUID_A, title: 'Alpha Decision', status: 'accepted', date: '2026-11-01' },
  { id: UUID_B, title: 'Beta Decision', status: 'proposed', date: '2026-11-02' },
];

const inactiveItems: AdrListItem[] = [
  { id: UUID_C, title: 'Gamma Decision', status: 'deprecated', date: '2026-11-03' },
  { id: UUID_D, title: 'Delta Decision', status: 'rejected', date: '2026-11-04' },
];

function routerMock() {
  return {
    navigate: vi.fn(),
    createUrlTree: vi.fn((commands: unknown[]) => ({ commands })),
    serializeUrl: vi.fn((tree: { commands: unknown[] }) => {
      const parts = tree.commands.flat().map(String).filter(part => part !== '');
      return '/' + parts.join('/').replace(/^\/+/, '');
    }),
  };
}

describe('AdrListComponent', () => {
  const queryParamMap = new BehaviorSubject(convertToParamMap({}));
  const rows = signal<AdrListItem[]>([]);
  const loading = signal(false);
  const loadError = signal<unknown>(undefined);
  const reload = vi.fn();
  const router = routerMock();
  const aiSearch = { search: vi.fn() };
  let aiEnabled = false;
  let aiKeyConfigured = false;
  let aiProvider = 'openrouter';
  const providerDescriptors = [
    { id: 'openrouter', selectable: true, defaults: { chatModel: '', summaryModel: '', searchModel: '', embeddingModel: '' } },
    { id: 'ollama', selectable: true, keyless: true, hasCatalog: true, defaults: { chatModel: '', summaryModel: '', searchModel: '', embeddingModel: '' } },
  ];

  beforeEach(() => {
    queryParamMap.next(convertToParamMap({}));
    rows.set([]);
    loading.set(false);
    loadError.set(undefined);
    reload.mockClear();
    router.navigate.mockClear();
    aiSearch.search.mockReset();
    aiEnabled = false;
    aiKeyConfigured = false;
    aiProvider = 'openrouter';

    const adrService = {
      adrs: { value: rows, isLoading: loading, error: loadError, hasValue: () => loadError() === undefined, reload },
    } as unknown as AdrService;

    TestBed.configureTestingModule({
      imports: [NoopAnimationsModule],
      providers: [
        ...translocoProviders,
        { provide: AdrService, useValue: adrService },
        {
          provide: ConfigService,
          useValue: {
            config: { value: () => ({ config: { aiEnabled } }) },
            keyStatus: { value: () => (aiKeyConfigured ? { configured: true } : undefined) },
            currentConfig: () => ({ aiEnabled, aiProvider, aiProviderDescriptors: providerDescriptors, labels: ['Process', 'Technology'] }),
            currentKeyStatus: () => (aiKeyConfigured ? { configured: true } : undefined),
          },
        },
        { provide: AiSearchService, useValue: aiSearch },
        { provide: CLOCK, useClass: SystemClock },
        { provide: PageHeadlineService, useClass: PageHeadlineService },
        {
          provide: UiPreferencesService,
          useValue: {
            searchAnswerCollapsed: signal(false),
            setSearchAnswerCollapsed: vi.fn(),
          },
        },
        { provide: Title, useValue: { setTitle: vi.fn() } },
        {
          provide: ActivatedRoute,
          useValue: {
            queryParamMap: queryParamMap.asObservable(),
            snapshot: { queryParamMap: convertToParamMap({}) },
          },
        },
        { provide: Router, useValue: router },
      ],
    });
  });

  function create(): { component: AdrListComponent; element: HTMLElement; fixture: ComponentFixture<AdrListComponent> } {
    const fixture = TestBed.createComponent(AdrListComponent);
    fixture.detectChanges();
    return { component: fixture.componentInstance, element: fixture.nativeElement as HTMLElement, fixture };
  }

  it('renders rows from the single corpus', () => {
    rows.set(items);
    const { component } = create();
    expect(component.rows().map(r => r.title)).toEqual(['Alpha Decision', 'Beta Decision']);
  });

  it('links each row to its canonical /adrs/<uuid>_<slug> read route', () => {
    rows.set(items);
    const { element } = create();
    const links = [...element.querySelectorAll<HTMLAnchorElement>('a.row-link')];
    const hrefs = links.map(a => a.getAttribute('href')).sort();
    expect(hrefs).toEqual([
      `/adrs/${UUID_A}_alpha-decision`,
      `/adrs/${UUID_B}_beta-decision`,
    ].sort());
  });

  it('always renders the New ADR link', () => {
    const { element } = create();
    const newLink = element.querySelector<HTMLAnchorElement>('.new-adr-link');
    expect(newLink?.getAttribute('href')).toBe('/adrs/new');
  });

  it('shows the skeleton only on the first load', () => {
    loading.set(true);
    rows.set([]);
    const { component, element } = create();
    expect(component.firstLoad()).toBe(true);
    expect(element.querySelector('.skeleton-rows')).toBeTruthy();

    rows.set(items);
    loading.set(false);
    expect(component.firstLoad()).toBe(false);
  });

  it('shows the load-failed banner and retries', () => {
    loadError.set(new Error('errors.adr.loadFailed'));
    const { element, component } = create();
    expect(element.querySelector('.error-banner')?.textContent).toContain('Loading ADRs failed');

    element.querySelector<HTMLButtonElement>('.error-banner button')?.click();
    expect(reload).toHaveBeenCalled();
    expect(component.rows()).toEqual([]);
  });

  it('ignores a stale ?orgs= query parameter', () => {
    queryParamMap.next(convertToParamMap({ orgs: 'old-org-uuid' }));
    rows.set(items);
    const { component } = create();
    expect(component.rows()).toHaveLength(2);
  });

  it('filters by status', () => {
    rows.set(items);
    const { component } = create();
    component.statuses.set(['accepted']);
    expect(component.rows().map(r => r.id)).toEqual([UUID_A]);
  });

  it('shows only proposed and accepted ADRs by default', () => {
    rows.set([...items, ...inactiveItems]);
    const { component } = create();
    expect(component.statuses()).toEqual(['proposed', 'accepted']);
    expect(component.rows().map(r => r.id)).toEqual([UUID_A, UUID_B]);
    // The default selection is still surfaced as an active status filter.
    expect(component.activeFilterCount()).toBe(1);
  });

  it('honours an explicit status query parameter', () => {
    queryParamMap.next(convertToParamMap({ status: 'deprecated' }));
    rows.set([...items, ...inactiveItems]);
    const { component } = create();
    expect(component.rows().map(r => r.id)).toEqual([UUID_C]);
  });

  it('scopes status counts to the search filter', () => {
    rows.set([...items, ...inactiveItems]);
    const { component } = create();

    component.setSearchTerm('decision');
    expect(component.statusCounts()).toEqual({
      proposed: 1,
      accepted: 1,
      deprecated: 1,
      superseded: 0,
      rejected: 1,
    });

    component.setSearchTerm('alpha');
    expect(component.statusCounts()).toEqual({
      proposed: 0,
      accepted: 1,
      deprecated: 0,
      superseded: 0,
      rejected: 0,
    });
    expect(component.rows().map(r => r.id)).toEqual([UUID_A]);
  });

  it('shows the number of ADRs currently displayed', () => {
    rows.set([...items, ...inactiveItems]);
    const { element } = create();
    expect(element.querySelector('.result-count')?.textContent).toContain('Showing 2 of 4');
  });

  it('filters rows by the search term across title, status, and date', () => {
    rows.set(items);
    const { component } = create();

    component.setSearchTerm('alpha');
    expect(component.rows().map(row => row.id)).toEqual([UUID_A]);
    expect(component.searchMatchCount()).toBe(1);

    component.setSearchTerm('2026-11-02');
    expect(component.rows().map(row => row.id)).toEqual([UUID_B]);
  });

  it('clears the search and restores the full corpus', () => {
    rows.set(items);
    const { component } = create();
    component.setSearchTerm('alpha');
    expect(component.rows()).toHaveLength(1);

    component.clearSearch();
    expect(component.rows()).toHaveLength(2);
  });

  it('offers AI search for a keyless provider without a stored key', () => {
    aiEnabled = true;
    aiKeyConfigured = false;
    aiProvider = 'ollama';
    const { element } = create();
    expect(element.querySelector('[data-testid="list-search-mode-ai"]')).toBeTruthy();
  });

  it('runs AI search in place and renders ranked results', async () => {
    aiEnabled = true;
    aiKeyConfigured = true;
    aiSearch.search.mockResolvedValue({
      answer: 'Use Alpha.',
      hits: [{ id: UUID_A, reference: 'adr://a', title: 'Alpha Decision', status: 'accepted', date: '2026-11-01', rating: 'high' }],
      eligibleCount: 1,
      statusCounts: { accepted: 1, proposed: 1 },
    });
    const { component, element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    (element.querySelector('[data-testid="list-search-mode-ai"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(aiSearch.search).toHaveBeenCalled());
    fixture.detectChanges();
    expect(component.rows().map((row) => row.id)).toEqual([UUID_A]);
    expect(element.querySelector('[data-testid="search-answer"]')?.textContent).toContain('Use Alpha.');
    expect(element.querySelector('[data-testid="search-match"]')?.textContent).toContain('Strong');
    expect(document.activeElement).toBe(input);
  });
  it('uses the semantic corpus counts and refilters hits on status changes', async () => {
    aiEnabled = true;
    aiKeyConfigured = true;
    rows.set(items);
    aiSearch.search.mockResolvedValue({
      answer: '',
      hits: [{ id: UUID_A, reference: 'adr://a', title: 'Alpha Decision', status: 'accepted', date: '2026-11-01', rating: 'high' }],
      eligibleCount: 1,
      statusCounts: { accepted: 1, proposed: 2 },
    });
    const { component, element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    (element.querySelector('[data-testid="list-search-mode-ai"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(aiSearch.search).toHaveBeenCalled());
    fixture.detectChanges();
    expect(component.statusCounts()).toMatchObject({ accepted: 1, proposed: 2 });
    expect(component.rows()).toHaveLength(1);

    component.toggleStatus('accepted');
    await vi.waitFor(() => expect(aiSearch.search).toHaveBeenCalledTimes(2));
    expect(component.rows()).toHaveLength(0);
    expect(aiSearch.search).toHaveBeenLastCalledWith('alpha', ['proposed']);
  });

  it('falls back to keyword rows with a notice when the semantic call fails', async () => {
    aiEnabled = true;
    aiKeyConfigured = true;
    rows.set(items);
    aiSearch.search.mockResolvedValue({
      answer: '', hits: [], eligibleCount: 0, statusCounts: {}, fallback: true,
      fallbackReason: 'rerank model failed: HTTP 404 · model not found',
    });
    const { component, element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    (element.querySelector('[data-testid="list-search-mode-ai"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(component.notice()).toBe('search.aiUnavailable'));
    fixture.detectChanges();
    expect(component.semanticActive()).toBe(false);
    expect(component.rows().map((row) => row.id)).toEqual([UUID_A]);
    expect(component.noticeDetail()).toContain('rerank model failed');
    expect(element.querySelector('[data-testid="search-notice"]')?.textContent).toContain('model not found');
  });

  it('shows summary fallback hits with a dedicated notice while staying in AI mode', async () => {
    aiEnabled = true;
    aiKeyConfigured = true;
    rows.set(items);
    aiSearch.search.mockResolvedValue({
      answer: 'Use Alpha.',
      hits: [{ id: UUID_A, reference: 'adr://a', title: 'Alpha Decision', status: 'accepted', date: '2026-11-01', rating: 'high' }],
      eligibleCount: 2,
      statusCounts: { accepted: 1, proposed: 1 },
      fallback: false,
      fallbackKind: 'embeddings',
      fallbackReason: 'embedding provider unavailable',
    });
    const { component, element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    (element.querySelector('[data-testid="list-search-mode-ai"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(component.notice()).toBe('search.aiEmbeddingFallback'));
    fixture.detectChanges();
    expect(component.semanticActive()).toBe(true);
    expect(component.noticeDetail()).toContain('embedding provider unavailable');
    expect(component.rows().map((row) => row.id)).toEqual([UUID_A]);
    expect(element.querySelector('[data-testid="search-answer"]')?.textContent).toContain('Use Alpha.');
  });

  it('runs one semantic request when switching to AI with a query', async () => {
    aiEnabled = true;
    aiKeyConfigured = true;
    aiSearch.search.mockResolvedValue({
      answer: '', hits: [], eligibleCount: 0, statusCounts: {},
    });
    const { element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    (element.querySelector('[data-testid="list-search-mode-ai"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(aiSearch.search).toHaveBeenCalled());
    fixture.detectChanges();
    expect(aiSearch.search).toHaveBeenCalledTimes(1);
  });

  it('filters rows by label and counts the configured labels', () => {
    rows.set([
      { id: UUID_A, title: 'Alpha Decision', status: 'accepted', date: '2026-11-01', labels: ['Process'] },
      { id: UUID_B, title: 'Beta Decision', status: 'proposed', date: '2026-11-02', labels: ['Process', 'Technology'] },
    ]);
    const { component } = create();
    expect(component.labelCounts()).toEqual({ Process: 2, Technology: 1 });
    expect(component.rows()).toHaveLength(2);

    component.toggleLabel('Technology');
    expect(component.rows().map((row) => row.id)).toEqual([UUID_B]);
    expect(component.activeFilterCount()).toBe(2);

    component.clearLabelFilter();
    expect(component.rows()).toHaveLength(2);
  });

  it('collapses the filter panel by default and expands it on demand', () => {
    rows.set(items);
    const { element, fixture } = create();
    expect(element.querySelector('[data-testid="filter-panel"]')).toBeNull();
    const toggle = element.querySelector('[data-testid="filter-toggle"]') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    toggle.click();
    fixture.detectChanges();

    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(element.querySelector('[data-testid="filter-panel"]')).toBeTruthy();
    expect(element.querySelectorAll('.label-filter-chip')).toHaveLength(3);
  });

  it('commits the search when the search button is clicked', () => {
    rows.set(items);
    const { component, element, fixture } = create();
    const input = element.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'alpha';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (element.querySelector('[data-testid="search-submit"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(component.rows().map((row) => row.id)).toEqual([UUID_A]);
    expect(component.searchTerm()).toBe('alpha');
  });

});
