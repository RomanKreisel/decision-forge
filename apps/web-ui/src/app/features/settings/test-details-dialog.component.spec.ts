import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { TestDetailsDialogComponent, type TestDetailsData } from './test-details-dialog.component';

describe('TestDetailsDialogComponent', () => {
  const close = vi.fn();

  function configure(data: TestDetailsData): void {
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  }

  beforeEach(() => {
    close.mockReset();
  });

  function render(data: TestDetailsData) {
    configure(data);
    const fixture = TestBed.createComponent(TestDetailsDialogComponent);
    fixture.detectChanges();
    return {
      fixture,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('shows the successful connection details and diagnostics', () => {
    const { element } = render({
      mode: 'completion',
      result: {
        ok: true,
        provider: 'openrouter',
        plan: 'payg',
        model: 'vendor/model',
        latencyMs: 123,
        message: 'Connected',
        detail: 'HTTP 200',
      },
    });

    const text = element.textContent ?? '';
    expect(text).toContain('completion');
    expect(text).toContain('OK');
    expect(text).toContain('openrouter · payg');
    expect(text).toContain('vendor/model');
    expect(text).toContain('123 ms');
    expect(text).toContain('Connected');
    expect(text).toContain('HTTP 200');
  });

  it('shows the failure code and placeholder for missing diagnostics', () => {
    const { element } = render({
      mode: 'credentials',
      result: {
        ok: false,
        provider: 'opencode',
        latencyMs: 0,
        code: 'invalid_api_key',
      },
    });

    const text = element.textContent ?? '';
    expect(text).toContain('invalid_api_key');
    expect(text).toContain('opencode · —');
    expect(text).toContain('—');
    expect(text).not.toContain('HTTP 200');
  });

  it('closes the dialog', () => {
    const { fixture, element } = render({
      mode: 'credentials',
      result: { ok: true, provider: 'openrouter', latencyMs: 1 },
    });

    (element.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(close).toHaveBeenCalledTimes(1);
  });
});
