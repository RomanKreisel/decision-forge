import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { DirtyTargetDialogComponent } from './dirty-target-dialog.component';

describe('DirtyTargetDialogComponent', () => {
  const close = vi.fn();

  beforeEach(() => {
    close.mockReset();
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: { adrTitle: 'Choose a database' } },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  });

  function render() {
    const fixture = TestBed.createComponent(DirtyTargetDialogComponent);
    fixture.detectChanges();
    return {
      fixture,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('names the open ADR in the prompt', () => {
    const { element } = render();

    expect(element.textContent).toContain('Choose a database');
  });

  it('returns save from the primary action', () => {
    const { element } = render();

    (element.querySelector('[data-testid="dirty-target-save"]') as HTMLButtonElement).click();

    expect(close).toHaveBeenCalledWith('save');
  });

  it('returns decline from the cancel action', () => {
    const { element } = render();

    (element.querySelector('[data-testid="dirty-target-cancel"]') as HTMLButtonElement).click();

    expect(close).toHaveBeenCalledWith('decline');
  });
});
