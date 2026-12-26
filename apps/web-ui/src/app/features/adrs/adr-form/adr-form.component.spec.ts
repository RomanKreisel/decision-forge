import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { Router } from '@angular/router';
import { signal, type ResourceRef } from '@angular/core';
import { EMPTY, of, type Observable } from 'rxjs';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatDatepickerModule } from '@angular/material/datepicker';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatIconModule } from '@angular/material/icon';
import { MatSidenavModule } from '@angular/material/sidenav';
import { MatTooltipModule } from '@angular/material/tooltip';
import { FormField } from '@angular/forms/signals';
import { MatSnackBar } from '@angular/material/snack-bar';
import { MatDialog } from '@angular/material/dialog';
import { provideNativeDateAdapter } from '@angular/material/core';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { Title } from '@angular/platform-browser';
import { AdrFormComponent } from './adr-form.component';
import { AdrSchemaRejectedError } from '../../../core/errors';
import { AdrService, type AdrDetailResource } from '../../../core/adr.service';
import { ConfigService, type ConfigResource } from '../../../core/config.service';
import { AdrTemplateService, type AdrTemplateResource } from '../../../core/adr-template.service';
import { LogService, ConsoleLogService } from '../../../core/log.service';
import { CLOCK, type Clock } from '../../../core/clock.token';
import { joinAdrDocument } from '../../../core/adr-document';
import { MarkdownComponent } from '../../../shared/markdown/markdown.component';
import { LintFindingsComponent } from '../../../shared/lint-findings/lint-findings.component';
import { AttachmentsPanelComponent } from '../attachments-panel/attachments-panel.component';
import { AttachmentService } from '../../../core/attachment.service';
import { TranslocoPipe } from '@jsverse/transloco';
import { translocoProviders } from '../../../core/transloco.config';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { EditorStateService } from '../../../core/editor-state.service';
import { DataRefreshService } from '../../../core/data-refresh.service';
import type { AdrDetail, AdrListItem } from '../../../core/model/adr.model';
import type { ProjectConfig } from '../../../core/model/config.model';


class ResourceMock<T> {
  readonly reload = vi.fn();
  readonly set = vi.fn();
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
}

const adrA: AdrDetail = {
  id: 'adr-a',
  title: 'Alpha Decision',
  status: 'accepted',
  supersededBy: '',
  date: '2026-11-01',
  'decision-makers': [{ name: 'Alice', email: 'alice@test.com' }],
  notes: '',
  body: '## Context\n\nAlpha body.',
};

const adrB: AdrDetail = {
  ...adrA,
  id: 'adr-b',
  title: 'Beta Decision',
  body: '## Context\n\nBeta body.',
};

const templateContent = `---
id: "<uuid-v4>"
status: "<status>"
date: <YYYY-MM-DD>
---

# <concise statement of what was decided>

## Context

Template body.
`;
const templateBody = '## Context\n\nTemplate body.\n';
const secondTemplateContent = `---
id: "<uuid-v4>"
status: "<status>"
supersededBy: ""
date: <YYYY-MM-DD>
decision-makers: []
notes: |
---

# <concise statement of what was decided>

## Context

Second template body.
`;
const secondTemplateBody = '## Context\n\nSecond template body.\n';

const projectConfig: ProjectConfig = {
  version: 1,
  adrDir: 'docs/adr',
  attachments: { maxFileBytes: 10485760 },
  labels: [],
  templates: [
    { name: 'Default ADR template', path: 'templates/adr-template.md' },
    { name: 'Second template', path: 'templates/second.md' },
  ],
  aiProvider: 'openrouter',
  aiEnabled: false,
  sidecarAutoUpdate: true,
  aiEmbeddingModel: 'openai/text-embedding-3-small',
  aiChatModel: 'openai/gpt-6-luna',
  aiSummaryModel: 'openai/gpt-6-luna',
  aiChatSystemPrompt: 'You are a decision-record assistant.',
  aiSearchModel: 'openai/gpt-6-luna',
  aiSearchPrompt: 'Rank the candidates.',
  aiSearchAnswerPrompt: 'Answer from the candidates.',
  aiCostCapUsd: 0.5,
  aiRunTimeoutSeconds: 600,
  aiWebSearchProvider: 'wikipedia',
  serverPrompts: [],
  aiProviderDescriptors: [
    {
      id: 'openrouter',
      labelKey: 'settings.providerOpenrouter',
      keyURL: 'https://openrouter.ai/keys',
      selectable: true,
      defaults: {
        chatModel: 'openai/gpt-6-luna',
        summaryModel: 'openai/gpt-6-luna',
        searchModel: 'openai/gpt-6-luna',
        embeddingModel: 'openai/text-embedding-3-small',
      },
    },
  ],
  supportedAiProviders: ['openrouter'],
  webSearchProviders: ['wikipedia', 'tavily'],
  webSearchProviderDescriptors: [
    {
      id: 'wikipedia',
      labelKey: 'settings.webSearchProvider.wikipedia',
      requiresKey: false,
    },
    {
      id: 'tavily',
      labelKey: 'settings.webSearchProvider.tavily',
      keyURL: 'https://app.tavily.com/home',
      requiresKey: true,
    },
  ],
};

describe('AdrFormComponent', () => {
  let fixture: ComponentFixture<AdrFormComponent>;
  let component: AdrFormComponent;
  let routerMock: { url: string; events: Observable<unknown>; navigate: ReturnType<typeof vi.fn> };
  let snackBarMock: { open: ReturnType<typeof vi.fn> };
  let dialogMock: { open: ReturnType<typeof vi.fn> };
  let adrResource: ResourceMock<AdrDetailResource>;
  let configResource: ResourceMock<ConfigResource>;
  let templateResource: ResourceMock<AdrTemplateResource>;
  let templateSelectMock: ReturnType<typeof vi.fn>;
  let serviceMock: {
    createAdr: ReturnType<typeof vi.fn>;
    updateAdr: ReturnType<typeof vi.fn>;
    validateAdr: ReturnType<typeof vi.fn>;
    validateAdrEdit: ReturnType<typeof vi.fn>;
  };
  let agentWriting: ReturnType<typeof signal<boolean>>;
  const listItems = signal<AdrListItem[]>([adrA, adrB]);

  const fixedNow = new Date(2026, 10, 1, 12, 0, 0);
  const fakeClock: Clock = {
    now: () => new Date(fixedNow),
    toISOString: () => fixedNow.toISOString(),
    parse: (value: string) => Date.parse(value),
  };

  beforeEach(() => {
    routerMock = { url: '/', events: EMPTY, navigate: vi.fn() };
    snackBarMock = { open: vi.fn() };
    dialogMock = { open: vi.fn(() => ({ afterClosed: () => of('cancel') })) };
    adrResource = new ResourceMock<AdrDetailResource>();
    configResource = new ResourceMock<ConfigResource>();
    configResource.setValue({ config: projectConfig, etag: '"config-etag"' });
    templateResource = new ResourceMock<AdrTemplateResource>();
    templateSelectMock = vi.fn();
    agentWriting = signal(false);
    templateResource.setValue({
      template: { name: 'Default ADR template', path: 'templates/adr-template.md', content: templateContent },
      etag: '"template-etag"',
    });
    serviceMock = {
      createAdr: vi.fn(async (payload: AdrDetail) => ({
        detail: { ...adrA, ...payload },
        etag: '"created-etag"',
      })),
      updateAdr: vi.fn(async (_id: string, payload: AdrDetail, etag: string) => ({
        detail: { ...adrA, ...payload },
        etag,
      })),
      validateAdr: vi.fn(async () => []),
      validateAdrEdit: vi.fn(async () => []),
    };

    const adrService = {
      adrs: { value: listItems, isLoading: () => false, error: () => undefined, hasValue: () => true, reload: vi.fn() },
      getAdrResource: vi.fn(() => adrResource as unknown as ResourceRef<AdrDetailResource | undefined>),
      createAdr: serviceMock.createAdr,
      updateAdr: serviceMock.updateAdr,
      validateAdr: serviceMock.validateAdr,
      validateAdrEdit: serviceMock.validateAdrEdit,
    };

    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        provideNativeDateAdapter(),
        { provide: CLOCK, useValue: fakeClock },
        { provide: Router, useValue: routerMock },
        { provide: MatSnackBar, useValue: snackBarMock },
        { provide: MatDialog, useValue: dialogMock },
        { provide: LogService, useClass: ConsoleLogService },
        { provide: AdrService, useValue: adrService as unknown as AdrService },
        {
          provide: ConfigService,
          useValue: {
            config: configResource as unknown as ResourceRef<ConfigResource | undefined>,
            currentConfig: () => (configResource.hasValue() ? configResource.value()?.config : undefined),
            currentKeyStatus: () => undefined,
          } as unknown as ConfigService,
        },
        {
          provide: AdrTemplateService,
          useValue: {
            template: templateResource as unknown as ResourceRef<AdrTemplateResource | undefined>,
            select: templateSelectMock,
            validateTemplate: vi.fn(async () => []),
            updateTemplate: vi.fn(),
            resetTemplate: vi.fn(),
          } as unknown as AdrTemplateService,
        },
        { provide: Title, useValue: { setTitle: vi.fn() } },
        { provide: ChatStateService, useValue: { agentWriting } as unknown as ChatStateService },
        {
          provide: AttachmentService,
          useValue: {
            list: vi.fn(async () => []),
            upload: vi.fn(),
            replace: vi.fn(),
            rename: vi.fn(),
            delete: vi.fn(),
            fetchBytes: vi.fn(),
          } as unknown as AttachmentService,
        },
        {
          provide: PageHeadlineService,
          useValue: { setHeadline: vi.fn(), registerRefresh: vi.fn() },
        },
      ],
    });

    TestBed.overrideComponent(AdrFormComponent, {
      set: {
        imports: [
          FormField,
          MatButtonModule,
          MatCardModule,
          MatFormFieldModule,
          MatInputModule,
          MatSelectModule,
          MatDatepickerModule,
          MatAutocompleteModule,
          MatIconModule,
          MatSidenavModule,
          MatTooltipModule,
          TranslocoPipe,
          MarkdownComponent,
          LintFindingsComponent,
          AttachmentsPanelComponent,
        ],
      },
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  function mount(idSlug?: string): void {
    fixture = TestBed.createComponent(AdrFormComponent);
    component = fixture.componentInstance;
    if (idSlug !== undefined) {
      fixture.componentRef.setInput('idSlug', idSlug);
    }
    fixture.detectChanges();
  }

  /**
   * The form settles through Angular effects after a resource signal changes.
   * Poll with change detection so the test is not racing the effect scheduler
   * under a loaded suite.
   */
  async function waitFor(assertion: () => void, timeout = 15_000): Promise<void> {
    await vi.waitFor(() => {
      fixture.detectChanges();
      assertion();
    }, timeout);
  }

  it('starts in create mode with the first template and a picker when several exist', () => {
    mount();
    expect(component.mode()).toBe('create');
    expect(component.selectedTemplateName()).toBe('Default ADR template');
    expect(component.templates().length).toBe(2);
    expect(component.showTemplatePicker()).toBe(true);
    expect(fixture.nativeElement.querySelector('.template-select')).toBeTruthy();
    expect(component.form.body().value()).toBe(joinAdrDocument('', templateBody));
  });

  it('hides the template picker when only one template is configured', () => {
    configResource.setValue({
      config: {
        ...projectConfig,
        templates: [{ name: 'Default ADR template', path: 'templates/adr-template.md' }],
      },
      etag: '"one-template"',
    });

    mount();

    expect(component.templates().length).toBe(1);
    expect(component.showTemplatePicker()).toBe(false);
    expect(fixture.nativeElement.querySelector('.template-select')).toBeNull();
  });

  it('switches to another template without confirmation when the form is clean', async () => {
    mount();
    templateResource.setValue({
      template: { name: 'Second template', path: 'templates/second.md', content: secondTemplateContent },
      etag: '"second-template"',
    });

    await component.onTemplateSelected('Second template');
    fixture.detectChanges();

    expect(dialogMock.open).not.toHaveBeenCalled();
    expect(templateSelectMock).toHaveBeenCalledWith('Second template');
    expect(component.selectedTemplateName()).toBe('Second template');
    expect(component.form.body().value()).toBe(joinAdrDocument('', secondTemplateBody));
  });

  it('confirms before replacing a modified ADR and keeps it when the user stays', async () => {
    mount();
    component.form.body().value.set(joinAdrDocument('Typed title', 'My changes.'));
    templateResource.setValue({
      template: { name: 'Second template', path: 'templates/second.md', content: secondTemplateContent },
      etag: '"second-template"',
    });
    dialogMock.open.mockReturnValueOnce({ afterClosed: () => of('stay') });

    await component.onTemplateSelected('Second template');
    fixture.detectChanges();

    expect(dialogMock.open).toHaveBeenCalled();
    expect(component.selectedTemplateName()).toBe('Default ADR template');
    expect(component.form.body().value()).toContain('My changes.');
  });

  it('replaces the body after the user confirms the template change', async () => {
    mount();
    component.form.body().value.set(joinAdrDocument('Typed title', 'My changes.'));
    templateResource.setValue({
      template: { name: 'Second template', path: 'templates/second.md', content: secondTemplateContent },
      etag: '"second-template"',
    });
    dialogMock.open.mockReturnValueOnce({ afterClosed: () => of('change') });

    await component.onTemplateSelected('Second template');
    fixture.detectChanges();

    expect(component.selectedTemplateName()).toBe('Second template');
    expect(component.form.body().value()).toBe(joinAdrDocument('', secondTemplateBody));
  });

  it('does not offer a template picker when editing an existing ADR', () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });

    mount('adr-a_alpha-decision');

    expect(component.mode()).toBe('edit');
    expect(component.showTemplatePicker()).toBe(false);
    expect(fixture.nativeElement.querySelector('.template-select')).toBeNull();
  });

  it('seeds the template when it arrives after the form was created', async () => {
    templateResource.setValue(undefined);
    mount();
    expect(component.form.body().value()).toBe(joinAdrDocument('', ''));

    templateResource.setValue({
      template: { name: 'Default ADR template', path: 'templates/adr-template.md', content: templateContent },
      etag: '"template-etag"',
    });

    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument('', templateBody));
    });
  });

  it('prefills the form from the loaded ADR', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');

    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    expect(component.etag()).toBe('"etag-a"');
  });

  it('summarizes roles as the first names of the first three', () => {
    mount();
    component.model.update(model => ({
      ...model,
      roles: [
        { role: 'decision-makers', name: 'Ada Lovelace', email: 'ada@example.com', stance: '' },
        { role: 'consulted', name: 'Grace Hopper', email: 'grace@example.com', stance: '' },
        { role: 'informed', name: 'Alan Turing', email: 'alan@example.com', stance: '' },
      ],
    }));

    expect(component.roleSummary()).toBe('Ada, Grace, Alan');
  });

  it('adds an overflow count beyond three role members', () => {
    mount();
    component.model.update(model => ({
      ...model,
      roles: [
        { role: 'decision-makers', name: 'Ada Lovelace', email: 'ada@example.com', stance: '' },
        { role: 'consulted', name: 'Grace Hopper', email: 'grace@example.com', stance: '' },
        { role: 'informed', name: 'Alan Turing', email: 'alan@example.com', stance: '' },
        { role: 'decision-makers', name: 'Edsger Dijkstra', email: 'edsger@example.com', stance: '' },
        { role: 'consulted', name: 'Barbara Liskov', email: 'barbara@example.com', stance: '' },
      ],
    }));

    expect(component.roleSummary()).toBe('Ada, Grace, Alan +2');
  });

  it('shows 0 only when there is no role member', () => {
    mount();
    component.model.update(model => ({ ...model, roles: [] }));
    expect(component.roleSummary()).toBe('0');

    component.model.update(model => ({
      ...model,
      roles: [{ role: 'decision-makers', name: 'Ada Lovelace', email: 'ada@example.com', stance: '' }],
    }));
    expect(component.roleSummary()).toBe('Ada');
  });

  it('re-prefills when the router reuses the component for another ADR', async () => {    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });

    fixture.componentRef.setInput('idSlug', 'adr-b_beta-decision');
    adrResource.setValue({ detail: adrB, etag: '"etag-b"' });
    fixture.detectChanges();

    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrB.title, adrB.body));
    });
    expect(component.etag()).toBe('"etag-b"');
  });

  it('caps the date picker at today', () => {
    mount();

    const dateInput = fixture.nativeElement.querySelector('.adr-date-input') as HTMLInputElement;
    expect(dateInput.hasAttribute('max')).toBe(true);
    expect(component.maxDate().getTime()).toBe(new Date(2026, 10, 1).getTime());
  });

  it('blocks editing and saving while an existing ADR is refreshing', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });

    adrResource.setLoading(true);
    fixture.detectChanges();

    const form = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    expect(component.isRefreshing()).toBe(true);
    expect(form.hasAttribute('inert')).toBe(true);
    expect(form.getAttribute('aria-busy')).toBe('true');
    expect(fixture.nativeElement.querySelector('.refresh-banner')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('button[type="submit"]').disabled).toBe(true);

    await component.save();
    expect(serviceMock.validateAdrEdit).not.toHaveBeenCalled();

    adrResource.setLoading(false);
    fixture.detectChanges();
    expect(form.hasAttribute('inert')).toBe(false);
    expect(form.getAttribute('aria-busy')).toBe('false');
  });

  it('ignores a stale detail value that does not belong to the routed ADR', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-b_beta-decision');

    // The form settles asynchronously after the resource/template effects run;
    // poll instead of racing a single macrotask under a loaded test suite.
    await waitFor(() => {
      fixture.detectChanges();
      expect(component.form.body().value()).toBe('');
    });
  });

  it('replaces a stale URL slug without adding a history entry', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_outdated-slug');

    await waitFor(() => {
      expect(routerMock.navigate).toHaveBeenCalledWith(['/adrs/adr-a_alpha-decision/edit'], { replaceUrl: true });
    });
  });

  it('updates the ADR and navigates to the canonical route', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });

    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    await component.save();

    expect(serviceMock.validateAdrEdit).toHaveBeenCalled();
    expect(serviceMock.updateAdr).toHaveBeenCalledWith(
      'adr-a',
      expect.objectContaining({ title: 'Alpha Renamed', body: adrA.body }),
      '"etag-a"',
    );
    expect(adrResource.set).toHaveBeenCalled();
    expect(routerMock.navigate).toHaveBeenCalledWith(['/adrs/adr-a_alpha-renamed']);
  });

  it('prompts before unload only while the ADR has unsaved changes', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });

    const cleanEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(cleanEvent);
    expect(cleanEvent.defaultPrevented).toBe(false);

    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    const dirtyEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(dirtyEvent);
    expect(dirtyEvent.defaultPrevented).toBe(true);
    fixture.destroy();
  });

  it('keeps edits made while save is in flight and does not navigate or mark clean', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    let resolveUpdate: (value: AdrDetailResource) => void = () => undefined;
    serviceMock.updateAdr.mockReturnValueOnce(new Promise((resolve) => {
      resolveUpdate = resolve;
    }));

    const saving = component.save();
    await waitFor(() => expect(serviceMock.updateAdr).toHaveBeenCalled());
    fixture.detectChanges();

    expect(component.isSaving()).toBe(true);
    const form = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    expect(form.hasAttribute('inert')).toBe(true);
    expect(form.getAttribute('aria-busy')).toBe('true');
    expect(fixture.nativeElement.querySelector('button[type="submit"]').disabled).toBe(true);

    component.form.body().value.set(joinAdrDocument('Alpha Renamed Again', adrA.body));
    resolveUpdate({
      detail: { ...adrA, title: 'Alpha Renamed', body: adrA.body },
      etag: '"etag-next"',
    });
    await saving;
    fixture.detectChanges();

    expect(component.isSaving()).toBe(false);
    expect(component.isDirty()).toBe(true);
    expect(routerMock.navigate).not.toHaveBeenCalled();
    expect(component.form.body().value()).toContain('Alpha Renamed Again');
  });

  it('keeps edits made while create is in flight and updates the created ADR next', async () => {
    mount();
    component.form.body().value.set(joinAdrDocument('New Decision', templateBody));
    let resolveCreate: (value: AdrDetailResource) => void = () => undefined;
    serviceMock.createAdr.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveCreate = resolve;
      }),
    );

    const saving = component.save();
    await waitFor(() => expect(serviceMock.createAdr).toHaveBeenCalled());
    fixture.detectChanges();
    const payload = serviceMock.createAdr.mock.calls[0]?.[0] as AdrDetail;
    expect(payload.title).toBe('New Decision');

    component.form.body().value.set(joinAdrDocument('Changed While Creating', templateBody));
    resolveCreate({
      detail: { ...adrA, ...payload, title: 'New Decision' },
      etag: '"created-etag"',
    });
    await saving;
    fixture.detectChanges();

    expect(component.mode()).toBe('edit');
    expect(component.uuid()).toBe(payload.id);
    expect(component.isDirty()).toBe(true);
    expect(component.form.body().value()).toContain('Changed While Creating');
    expect(routerMock.navigate).not.toHaveBeenCalled();

    await component.save();
    fixture.detectChanges();

    expect(serviceMock.createAdr).toHaveBeenCalledTimes(1);
    expect(serviceMock.updateAdr).toHaveBeenCalledWith(
      payload.id,
      expect.objectContaining({ id: payload.id, title: 'Changed While Creating' }),
      '"created-etag"',
    );
  });

  it('keeps edits made while a clean background reload is in flight', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    const refresh = TestBed.inject(DataRefreshService);
    refresh.notifyCorpusChange();
    await waitFor(() => expect(adrResource.reload).toHaveBeenCalled());

    // The user starts typing before the reload response arrives.
    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    fixture.detectChanges();
    adrResource.setValue({
      detail: { ...adrA, body: '## Context\n\nExternal body.' },
      etag: '"etag-external"',
    });

    await waitFor(() => expect(component.externalChange()).toBe(true));
    expect(component.form.body().value()).toBe(joinAdrDocument('Alpha Renamed', adrA.body));
    expect(component.isDirty()).toBe(true);
  });

  it('applies a clean background reload without scheduling another reload', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    adrResource.reload.mockClear();
    const refresh = TestBed.inject(DataRefreshService);
    refresh.notifyCorpusChange();
    await waitFor(() => expect(adrResource.reload).toHaveBeenCalledTimes(1));

    adrResource.setValue({
      detail: { ...adrA, body: '## Context\n\nFresh body.' },
      etag: '"etag-b"',
    });
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, '## Context\n\nFresh body.'));
    });
    fixture.detectChanges();
    await waitFor(() => expect(adrResource.reload).toHaveBeenCalledTimes(1));
  });

  it('reloads the external content after the user confirms discarding edits', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    fixture.detectChanges();

    const refresh = TestBed.inject(DataRefreshService);
    refresh.notifyCorpusChange();
    await waitFor(() => expect(component.externalChange()).toBe(true));
    expect(adrResource.reload).not.toHaveBeenCalled();

    component.reloadFromDisk();
    expect(component.externalChange()).toBe(false);
    expect(adrResource.reload).toHaveBeenCalled();
    adrResource.setValue({
      detail: { ...adrA, body: '## Context\n\nExternal body.' },
      etag: '"etag-external"',
    });

    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, '## Context\n\nExternal body.'));
    });
    expect(component.isDirty()).toBe(false);
  });

  it('saves a title change even when validation reports a filename finding', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    serviceMock.validateAdrEdit.mockResolvedValueOnce([
      {
        line: 0,
        severity: 'error',
        code: 'filenameTitleMismatch',
        field: 'filename',
        target: '',
        message: 'filename title portion "alpha-decision" does not match',
      },
    ]);

    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    await component.save();
    fixture.detectChanges();

    expect(serviceMock.updateAdr).toHaveBeenCalledWith(
      'adr-a',
      expect.objectContaining({ title: 'Alpha Renamed' }),
      '"etag-a"',
    );
    expect(fixture.nativeElement.querySelector('[data-testid="adr-filename-banner"]')).not.toBeNull();
  });

  it('creates the ADR and navigates to the canonical route', async () => {
    mount();
    component.form.body().value.set(joinAdrDocument('New Decision', templateBody));

    await component.save();

    expect(serviceMock.validateAdr).toHaveBeenCalled();
    expect(serviceMock.createAdr).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'New Decision', body: templateBody }),
    );
    expect(serviceMock.updateAdr).not.toHaveBeenCalled();
    expect(routerMock.navigate).toHaveBeenCalledWith([expect.stringMatching(/^\/adrs\/[0-9a-f-]{36}_new-decision$/)]);
  });

  it('explains a schema-rejected save and keeps the draft', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });

    serviceMock.updateAdr.mockRejectedValueOnce(
      new AdrSchemaRejectedError('body.decision-makers[0].email: expected value to be an email'),
    );
    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    await component.save();

    expect(snackBarMock.open).toHaveBeenCalledWith(
      expect.stringContaining('body.decision-makers[0].email'),
      undefined,
      expect.anything(),
    );
    expect(component.schemaRejection()).toContain('body.decision-makers[0].email');
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });

  it('blocks the save when validation returns an error finding', async () => {
    serviceMock.validateAdr.mockResolvedValueOnce([
      { line: 0, code: 'titleRequired', field: 'title', severity: 'error', target: '', message: 'required' },
    ]);
    mount();
    component.form.body().value.set(joinAdrDocument('New Decision', templateBody));

    await component.save();

    expect(serviceMock.createAdr).not.toHaveBeenCalled();
    expect(snackBarMock.open).toHaveBeenCalled();
  });

  it('publishes its dirty ADR id for the chat dirty-target guard', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    const editorState = TestBed.inject(EditorStateService);

    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));
    fixture.detectChanges();
    TestBed.flushEffects();

    await waitFor(() => {
      expect(editorState.hasDirtyForm()).toBe(true);
    });
    expect(editorState.dirtyAdrId()).toBe('adr-a');
  });

  it('makes the whole editor shell inert while the assistant writes', () => {
    mount('adr-a_alpha-decision');
    agentWriting.set(true);
    fixture.detectChanges();

    const shell = fixture.nativeElement.querySelector('.editor-shell-form') as HTMLFormElement;
    expect(shell.hasAttribute('inert')).toBe(true);
    expect(fixture.nativeElement.querySelector('[data-testid="editor-agent-writing"]')).toBeTruthy();

    agentWriting.set(false);
    fixture.detectChanges();
    expect(shell.hasAttribute('inert')).toBe(false);
  });

  it('saves in place for the chat without navigating away', async () => {
    adrResource.setValue({ detail: adrA, etag: '"etag-a"' });
    mount('adr-a_alpha-decision');
    await waitFor(() => {
      expect(component.form.body().value()).toBe(joinAdrDocument(adrA.title, adrA.body));
    });
    component.form.body().value.set(joinAdrDocument('Alpha Renamed', adrA.body));

    await expect(component.saveForChat()).resolves.toBe(true);

    expect(serviceMock.updateAdr).toHaveBeenCalledTimes(1);
    expect(routerMock.navigate).not.toHaveBeenCalled();
    expect(component.canDeactivate()).toBe(true);

    const editorState = TestBed.inject(EditorStateService);
    fixture.detectChanges();
    TestBed.flushEffects();
    await waitFor(() => expect(editorState.hasDirtyForm()).toBe(false));
  });

  it('explains why a label suggestion produced nothing', async () => {
    const suggestLabels = vi.fn(async () => ({ available: false, suggested: [], added: [], removed: [], model: '' }));
    TestBed.overrideProvider(ConfigService, {
      useValue: {
        config: configResource as unknown as ResourceRef<ConfigResource | undefined>,
        currentConfig: () => ({ ...projectConfig, labels: ['Security', 'Data'], aiEnabled: true }),
        currentKeyStatus: () => ({ provider: 'openrouter', scope: 'global', configured: true }),
      } as unknown as ConfigService,
    });
    TestBed.overrideProvider(AdrService, {
      useValue: {
        adrs: { value: listItems, isLoading: () => false, error: () => undefined, hasValue: () => true, reload: vi.fn() },
        getAdrResource: vi.fn(() => adrResource as unknown as ResourceRef<AdrDetailResource | undefined>),
        createAdr: serviceMock.createAdr,
        updateAdr: serviceMock.updateAdr,
        validateAdr: serviceMock.validateAdr,
        validateAdrEdit: serviceMock.validateAdrEdit,
        suggestLabels,
      } as unknown as AdrService,
    });

    mount();
    component.form.body().value.set(joinAdrDocument('A draft decision', templateBody));

    await component.suggestLabels();
    fixture.detectChanges();

    expect(suggestLabels).toHaveBeenCalled();
    expect(component.labelSuggestionNotice()).toBe('adr.form.labelSuggestionUnavailable');
    expect(fixture.nativeElement.querySelector('[data-testid="label-suggestion-notice"]')).toBeTruthy();
  });
});
