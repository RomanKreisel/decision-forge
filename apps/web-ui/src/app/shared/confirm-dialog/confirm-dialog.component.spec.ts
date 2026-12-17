import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { ConfirmDialogComponent } from './confirm-dialog.component';

describe('ConfirmDialogComponent', () => {
  it('renders translated title and actions', async () => {
    await TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: { titleKey: 'settings.apiKeyRemove', messageKey: 'settings.apiKeyRemoveConfirm', confirmKey: 'settings.apiKeyRemove', confirmColor: 'warn' } },
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(ConfirmDialogComponent);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Remove key');
  });
});
