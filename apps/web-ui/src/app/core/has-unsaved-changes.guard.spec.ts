import { Component } from '@angular/core';
import type { ActivatedRouteSnapshot, RouterStateSnapshot } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { By } from '@angular/platform-browser';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { of } from 'rxjs';
import { translocoProviders } from './transloco.config';
import {
  type CanDeactivateComponent,
  type UnsavedChangesDialogResult,
  unsavedChangesGuard,
} from './has-unsaved-changes.guard';
import { UnsavedChangesDialogComponent } from './unsaved-changes-dialog.component';

@Component({
  standalone: true,
  template: '',
})
class TestComponent implements CanDeactivateComponent {
  dirty = false;
  canDeactivate(): boolean {
    return !this.dirty;
  }
}

describe('unsavedChangesGuard', () => {
  let dialogMock: { open: ReturnType<typeof vi.fn> };
  let dialogResult: UnsavedChangesDialogResult | undefined;
  let component: TestComponent;

  beforeEach(() => {
    dialogResult = undefined;
    dialogMock = {
      open: vi.fn(() => ({
        afterClosed: () => of(dialogResult),
      })),
    };

    TestBed.configureTestingModule({
      imports: [MatDialogModule, MatButtonModule],
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: MatDialog, useValue: dialogMock },
      ],
    });

    component = new TestComponent();
  });

  function runGuard(): Promise<boolean> {
    const result = TestBed.runInInjectionContext(() =>
      unsavedChangesGuard(
        component,
        undefined as unknown as ActivatedRouteSnapshot,
        undefined as unknown as RouterStateSnapshot,
        undefined as unknown as RouterStateSnapshot,
      ),
    );
    return Promise.resolve(result) as Promise<boolean>;
  }

  it('allows navigation when the component is clean without opening a dialog', async () => {
    component.dirty = false;

    await expect(runGuard()).resolves.toBe(true);
    expect(dialogMock.open).not.toHaveBeenCalled();
  });

  it('allows navigation when the component is undefined', async () => {
    component = undefined as unknown as TestComponent;

    await expect(runGuard()).resolves.toBe(true);
    expect(dialogMock.open).not.toHaveBeenCalled();
  });

  it('opens the dialog and blocks navigation when stay is chosen', async () => {
    component.dirty = true;
    dialogResult = 'stay';

    await expect(runGuard()).resolves.toBe(false);
    expect(dialogMock.open).toHaveBeenCalled();
  });

  it('opens the dialog and allows navigation when leave is chosen', async () => {
    component.dirty = true;
    dialogResult = 'leave';

    await expect(runGuard()).resolves.toBe(true);
    expect(dialogMock.open).toHaveBeenCalled();
  });

  it('blocks navigation when the dialog is dismissed without a choice', async () => {
    component.dirty = true;
    dialogResult = undefined;

    await expect(runGuard()).resolves.toBe(false);
    expect(dialogMock.open).toHaveBeenCalled();
  });

  it('renders the unsaved-changes dialog with translated text', () => {
    const fixture = TestBed.createComponent(UnsavedChangesDialogComponent);
    fixture.detectChanges();

    const heading = fixture.debugElement.query(By.css('h2[mat-dialog-title]')).nativeElement as HTMLElement;
    expect(heading.textContent).toContain('Unsaved changes');

    const stayButton = fixture.debugElement.queryAll(By.css('button'))[0]!.nativeElement as HTMLElement;
    expect(stayButton.textContent).toContain('Stay');

    const leaveButton = fixture.debugElement.queryAll(By.css('button'))[1]!.nativeElement as HTMLElement;
    expect(leaveButton.textContent).toContain('Leave anyway');
  });
});
