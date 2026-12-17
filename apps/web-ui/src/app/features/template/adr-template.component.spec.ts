import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { Router } from '@angular/router';
import { signal, type ResourceRef } from '@angular/core';
import { of } from 'rxjs';
import { FormField } from '@angular/forms/signals';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatDialog, MatDialogRef } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { By, Title } from '@angular/platform-browser';
import { TranslocoPipe } from '@jsverse/transloco';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { AdrTemplateComponent } from './adr-template.component';
import { AdrService } from '../../core/adr.service';
import { AdrTemplateService, type AdrTemplateResource } from '../../core/adr-template.service';
import { CLOCK, SystemClock } from '../../core/clock.token';
import { LogService, ConsoleLogService } from '../../core/log.service';
import { translocoProviders } from '../../core/transloco.config';
import { PageHeadlineService } from '../../core/page-headline.service';
import { MarkdownComponent } from '../../shared/markdown/markdown.component';
import { LintFindingsComponent } from '../../shared/lint-findings/lint-findings.component';
import type { AdrTemplate, Finding } from '../../core/model/adr.model';


class ResourceMock<T> {
  readonly reload = vi.fn();
  readonly set = vi.fn();
  private readonly valueSignal = signal<T | undefined>(undefined);
  private readonly errorSignal = signal<unknown>(undefined);

  value = (): T | undefined => this.valueSignal();
  error = (): unknown => this.errorSignal();
  isLoading = (): boolean => false;
  hasValue = (): boolean => this.valueSignal() !== undefined && this.errorSignal() === undefined;
  status = (): string => (this.valueSignal() === undefined ? 'loading' : 'resolved');
  setValue(value: T | undefined): void {
    this.valueSignal.set(value);
  }
  setError(error: unknown): void {
    this.errorSignal.set(error);
  }
}

const defaultTemplate: AdrTemplate = {
  name: 'Default ADR template',
  path: 'templates/adr-template.md',
  content: '---\nid: "<uuid-v4>"\n---\n\n# <concise statement of what was decided>\n\n## Context\n\nText.\n',
};
const editedTemplate: AdrTemplate = {
  ...defaultTemplate,
  content: '---\nid: "<uuid-v4>"\n---\n\n# <concise statement of what was decided>\n\n## Context\n\nEdited.\n',
};

describe('AdrTemplateComponent', () => {
  let fixture: ComponentFixture<AdrTemplateComponent>;
  let component: AdrTemplateComponent;
  let templateResource: ResourceMock<AdrTemplateResource>;
  let templateService: {
    template: ResourceRef<AdrTemplateResource | undefined>;
    validateTemplate: ReturnType<typeof vi.fn>;
    updateTemplate: ReturnType<typeof vi.fn>;
    resetTemplate: ReturnType<typeof vi.fn>;
  };
  let snackBarMock: { open: ReturnType<typeof vi.fn> };
  let dialogMock: { open: ReturnType<typeof vi.fn> };
  let routerMock: { navigate: ReturnType<typeof vi.fn> };

  beforeEach(() => {
    templateResource = new ResourceMock<AdrTemplateResource>();
    templateResource.setValue({ template: defaultTemplate, etag: '"template-etag"' });
    templateService = {
      template: templateResource as unknown as ResourceRef<AdrTemplateResource | undefined>,
      validateTemplate: vi.fn(async () => [] as Finding[]),
      updateTemplate: vi.fn(async () => ({ template: editedTemplate, etag: '"next-etag"' })),
      resetTemplate: vi.fn(async () => ({ template: defaultTemplate, etag: '"reset-etag"' })),
    };
    snackBarMock = { open: vi.fn() };
    dialogMock = { open: vi.fn(() => ({ afterClosed: () => of('cancel') })) };
    routerMock = { navigate: vi.fn() };

    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: CLOCK, useExisting: SystemClock },
        { provide: Router, useValue: routerMock },
        { provide: MatSnackBar, useValue: snackBarMock },
        { provide: MatDialog, useValue: dialogMock },
        { provide: LogService, useClass: ConsoleLogService },
        {
          provide: AdrTemplateService,
          useValue: templateService as unknown as AdrTemplateService,
        },
        {
          provide: AdrService,
          useValue: { adrs: { value: signal([]), isLoading: () => false, error: () => undefined, hasValue: () => true, reload: vi.fn() } },
        },
        { provide: Title, useValue: { setTitle: vi.fn() } },
        {
          provide: PageHeadlineService,
          useValue: { setHeadline: vi.fn(), registerRefresh: vi.fn() },
        },
      ],
    });

    TestBed.overrideComponent(AdrTemplateComponent, {
      set: {
        imports: [
          FormField,
          MatButtonModule,
          MatCardModule,
          TranslocoPipe,
          MarkdownComponent,
          LintFindingsComponent,
        ],
      },
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  function mount(): void {
    fixture = TestBed.createComponent(AdrTemplateComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  it('loads the template into the editor and enables frontmatter handling', () => {
    mount();
    expect(component.form.content().value()).toBe(defaultTemplate.content);
    const markdown = fixture.debugElement.query(By.directive(MarkdownComponent)).componentInstance as MarkdownComponent;
    expect(markdown.frontMatter()).toBe(true);
  });

  it('is clean after loading and dirty after an edit', () => {
    mount();
    expect(component.canDeactivate()).toBe(true);

    component.form.content().value.set(`${defaultTemplate.content}more`);

    expect(component.canDeactivate()).toBe(false);
  });

  it('validates and saves the template', async () => {
    mount();
    component.form.content().value.set(editedTemplate.content);

    await component.save();

    expect(templateService.validateTemplate).toHaveBeenCalledWith(editedTemplate.content);
    expect(templateService.updateTemplate).toHaveBeenCalledWith(editedTemplate.content, '"template-etag"');
    expect(component.form.content().value()).toBe(editedTemplate.content);
    expect(component.canDeactivate()).toBe(true);
    expect(snackBarMock.open).toHaveBeenCalled();
  });

  it('blocks the save when validation returns an error finding', async () => {
    templateService.validateTemplate.mockResolvedValueOnce([
      { line: 0, code: 'templateParseError', field: 'template', severity: 'error', target: '', message: 'bad' },
    ]);
    mount();
    component.form.content().value.set('broken');

    await component.save();

    expect(templateService.updateTemplate).not.toHaveBeenCalled();
    expect(snackBarMock.open).toHaveBeenCalled();
  });

  it('resets the template after confirmation', async () => {
    dialogMock.open.mockReturnValueOnce({ afterClosed: () => of('reset') });
    mount();
    component.form.content().value.set('changed');

    await component.reset();

    expect(templateService.resetTemplate).toHaveBeenCalled();
    expect(component.form.content().value()).toBe(defaultTemplate.content);
    expect(component.canDeactivate()).toBe(true);
  });

  it('does not reset when the dialog is cancelled', async () => {
    mount();

    await component.reset();

    expect(templateService.resetTemplate).not.toHaveBeenCalled();
  });

  it('navigates back to the list on cancel outside a dialog', () => {
    mount();

    component.cancel();

    expect(routerMock.navigate).toHaveBeenCalledWith(['/']);
  });

  it('closes its dialog after confirming unsaved changes', async () => {
    const close = vi.fn();
    TestBed.overrideProvider(MatDialogRef, { useValue: { close } });
    dialogMock.open.mockReturnValueOnce({ afterClosed: () => of('leave') });
    mount();
    component.form.content().value.set('changed');

    await component.cancel();

    expect(close).toHaveBeenCalledTimes(1);
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });
});
