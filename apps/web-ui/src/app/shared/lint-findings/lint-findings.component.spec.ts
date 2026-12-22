import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { translocoProviders } from '../../core/transloco.config';
import { LintFindingsComponent } from './lint-findings.component';
import type { Finding } from '../../core/model/adr.model';

describe('LintFindingsComponent', () => {
  async function render(findings: Finding[]) {
    TestBed.configureTestingModule({ providers: [...translocoProviders] });
    const fixture = TestBed.createComponent(LintFindingsComponent);
    fixture.componentRef.setInput('findings', findings);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  it('renders nothing when there are no findings', async () => {
    const fixture = await render([]);
    expect((fixture.nativeElement as HTMLElement).querySelectorAll('.lint-finding')).toHaveLength(0);
  });

  it('marks errors as alerts and warnings without an alert role', async () => {
    const fixture = await render([
      { code: 'titleRequired', severity: 'error', message: 'missing title', field: 'title', line: 1, target: 'ADR' },
      { code: 'titleMultiple', severity: 'warning', message: 'multiple titles', field: 'title', line: 1, target: 'ADR' },
    ]);
    const nodes = Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll('.lint-finding'),
    );

    expect(nodes).toHaveLength(2);
    expect(nodes[0]?.classList.contains('lint-error')).toBe(true);
    expect(nodes[0]?.getAttribute('role')).toBe('alert');
    expect(nodes[1]?.classList.contains('lint-warning')).toBe(true);
    expect(nodes[1]?.getAttribute('role')).toBeNull();
  });

  it('translates target-aware finding codes with the finding target', async () => {
    const fixture = await render([
      {
        code: 'bodyLinkTargetNotFound',
        severity: 'error',
        message: 'raw message',
        field: 'body',
        line: 1,
        target: 'docs/adr/missing.md',
      },
    ]);
    const node = (fixture.nativeElement as HTMLElement).querySelector('.lint-finding');

    expect(node?.textContent).toContain('docs/adr/missing.md');
  });
});
