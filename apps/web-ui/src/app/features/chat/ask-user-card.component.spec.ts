import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { describe, expect, it } from 'vitest';
import { ChatAskUserComponent } from './ask-user-card.component';
import type { AskUserDraft, AskUserQuestion } from './chat-state.service';
import { translocoProviders } from '../../core/transloco.config';

function question(overrides: Partial<AskUserQuestion> = {}): AskUserQuestion {
  return {
    runId: 'r1',
    questionId: 'q1',
    question: 'Which option?',
    options: ['Alpha', 'Beta'],
    allowText: true,
    multiple: false,
    ...overrides,
  };
}

function create(input: AskUserQuestion, draft?: AskUserDraft) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [provideNoopAnimations(), ...translocoProviders],
  });
  const fixture = TestBed.createComponent(ChatAskUserComponent);
  fixture.componentRef.setInput('question', input);
  fixture.componentRef.setInput('draft', draft);
  fixture.detectChanges();
  return fixture;
}

function clickSubmit(fixture: ReturnType<typeof create>): void {
  const submit = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-submit"]') as HTMLButtonElement;
  submit.click();
}

function clickOption(fixture: ReturnType<typeof create>, index: number): void {
  const host = (fixture.nativeElement as HTMLElement).querySelector(`[data-testid="chat-ask-user-option-${index}"]`) as HTMLElement;
  (host.querySelector('input') as HTMLInputElement).click();
}

describe('ChatAskUserComponent', () => {
  it('emits a selected option with optional free text', () => {
    const fixture = create(question());
    const answers: unknown[] = [];
    fixture.componentInstance.answer.subscribe((answer) => answers.push(answer));

    clickOption(fixture, 0);
    fixture.detectChanges();

    const textarea = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-text"]') as HTMLTextAreaElement;
    textarea.value = '  More detail  ';
    textarea.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    clickSubmit(fixture);

    expect(answers).toEqual([{ selected: ['Alpha'], text: 'More detail', skipped: false }]);
  });

  it('restores a saved draft and emits changes', () => {
    const fixture = create(question(), { selected: ['Beta'], text: 'Saved draft' });
    const drafts: AskUserDraft[] = [];
    fixture.componentInstance.draftChange.subscribe((draft) => drafts.push(draft));

    const element = fixture.nativeElement as HTMLElement;
    const textarea = element.querySelector('[data-testid="chat-ask-user-text"]') as HTMLTextAreaElement;
    expect(textarea.value).toBe('Saved draft');
    const beta = element.querySelector('[data-testid="chat-ask-user-option-1"] input') as HTMLInputElement;
    expect(beta.checked).toBe(true);

    clickOption(fixture, 0);
    fixture.detectChanges();
    expect(drafts.at(-1)).toEqual({ selected: ['Alpha'], text: 'Saved draft' });
  });

  it('emits a skip answer', () => {
    const fixture = create(question());
    const answers: unknown[] = [];
    fixture.componentInstance.answer.subscribe((answer) => answers.push(answer));

    const skip = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-skip"]') as HTMLButtonElement;
    skip.click();

    expect(answers).toEqual([{ selected: [], text: '', skipped: true }]);
  });

  it('allows several selections when the question is multi-select', () => {
    const fixture = create(question({ multiple: true }));
    const answers: unknown[] = [];
    fixture.componentInstance.answer.subscribe((answer) => answers.push(answer));

    clickOption(fixture, 0);
    clickOption(fixture, 1);
    fixture.detectChanges();

    clickSubmit(fixture);

    expect(answers).toEqual([{ selected: ['Alpha', 'Beta'], text: '', skipped: false }]);
  });

  it('requires an answer before submitting', () => {
    const fixture = create(question({ options: [], allowText: true }));
    const submit = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-submit"]') as HTMLButtonElement;
    expect(submit.disabled).toBe(true);

    const textarea = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-text"]') as HTMLTextAreaElement;
    textarea.value = 'A free-text answer';
    textarea.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(submit.disabled).toBe(false);
  });

  it('does not render a text field when the question disallows text', () => {
    const fixture = create(question({ allowText: false }));
    expect((fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-ask-user-text"]')).toBeNull();
  });
});
