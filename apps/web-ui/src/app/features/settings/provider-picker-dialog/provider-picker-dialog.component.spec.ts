import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../../core/transloco.config';
import type { AiProviderDescriptor } from '../../../core/model/config.model';
import {
  ProviderPickerDialogComponent,
  type ProviderPickerData,
} from './provider-picker-dialog.component';

const defaults = {
  chatModel: 'vendor/chat',
  summaryModel: 'vendor/summary',
  searchModel: 'vendor/search',
  embeddingModel: 'vendor/embed',
};

const providers: AiProviderDescriptor[] = [
  {
    id: 'hidden',
    labelKey: 'settings.providerOpenrouter',
    selectable: false,
    defaults,
  },
  {
    id: 'opencode',
    labelKey: 'settings.providerOpencode',
    selectable: true,
    plans: ['payg', 'subscription'],
    defaultPlan: 'payg',
    planLabelKeys: { payg: 'settings.opencodePlanPayg', subscription: 'settings.opencodePlanSubscription' },
    defaults,
  },
  {
    id: 'openrouter',
    labelKey: 'settings.providerOpenrouter',
    selectable: true,
    defaults,
  },
];

describe('ProviderPickerDialogComponent', () => {
  const close = vi.fn();

  beforeEach(() => {
    close.mockReset();
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: { providers } as ProviderPickerData },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
  });

  function render() {
    const fixture = TestBed.createComponent(ProviderPickerDialogComponent);
    fixture.detectChanges();
    return {
      fixture,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('offers only selectable providers and preselects the first with its default plan', () => {
    const { element } = render();
    const options = Array.from(element.querySelectorAll('.provider-option'));

    expect(options.map((node) => node.getAttribute('data-provider'))).toEqual([
      'opencode',
      'openrouter',
    ]);
    expect(options[0]?.getAttribute('aria-checked')).toBe('true');

    (element.querySelector('.provider-picker-confirm') as HTMLButtonElement).click();
    expect(close).toHaveBeenCalledWith({ provider: 'opencode', plan: 'payg' });
  });

  it('switches to a provider without plans and reports an empty plan', () => {
    const { fixture, element } = render();

    (element.querySelector('[data-provider="openrouter"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(element.querySelector('.plan-field')).toBeNull();
    (element.querySelector('.provider-picker-confirm') as HTMLButtonElement).click();
    expect(close).toHaveBeenCalledWith({ provider: 'openrouter', plan: '' });
  });

  it('falls back to the first plan when the configured default is not offered', () => {
    const data: ProviderPickerData = {
      providers: [
        {
          id: 'opencode',
          labelKey: 'settings.providerOpencode',
          selectable: true,
          plans: ['subscription'],
          defaultPlan: 'unknown',
          defaults,
        },
      ],
    };
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      imports: [MatDialogModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
    const fixture = TestBed.createComponent(ProviderPickerDialogComponent);
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;

    (element.querySelector('.provider-picker-confirm') as HTMLButtonElement).click();

    expect(close).toHaveBeenCalledWith({ provider: 'opencode', plan: 'subscription' });
  });

  it('closes without a selection when cancelled', () => {
    const { element } = render();

    (element.querySelector('.provider-picker-cancel') as HTMLButtonElement).click();

    expect(close).toHaveBeenCalledWith(undefined);
  });
});
