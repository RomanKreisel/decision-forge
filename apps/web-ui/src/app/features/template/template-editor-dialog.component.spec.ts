import { describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA } from '@angular/material/dialog';
import { signal } from '@angular/core';
import { AdrTemplateService } from '../../core/adr-template.service';
import { TemplateEditorDialogComponent } from './template-editor-dialog.component';

describe('TemplateEditorDialogComponent', () => {
  function setup(name: string) {
    const select = vi.fn();
    const templates = {
      select,
      selectedName: signal(''),
      selected: signal(undefined),
      templates: signal([]),
      loading: signal(false),
      saving: signal(false),
      error: signal(null),
      draft: signal(''),
      dirty: signal(false),
      load: vi.fn(),
      setDraft: vi.fn(),
      validate: vi.fn(),
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: AdrTemplateService, useValue: templates as unknown as AdrTemplateService },
        { provide: MAT_DIALOG_DATA, useValue: { name } },
      ],
    });
    TestBed.overrideComponent(TemplateEditorDialogComponent, {
      set: { template: '', imports: [] },
    });
    return { select };
  }

  it('selects the named template when the dialog opens', () => {
    const { select } = setup('Custom');

    const fixture = TestBed.createComponent(TemplateEditorDialogComponent);
    fixture.detectChanges();

    expect(select).toHaveBeenCalledWith('Custom');
    expect(fixture.componentInstance.data.name).toBe('Custom');
  });
});
