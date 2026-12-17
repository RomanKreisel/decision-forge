import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { SkeletonComponent } from './skeleton.component';

describe('SkeletonComponent', () => {
  it('renders aria-hidden placeholder with inputs', () => {
    const fixture = TestBed.createComponent(SkeletonComponent);
    fixture.componentRef.setInput('width', '120px');
    fixture.componentRef.setInput('height', '16px');
    fixture.detectChanges();
    const el = fixture.nativeElement.querySelector('.df-skeleton') as HTMLElement;
    expect(el).toBeTruthy();
    expect(el.getAttribute('aria-hidden')).toBe('true');
    expect(el.style.width).toBe('120px');
    expect(el.style.height).toBe('16px');
  });

  it('renders the requested line count', () => {
    const fixture = TestBed.createComponent(SkeletonComponent);
    fixture.componentRef.setInput('lines', 3);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.df-skeleton').length).toBe(3);
  });
});
