import { inject, Injector } from '@angular/core';
import type { CanDeactivateFn } from '@angular/router';
import { firstValueFrom } from 'rxjs';

export interface CanDeactivateComponent {
  canDeactivate(): boolean;
}

export type UnsavedChangesDialogResult = 'leave' | 'stay';

/**
 * Asks for confirmation when leaving a form with unsaved changes.
 *
 * The dialog is only loaded when it is actually shown. Keeping the Material
 * dialog out of the eager module graph avoids pulling the CDK overlay into the
 * initial bundle for a feature that most navigations never use.
 */
export const unsavedChangesGuard: CanDeactivateFn<CanDeactivateComponent> = async (
  component: CanDeactivateComponent | undefined,
) => {
  if (!component || component.canDeactivate()) {
    return true;
  }

  const injector = inject(Injector);
  const [{ MatDialog }, { UnsavedChangesDialogComponent }] = await Promise.all([
    import('@angular/material/dialog'),
    import('./unsaved-changes-dialog.component'),
  ]);

  const dialogRef = injector.get(MatDialog).open(UnsavedChangesDialogComponent, { width: '420px' });
  const result = (await firstValueFrom(dialogRef.afterClosed())) as UnsavedChangesDialogResult | undefined;
  return result === 'leave';
};
