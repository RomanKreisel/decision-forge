import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { Router } from '@angular/router';
import { MatDialog } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { MarkdownComponent } from './markdown.component';
import { AttachmentResolverService } from '../../core/attachment-resolver.service';
import { AttachmentService } from '../../core/attachment.service';
import { CLOCK, SystemClock } from '../../core/clock.token';
import { LogService, ConsoleLogService } from '../../core/log.service';
import { UiPreferencesService } from '../../core/ui-preferences.service';
import { translocoProviders } from '../../core/transloco.config';

const UUID = '1234abcd-1111-4111-8111-111111111111';

describe('MarkdownComponent viewer', () => {
  let resolverScope: {
    ensure: ReturnType<typeof vi.fn>;
    hydrate: ReturnType<typeof vi.fn>;
    release: ReturnType<typeof vi.fn>;
  };
  let resolverMock: {
    createScope: ReturnType<typeof vi.fn>;
    resolve: (url: string) => string;
    download: ReturnType<typeof vi.fn>;
  };

  beforeEach(() => {
    resolverScope = {
      ensure: vi.fn(async (url: string) => url),
      hydrate: vi.fn(async () => undefined),
      release: vi.fn(),
    };
    resolverMock = {
      createScope: vi.fn(() => resolverScope),
      resolve: (url: string) => url,
      download: vi.fn(async () => undefined),
    };
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: CLOCK, useExisting: SystemClock },
        { provide: LogService, useClass: ConsoleLogService },
        { provide: MatDialog, useValue: { open: vi.fn() } },
        { provide: MatSnackBar, useValue: { open: vi.fn() } },
        { provide: Router, useValue: { navigateByUrl: vi.fn() } },
        { provide: AttachmentResolverService, useValue: resolverMock },
        { provide: AttachmentService, useValue: { upload: vi.fn(), fetchBytes: vi.fn() } },
      ],
    });
  });

  it('renders Markdown in the read-only viewer', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('markdown', '# Title\n\n## Context\n\nThe body.');
    fixture.detectChanges();

    const host = fixture.nativeElement.querySelector('[data-testid="markdown-viewer"]') as HTMLElement;
    expect(host.querySelector('h1')?.textContent).toBe('Title');
    expect(host.querySelector('h2')?.textContent).toBe('Context');
    expect(host.textContent).toContain('The body.');
  });

  it('renders a collapsed table of contents for viewer headings', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('markdown', '## Context\n\n### Detail\n\n## Decision');
    fixture.detectChanges();

    const toc = fixture.nativeElement.querySelector('[data-testid="adr-toc"]') as HTMLDetailsElement | null;
    expect(toc).not.toBeNull();
    expect(toc?.open).toBe(false);

    const links = Array.from(toc?.querySelectorAll('a') ?? []) as HTMLAnchorElement[];
    expect(links.map(link => link.hash)).toEqual(['#context', '#detail', '#decision']);
    expect(links.map(link => link.textContent?.trim())).toEqual(['Context', 'Detail', 'Decision']);
    const topLevel = toc?.querySelector('nav > ul');
    expect(topLevel?.children.length).toBe(2);
    expect(topLevel?.querySelector('ul.df-toc-children a')?.textContent?.trim()).toBe('Detail');

    const host = fixture.nativeElement.querySelector('[data-testid="markdown-viewer"]') as HTMLElement;
    expect(host.querySelector('h2')?.id).toBe('context');
    expect(host.querySelector('h3')?.id).toBe('detail');
  });

  it('restores and persists the TOC disclosure state', () => {
    const prefs = TestBed.inject(UiPreferencesService);
    prefs.adrTocCollapsed.set(false);
    try {
      const fixture = TestBed.createComponent(MarkdownComponent);
      fixture.componentRef.setInput('mode', 'viewer');
      fixture.componentRef.setInput('markdown', '## Context\n\n## Decision');
      fixture.detectChanges();

      const toc = fixture.nativeElement.querySelector('[data-testid="adr-toc"]') as HTMLDetailsElement;
      expect(toc.open).toBe(true);

      toc.open = false;
      toc.dispatchEvent(new Event('toggle'));
      expect(prefs.adrTocCollapsed()).toBe(true);
    } finally {
      prefs.adrTocCollapsed.set(true);
    }
  });

  it('rewrites adr:// links to the SPA read route without changing the source', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('markdown', `See [the decision](adr://${UUID}/some-title.md).`);
    fixture.detectChanges();

    const host = fixture.nativeElement.querySelector('[data-testid="markdown-viewer"]') as HTMLElement;
    expect(host.querySelector('a')?.getAttribute('href')).toBe(`/adrs/${UUID}_some-title`);
    expect(fixture.componentInstance.markdown()).toContain(`adr://${UUID}`);
  });

  it('strips frontmatter in the preview when requested', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('frontMatter', true);
    fixture.componentRef.setInput('markdown', '---\nid: test\n---\n\n# Title\n\nBody.');
    fixture.detectChanges();

    const host = fixture.nativeElement.querySelector('[data-testid="markdown-viewer"]') as HTMLElement;
    expect(host.textContent).not.toContain('id: test');
    expect(host.querySelector('h1')?.textContent).toBe('Title');
  });

  it('downloads a .md attachment link instead of navigating to the owning ADR', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('markdown', `[notes](attachments/${UUID}/notes.md)`);
    fixture.detectChanges();

    const anchor = fixture.nativeElement.querySelector('a[data-attachment]') as HTMLAnchorElement;
    anchor.click();

    expect(resolverMock.download).toHaveBeenCalledWith(`attachments/${UUID}/notes.md`);
    expect(TestBed.inject(Router).navigateByUrl).not.toHaveBeenCalled();
  });

  it('releases only its own resolver scope when destroyed', () => {
    const fixture = TestBed.createComponent(MarkdownComponent);
    fixture.componentRef.setInput('mode', 'viewer');
    fixture.componentRef.setInput('markdown', 'Body.');
    fixture.detectChanges();

    fixture.destroy();

    expect(resolverScope.release).toHaveBeenCalled();
  });
});
