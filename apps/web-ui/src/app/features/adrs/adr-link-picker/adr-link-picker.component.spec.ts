import { describe, expect, it, vi } from 'vitest';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { NoopAnimationsModule } from '@angular/platform-browser/animations';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatIconModule } from '@angular/material/icon';
import { TranslocoPipe } from '@jsverse/transloco';
import { translocoProviders } from '../../../core/transloco.config';
import { AdrLinkPickerComponent } from './adr-link-picker.component';
import type { AdrLinkOption } from '../adr-link-option.model';

const mockOptions: AdrLinkOption[] = [
  { id: 'adr-1', title: 'First Decision', linkPath: 'adr://adr-1/first-decision.md' },
  { id: 'adr-2', title: 'Second Decision', linkPath: 'adr://adr-2/second-decision.md' },
  { id: 'adr-3', title: 'Another Choice', linkPath: 'adr://adr-3/another-choice.md' },
];

describe('AdrLinkPickerComponent', () => {
  let fixture: ComponentFixture<AdrLinkPickerComponent>;
  let component: AdrLinkPickerComponent;
  let dialogRefClose: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    dialogRefClose = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        NoopAnimationsModule,
        { provide: MatDialogRef, useValue: { close: dialogRefClose } },
        { provide: MAT_DIALOG_DATA, useValue: mockOptions },
      ],
    });
    TestBed.overrideComponent(AdrLinkPickerComponent, {
      set: {
        imports: [
          MatButtonModule,
          MatDialogModule,
          MatFormFieldModule,
          MatInputModule,
          MatIconModule,
          TranslocoPipe,
        ],
      },
    });

    fixture = TestBed.createComponent(AdrLinkPickerComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('renders all options when search is empty', () => {
    expect(component.filtered()).toHaveLength(3);
  });

  it('filters the list by title', () => {
    component.searchTerm.set('second');
    expect(component.filtered()).toHaveLength(1);
    expect(component.filtered()[0]!.id).toBe('adr-2');
  });

  it('filters the list by id', () => {
    component.searchTerm.set('adr-3');
    expect(component.filtered()).toHaveLength(1);
    expect(component.filtered()[0]!.id).toBe('adr-3');
  });

  it('returns empty when no match', () => {
    component.searchTerm.set('nonexistent');
    expect(component.filtered()).toHaveLength(0);
  });

  it('calls dialogRef.close with the selected option', () => {
    component.select(mockOptions[1]!);
    expect(dialogRefClose).toHaveBeenCalledWith(mockOptions[1]);
  });

  it('closes the dialog when a rendered list item is clicked', () => {
    const items = fixture.nativeElement.querySelectorAll('.option-list button.option') as NodeListOf<HTMLElement>;
    expect(items.length).toBe(3);
    (items[1] as HTMLElement).click();
    expect(dialogRefClose).toHaveBeenCalledWith(mockOptions[1]);
  });

  it('is case-insensitive when filtering', () => {
    component.searchTerm.set('FIRST');
    expect(component.filtered()).toHaveLength(1);
    expect(component.filtered()[0]!.id).toBe('adr-1');
  });

  it('filters the rendered options as the user types and shows an empty state', () => {
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = 'second';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const items = fixture.nativeElement.querySelectorAll('.option') as NodeListOf<HTMLElement>;
    expect(items).toHaveLength(1);
    expect(items[0]?.textContent).toContain('Second Decision');

    input.value = 'nonexistent';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('.option')).toHaveLength(0);
    expect(fixture.nativeElement.querySelector('.empty-state')).toBeTruthy();
  });

  it('clears the search from the inline clear button', () => {
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = 'second';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    const clear = fixture.nativeElement.querySelector('button[matSuffix]') as HTMLButtonElement;
    expect(clear).toBeTruthy();

    clear.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('.option')).toHaveLength(3);
    expect(input.value).toBe('');
  });

  it('closes without a selection from the cancel action', () => {
    const cancel = fixture.nativeElement.querySelector('mat-dialog-actions button') as HTMLButtonElement;

    cancel.click();

    expect(dialogRefClose).toHaveBeenCalledWith(undefined);
  });
});
