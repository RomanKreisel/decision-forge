import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { UiStateService } from './ui-state.service';
import { LogService } from './log.service';

describe('UiStateService', () => {
  let service: UiStateService;
  let httpTesting: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: LogService, useValue: { getInstance: () => ({ warn: () => undefined }) } },
      ],
    });
    service = TestBed.inject(UiStateService);
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpTesting.verify();
    TestBed.resetTestingModule();
  });

  it('loads the complete state from the server store', async () => {
    const loading = service.load();
    const request = httpTesting.expectOne('/api/ui-state');
    expect(request.request.method).toBe('GET');
    request.flush({
      theme: 'dark',
      language: 'de',
      editorMode: 'markdown',
      editorTab: 'preview',
      chatMode: 'read',
      reviewMode: 'file',
      adrPreviewCollapsed: true,
      searchAnswerCollapsed: true,
      adrTocCollapsed: false,
    });

    await expect(loading).resolves.toEqual({
      theme: 'dark',
      language: 'de',
      editorMode: 'markdown',
      editorTab: 'preview',
      chatMode: 'read',
      reviewMode: 'file',
      adrPreviewCollapsed: true,
      searchAnswerCollapsed: true,
      adrTocCollapsed: false,
    });
  });

  it('falls back to the documented defaults for invalid values', async () => {
    const loading = service.load();
    httpTesting.expectOne('/api/ui-state').flush({
      theme: 'neon',
      language: 'fr',
      editorMode: 'plain',
      editorTab: 'side',
      chatMode: 'ask',
      reviewMode: 'list',
    });

    await expect(loading).resolves.toEqual({
      theme: 'system',
      language: 'auto',
      editorMode: 'wysiwyg',
      editorTab: 'write',
      chatMode: 'edit',
      reviewMode: 'blocks',
      adrPreviewCollapsed: false,
      searchAnswerCollapsed: false,
      adrTocCollapsed: true,
    });
  });

  it('returns null instead of failing the app when the request fails', async () => {
    const loading = service.load();
    httpTesting.expectOne('/api/ui-state').flush('boom', { status: 500, statusText: 'Server Error' });
    await expect(loading).resolves.toBeNull();
  });

  it('patches only the provided keys', async () => {
    const saving = service.patch({ theme: 'light' });
    const request = httpTesting.expectOne('/api/ui-state');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual({ theme: 'light' });
    request.flush({ theme: 'light' });

    await expect(saving).resolves.toBe(true);
  });

  it('reports a failed patch without throwing', async () => {
    const saving = service.patch({ chatMode: 'read' });
    httpTesting.expectOne('/api/ui-state').flush('boom', { status: 500, statusText: 'Server Error' });
    await expect(saving).resolves.toBe(false);
  });
});
