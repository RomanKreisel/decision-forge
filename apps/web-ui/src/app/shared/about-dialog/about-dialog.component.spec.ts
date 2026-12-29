import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { AboutService } from '../../core/about.service';
import { translocoProviders } from '../../core/transloco.config';
import type { AboutBody } from '../../core/api/generated';
import { AboutDialogComponent } from './about-dialog.component';

const about: AboutBody = {
  name: 'DecisionForge',
  version: '9.9.9',
  license: 'MIT',
  source: 'https://github.com/romankreisel/decision-forge',
  notices: `DecisionForge third-party notices
=================================

## DecisionForge

### DecisionForge
License: MIT
Source: https://github.com/romankreisel/decision-forge

MIT License text.

## Go packages

### github.com/example/alpha
License: MIT
Source: https://example.test/alpha

Alpha license text.

### github.com/example/beta
License: Apache-2.0
Source: https://example.test/beta

Beta license text.
`,
};

describe('AboutDialogComponent', () => {
  const load = vi.fn();
  const close = vi.fn();

  beforeEach(() => {
    load.mockReset();
    close.mockReset();
    load.mockResolvedValue(about);
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: AboutService, useValue: { load } },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  });

  async function createFixture() {
    const fixture = TestBed.createComponent(AboutDialogComponent);
    fixture.detectChanges();
    await vi.waitFor(() => {
      expect((fixture.nativeElement as HTMLElement).querySelector('[data-testid="about-version"]')).toBeTruthy();
    });
    fixture.detectChanges();
    return fixture;
  }

  it('shows the app metadata and the project license text', async () => {
    const fixture = await createFixture();
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('[data-testid="about-version"]')?.textContent?.trim()).toBe('9.9.9');
    expect(element.querySelector('[data-testid="about-license"]')?.textContent?.trim()).toBe('MIT');
    expect(element.querySelector('[data-testid="about-source"]')?.getAttribute('href')).toBe(about.source);
    expect(element.querySelector('[data-testid="about-license-text"]')?.textContent).toContain('MIT License text.');

    (element.querySelector('mat-dialog-actions button') as HTMLButtonElement).click();
    expect(close).toHaveBeenCalledWith(true);
  });

  it('lists third-party components and filters them from the search box', async () => {
    const fixture = await createFixture();
    const element = fixture.nativeElement as HTMLElement;

    (element.querySelector('[data-testid="about-tab-third-party"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    const names = (): string[] =>
      Array.from(element.querySelectorAll('.about-component .component-name')).map((node) => node.textContent?.trim() ?? '');
    expect(names()).toEqual(['github.com/example/alpha', 'github.com/example/beta']);
    expect(element.querySelector('[data-component="DecisionForge"]')).toBeNull();
    const count = (): string => element.querySelector('[data-testid="about-count"]')?.textContent?.trim() ?? '';
    expect(count()).toBe('2 of 2 components');

    const search = element.querySelector('[data-testid="about-search"]') as HTMLInputElement;
    search.value = 'beta';
    search.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(names()).toEqual(['github.com/example/beta']);
    expect(count()).toBe('1 of 2 components');

    search.value = 'apache';
    search.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(names()).toEqual(['github.com/example/beta']);

    search.value = 'no-such-component';
    search.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(names()).toEqual([]);
    expect(count()).toBe('0 of 2 components');
    expect(element.querySelector('[data-testid="about-search-empty"]')).toBeTruthy();
  });

  it('shows an error state when license information cannot be loaded', async () => {
    load.mockResolvedValue(undefined);
    const fixture = TestBed.createComponent(AboutDialogComponent);
    fixture.detectChanges();
    await vi.waitFor(() => {
      expect((fixture.nativeElement as HTMLElement).querySelector('[data-testid="about-error"]')).toBeTruthy();
    });
  });
});
