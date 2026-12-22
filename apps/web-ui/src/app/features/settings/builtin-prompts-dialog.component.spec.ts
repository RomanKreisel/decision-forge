import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { BuiltinPromptsDialogComponent, type ServerPrompt } from './builtin-prompts-dialog.component';

describe('BuiltinPromptsDialogComponent', () => {
  const close = vi.fn();
  const prompts: ServerPrompt[] = [
    { id: 'chatSystem', content: 'System prompt body' },
    { id: 'searchRerank', content: 'Rerank prompt body' },
  ];

  beforeEach(() => {
    close.mockReset();
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: prompts },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  });

  it('renders every server-owned prompt in read-only blocks', () => {
    const fixture = TestBed.createComponent(BuiltinPromptsDialogComponent);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelectorAll('section.prompt')).toHaveLength(2);
    const bodies = Array.from(element.querySelectorAll('pre')).map((node) => node.textContent);
    expect(bodies).toEqual(['System prompt body', 'Rerank prompt body']);
  });

  it('closes when the close button is activated', () => {
    const fixture = TestBed.createComponent(BuiltinPromptsDialogComponent);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    (element.querySelector('button') as HTMLButtonElement).click();

    expect(close).toHaveBeenCalledWith(true);
  });
});
