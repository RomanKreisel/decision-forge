import { Component, inject } from '@angular/core';
import { MAT_DIALOG_DATA } from '@angular/material/dialog';
import { AdrTemplateService } from '../../core/adr-template.service';
import { AdrTemplateComponent } from './adr-template.component';

export interface TemplateEditorDialogData {
  name: string;
}

/** Hosts the ADR template editor for one configured template inside a dialog. */
@Component({
  selector: 'df-template-editor-dialog',
  standalone: true,
  imports: [AdrTemplateComponent],
  template: `<df-adr-template [dialogMode]="true" />`,
})
export class TemplateEditorDialogComponent {
  private readonly templates = inject(AdrTemplateService);
  readonly data = inject<TemplateEditorDialogData>(MAT_DIALOG_DATA);

  constructor() {
    // Selects the template and re-reads it from disk whenever the dialog opens.
    this.templates.select(this.data.name);
  }
}
