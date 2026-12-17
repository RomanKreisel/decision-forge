import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { ForgeMarkComponent } from './forge-mark.component';

describe('ForgeMarkComponent', () => {
  it('renders one decorative drawing that inherits the text colour', () => {
    const fixture = TestBed.createComponent(ForgeMarkComponent);
    fixture.detectChanges();

    const svg = fixture.nativeElement.querySelector('svg') as SVGSVGElement | null;
    expect(svg).toBeTruthy();
    expect(svg?.getAttribute('aria-hidden')).toBe('true');
    expect(svg?.getAttribute('focusable')).toBe('false');
    expect(svg?.getAttribute('fill')).toBe('currentColor');
    expect(svg?.querySelectorAll('path').length).toBe(3);
    expect(svg?.querySelectorAll('rect').length).toBe(1);
  });
});
