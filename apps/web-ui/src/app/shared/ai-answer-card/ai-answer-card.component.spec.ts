import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { AiAnswerCardComponent } from './ai-answer-card.component';

describe('AiAnswerCardComponent', () => {
  function create(collapsed = false) {
    const fixture = TestBed.createComponent(AiAnswerCardComponent);
    fixture.componentRef.setInput('title', 'AI preview');
    fixture.componentRef.setInput('badge', 'AI generated');
    fixture.componentRef.setInput('grounded', 'Generated from this ADR.');
    fixture.componentRef.setInput('collapsed', collapsed);
    fixture.detectChanges();
    return fixture;
  }

  it('renders the title, badge, and grounded note', () => {
    const fixture = create();
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('AI preview');
    expect(text).toContain('AI generated');
    expect(text).toContain('Generated from this ADR.');
  });

  it('emits toggle and hides the body while collapsed', () => {
    const fixture = create(true);
    const toggle = vi.fn();
    fixture.componentInstance.toggled.subscribe(toggle);
    const button = (fixture.nativeElement as HTMLElement).querySelector('.answer-toggle') as HTMLButtonElement;
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect((fixture.nativeElement as HTMLElement).querySelector('.answer-body')).toBeNull();
    button.click();
    expect(toggle).toHaveBeenCalledTimes(1);
  });
});
