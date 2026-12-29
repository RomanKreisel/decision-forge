import { type Routes } from '@angular/router';
import { unsavedChangesGuard } from './core/has-unsaved-changes.guard';

export const routes: Routes = [
  {
    path: '',
    loadComponent: () => import('./features/adrs/adr-list/adr-list.component').then(m => m.AdrListComponent),
  },
  {
    path: 'chat-window',
    loadComponent: () => import('./features/chat/chat-window.component').then(m => m.ChatWindowComponent),
  },
  {
    path: 'adrs/new',
    loadComponent: () => import('./features/adrs/adr-form/adr-form.component').then(m => m.AdrFormComponent),
    canDeactivate: [unsavedChangesGuard],
  },
  {
    path: 'adrs/:idSlug/edit',
    loadComponent: () => import('./features/adrs/adr-form/adr-form.component').then(m => m.AdrFormComponent),
    canDeactivate: [unsavedChangesGuard],
  },
  {
    path: 'adrs/:idSlug',
    loadComponent: () => import('./features/adrs/adr-detail/adr-detail.component').then(m => m.AdrDetailComponent),
  },
  {
    path: 'lint',
    loadComponent: () => import('./features/lint/lint-page.component').then(m => m.LintPageComponent),
  },
  {
    path: 'changes',
    loadComponent: () => import('./features/changes/changes-page.component').then(m => m.ChangesPageComponent),
  },
  {
    path: 'export',
    loadComponent: () => import('./features/export/export-page.component').then(m => m.ExportPageComponent),
  },
  {
    // The former review surface is the change journal now; keep old links alive.
    path: 'reviews',
    redirectTo: 'changes',
    pathMatch: 'full',
  },
  {
    path: 'settings',
    loadComponent: () => import('./features/settings/app-settings.component').then(m => m.AppSettingsComponent),
    canDeactivate: [unsavedChangesGuard],
  },
  { path: '**', redirectTo: '' },
];
