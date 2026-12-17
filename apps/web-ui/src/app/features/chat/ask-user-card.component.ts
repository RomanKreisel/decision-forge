import { ChangeDetectionStrategy, Component, computed, effect, input, output, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { TranslocoPipe } from '@jsverse/transloco';
import type { AskUserAnswer, AskUserDraft, AskUserQuestion } from './chat-state.service';

/**
 * Inline structured question shown inside the streaming assistant turn. The
 * run is paused until the user submits an answer or skips; the chat state
 * service delivers the answer and the same run continues.
 */
@Component({
  selector: 'df-chat-ask-user',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatButtonModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    TranslocoPipe,
  ],
  host: { class: 'chat-ask-user-host' },
  template: `
    <section class="ask-card" role="group" aria-labelledby="chat-ask-user-title" data-testid="chat-ask-user">
      <div class="ask-heading">
        <mat-icon aria-hidden="true">forum</mat-icon>
        <span id="chat-ask-user-title">{{ 'chat.askUser.title' | transloco }}</span>
      </div>
      <p class="ask-question" data-testid="chat-ask-user-question">{{ question().question }}</p>

      @if (question().options.length > 0) {
        <div
          class="ask-options"
          [attr.role]="question().multiple ? null : 'radiogroup'"
          [attr.data-testid]="question().multiple ? 'chat-ask-user-checkboxes' : 'chat-ask-user-radios'"
        >
          @for (option of question().options; track option; let index = $index) {
            <label class="ask-option" [attr.data-testid]="'chat-ask-user-option-' + index">
              <input
                [type]="question().multiple ? 'checkbox' : 'radio'"
                [name]="'chat-ask-user-' + question().questionId"
                [value]="option"
                [checked]="isSelected(option)"
                (change)="question().multiple ? onCheckbox(option, $event) : selectOption(option)"
              />
              <span>{{ option }}</span>
            </label>
          }
        </div>
      }

      @if (question().allowText) {
        <mat-form-field appearance="outline" subscriptSizing="dynamic" class="ask-text">
          <mat-label>{{ 'chat.askUser.textLabel' | transloco }}</mat-label>
          <textarea
            matInput
            rows="3"
            [value]="text()"
            (input)="onText($event)"
            [placeholder]="'chat.askUser.textPlaceholder' | transloco"
            data-testid="chat-ask-user-text"
          ></textarea>
        </mat-form-field>
      }

      <div class="ask-actions">
        <button
          mat-button
          type="button"
          [disabled]="submitting()"
          (click)="skip()"
          data-testid="chat-ask-user-skip"
        >
          {{ 'chat.askUser.skip' | transloco }}
        </button>
        <span class="spacer"></span>
        <button
          mat-flat-button
          color="primary"
          type="button"
          [disabled]="submitting() || !canSubmit()"
          (click)="submit()"
          data-testid="chat-ask-user-submit"
        >
          {{ 'chat.askUser.submit' | transloco }}
        </button>
      </div>
    </section>
  `,
  styles: [
    `
      :host { display: flex; align-self: stretch; min-width: 0; }
      .ask-card { display: flex; flex-direction: column; gap: 10px; width: 100%; padding: 14px 16px; border: 1px solid color-mix(in srgb, var(--mat-sys-primary) 35%, var(--mat-sys-outline-variant)); border-radius: var(--df-radius-md); background: color-mix(in srgb, var(--mat-sys-primary-container) 35%, var(--mat-sys-surface-container-lowest)); box-shadow: var(--mat-sys-level1); }
      .ask-heading { display: flex; align-items: center; gap: 8px; font: var(--mat-sys-title-small); color: var(--mat-sys-primary); }
      .ask-heading mat-icon { font-size: 20px; width: 20px; height: 20px; }
      .ask-question { margin: 0; font: var(--mat-sys-body-large); color: var(--mat-sys-on-surface); overflow-wrap: anywhere; }
      .ask-options { display: flex; flex-direction: column; gap: 6px; }
      .ask-option { display: flex; align-items: flex-start; gap: 8px; padding: 6px 8px; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-lowest); font: var(--mat-sys-body-medium); color: var(--mat-sys-on-surface); cursor: pointer; }
      .ask-option:hover { background: var(--mat-sys-surface-container-low); }
      .ask-option input { margin: 2px 0 0; accent-color: var(--mat-sys-primary); }
      .ask-text { width: 100%; }
      .ask-actions { display: flex; align-items: center; gap: 8px; }
      .spacer { flex: 1 1 auto; }
    `,
  ],
})
export class ChatAskUserComponent {
  readonly question = input.required<AskUserQuestion>();
  readonly submitting = input(false);
  readonly draft = input<AskUserDraft | undefined>(undefined);
  readonly answer = output<AskUserAnswer>();
  readonly draftChange = output<AskUserDraft>();

  private readonly selected = signal<string[]>([]);
  private readonly text = signal('');
  private currentQuestionId = '';

  readonly canSubmit = computed(() => this.selected().length > 0 || this.text().trim() !== '');

  constructor() {
    effect(() => {
      const current = this.question();
      if (current.questionId === this.currentQuestionId) {
        return;
      }
      this.currentQuestionId = current.questionId;
      const draft = this.draft();
      this.selected.set(draft === undefined ? [] : [...draft.selected]);
      this.text.set(draft?.text ?? '');
    });
  }

  protected isSelected(option: string): boolean {
    return this.selected().includes(option);
  }

  protected selectOption(option: string): void {
    this.selected.set(option === '' ? [] : [option]);
    this.emitDraft();
  }

  protected onCheckbox(option: string, event: Event): void {
    this.toggleOption(option, (event.target as HTMLInputElement).checked);
  }

  private toggleOption(option: string, checked: boolean): void {
    this.selected.update((selected) => checked
      ? [...selected.filter((value) => value !== option), option]
      : selected.filter((value) => value !== option));
    this.emitDraft();
  }

  protected onText(event: Event): void {
    this.text.set((event.target as HTMLTextAreaElement).value);
    this.emitDraft();
  }

  private emitDraft(): void {
    this.draftChange.emit({ selected: [...this.selected()], text: this.text() });
  }

  protected submit(): void {
    if (!this.canSubmit() || this.submitting()) {
      return;
    }
    this.answer.emit({ selected: [...this.selected()], text: this.text().trim(), skipped: false });
  }

  protected skip(): void {
    if (this.submitting()) {
      return;
    }
    this.answer.emit({ selected: [], text: '', skipped: true });
  }
}
