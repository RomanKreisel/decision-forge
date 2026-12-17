import { describe, expect, it } from 'vitest';
import { routes } from './app.routes';
import { ExportPageComponent } from './features/export/export-page.component';

describe('application routes', () => {
  it('lazy-loads the export page from /export', async () => {
    const route = routes.find((candidate) => candidate.path === 'export');
    expect(route).toBeTruthy();

    const loadComponent = route?.loadComponent;
    expect(typeof loadComponent).toBe('function');
    const component = await (loadComponent as () => Promise<unknown>)();
    expect(component).toBe(ExportPageComponent);
  });
});
