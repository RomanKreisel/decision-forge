import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { TextInputDialogComponent, type TextInputDialogData } from './text-input-dialog.component';

describe('TextInputDialogComponent', () => {
  const close = vi.fn();
  const data: TextInputDialogData = {
    titleKey: 'attachments.altTextTitle',
    labelKey: 'attachments.altTextLabel',
    hintKey: 'attachments.altTextHint',
    confirmKey: 'attachments.insert',
    initialValue: 'old.png',
  };

  beforeEach(() => {
    close.mockReset();
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  });

  function render() {
    const fixture = TestBed.createComponent(TextInputDialogComponent);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    return {
      fixture,
      element,
      input: element.querySelector('input') as HTMLInputElement,
      confirm: element.querySelector('button[color="primary"]') as HTMLButtonElement,
    };
  }

  function type(input: HTMLInputElement, value: string): void {
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it('starts with the initial value and translated hint', () => {
    const { input, element } = render();

    expect(input.value).toBe('old.png');
    expect(element.textContent).toContain('Describe the image for screen readers.');
  });

  it('submits the trimmed value on confirm', () => {
    const { fixture, input, confirm } = render();

    type(input, '  new name.png  ');
    fixture.detectChanges();
    confirm.click();

    expect(close).toHaveBeenCalledWith('new name.png');
  });

  it('submits on Enter', () => {
    const { fixture, input } = render();

    type(input, 'renamed.png');
    fixture.detectChanges();
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    expect(close).toHaveBeenCalledWith('renamed.png');
  });

  it('disables confirm and ignores submission for blank input', () => {
    const { fixture, input, confirm } = render();

    type(input, '   ');
    fixture.detectChanges();
    expect(confirm.disabled).toBe(true);

    confirm.click();
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    expect(close).not.toHaveBeenCalled();
  });

  it('closes with undefined when cancelled', () => {
    const { fixture, element } = render();
    const cancel = element.querySelector('button[mat-button]') as HTMLButtonElement;

    cancel.click();
    fixture.detectChanges();

    expect(close).toHaveBeenCalledWith(undefined);
  });
});
