import { describe, expect, it } from 'vitest';
import { routes } from './app.routes';
import { unsavedChangesGuard } from './core/has-unsaved-changes.guard';
import { AdrListComponent } from './features/adrs/adr-list/adr-list.component';
import { AdrFormComponent } from './features/adrs/adr-form/adr-form.component';
import { AdrDetailComponent } from './features/adrs/adr-detail/adr-detail.component';
import { LintPageComponent } from './features/lint/lint-page.component';
import { ChangesPageComponent } from './features/changes/changes-page.component';
import { ExportPageComponent } from './features/export/export-page.component';
import { AppSettingsComponent } from './features/settings/app-settings.component';
import { ChatWindowComponent } from './features/chat/chat-window.component';

function routeFor(path: string) {
  const route = routes.find((candidate) => candidate.path === path);
  expect(route, `route ${path}`).toBeTruthy();
  return route!;
}

describe('application routes', () => {
  it.each([
    ['', AdrListComponent],
    ['chat-window', ChatWindowComponent],
    ['adrs/new', AdrFormComponent],
    ['adrs/:idSlug/edit', AdrFormComponent],
    ['adrs/:idSlug', AdrDetailComponent],
    ['lint', LintPageComponent],
    ['changes', ChangesPageComponent],
    ['export', ExportPageComponent],
    ['settings', AppSettingsComponent],
  ] as const)('lazy-loads %s from the route table', async (path, expected) => {
    const route = routeFor(path);
    expect(typeof route.loadComponent).toBe('function');

    const component = await (route.loadComponent as () => Promise<unknown>)();

    expect(component).toBe(expected);
  });

  it.each(['adrs/new', 'adrs/:idSlug/edit', 'settings'])(
    'guards unsaved changes when leaving %s',
    (path) => {
      expect(routeFor(path).canDeactivate).toEqual([unsavedChangesGuard]);
    },
  );

  it('does not guard read-only routes', () => {
    for (const path of ['', 'chat-window', 'adrs/:idSlug', 'lint', 'changes', 'export']) {
      expect(routeFor(path).canDeactivate).toBeUndefined();
    }
  });

  it('redirects the retired reviews path and unknown paths', () => {
    const reviews = routeFor('reviews');
    expect(reviews.redirectTo).toBe('changes');
    expect(reviews.pathMatch).toBe('full');
    expect(routeFor('**').redirectTo).toBe('');
  });
});
