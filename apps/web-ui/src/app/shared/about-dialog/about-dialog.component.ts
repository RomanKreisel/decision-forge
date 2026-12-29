import { Component, computed, inject, signal, viewChild, type ElementRef } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { TranslocoPipe } from '@jsverse/transloco';
import { AboutService } from '../../core/about.service';
import type { AboutBody } from '../../core/api/generated';
import { parseNotices, type NoticeComponent } from './notices';

type AboutTab = 'about' | 'thirdParty';

function matchesNotice(component: NoticeComponent, query: string): boolean {
  const haystack = `${component.name}\n${component.license}\n${component.source}\n${component.text}`.toLowerCase();
  return haystack.includes(query);
}

/** Product version, project license and searchable third-party notices. */
@Component({
  selector: 'df-about-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, MatFormFieldModule, MatInputModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'about.title' | transloco }}</h2>
    <div class="about-tabs" role="tablist" [attr.aria-label]="'about.tabsLabel' | transloco">
      <button
        type="button"
        role="tab"
        id="about-tab-about"
        data-testid="about-tab-about"
        class="about-tab"
        [class.active]="tab() === 'about'"
        [attr.aria-selected]="tab() === 'about'"
        aria-controls="about-panel-about"
        (click)="setTab('about')"
      >
        {{ 'about.tabs.about' | transloco }}
      </button>
      <button
        type="button"
        role="tab"
        id="about-tab-third-party"
        data-testid="about-tab-third-party"
        class="about-tab"
        [class.active]="tab() === 'thirdParty'"
        [attr.aria-selected]="tab() === 'thirdParty'"
        aria-controls="about-panel-third-party"
        (click)="setTab('thirdParty')"
      >
        {{ 'about.tabs.thirdParty' | transloco }}
      </button>
    </div>
    <mat-dialog-content class="about-content">
      @if (loading()) {
        <p class="about-status" data-testid="about-loading">{{ 'about.loading' | transloco }}</p>
      } @else if (about(); as info) {
        <div
          class="about-components"
          #components
          data-testid="about-components"
        >
          @if (tab() === 'about') {
          <section
            id="about-panel-about"
            role="tabpanel"
            aria-labelledby="about-tab-about"
            data-testid="about-panel-about"
            class="about-panel"
          >
            <h3 class="about-name">{{ info.name }}</h3>
            <dl class="about-meta">
              <div>
                <dt>{{ 'about.version' | transloco }}</dt>
                <dd data-testid="about-version">{{ info.version }}</dd>
              </div>
              <div>
                <dt>{{ 'about.license' | transloco }}</dt>
                <dd data-testid="about-license">
                  <a
                    href="https://opensource.org/licenses/MIT"
                    target="_blank"
                    rel="noopener noreferrer"
                  >{{ info.license }}</a>
                </dd>
              </div>
              <div>
                <dt>{{ 'about.source' | transloco }}</dt>
                <dd>
                  <a
                    [href]="info.source"
                    target="_blank"
                    rel="noopener noreferrer"
                    data-testid="about-source"
                  >{{ info.source }}</a>
                </dd>
              </div>
            </dl>
            <p class="about-own-license-label">{{ 'about.ownLicense' | transloco }}</p>
            @if (own(); as ownComponent) {
              <pre class="about-license-text" data-testid="about-license-text">{{ ownComponent.text }}</pre>
            }
          </section>
        } @else {
          <section
            id="about-panel-third-party"
            role="tabpanel"
            aria-labelledby="about-tab-third-party"
            data-testid="about-panel-third-party"
            class="about-panel third-party"
          >
            <div class="about-controls">
              <p class="about-hint">{{ 'about.thirdPartyHint' | transloco }}</p>
              <mat-form-field appearance="outline" subscriptSizing="dynamic" class="about-search-field">
                <mat-label>{{ 'about.searchLabel' | transloco }}</mat-label>
                <input
                  matInput
                  type="search"
                  data-testid="about-search"
                  [value]="query()"
                  (input)="onSearch($event)"
                  [attr.placeholder]="'about.searchPlaceholder' | transloco"
                />
              </mat-form-field>
              <p class="about-count" data-testid="about-count" aria-live="polite">
                {{ 'about.count' | transloco: { shown: shownCount(), total: totalCount() } }}
              </p>
            </div>
            @for (group of filteredGroups(); track group.name) {
              <section class="about-group">
                <h3>{{ group.name }}</h3>
                @for (component of group.components; track $index) {
                  <details class="about-component" [attr.data-component]="component.name">
                    <summary>
                      <span class="component-name">{{ component.name }}</span>
                      <span class="component-license">{{ component.license }}</span>
                    </summary>
                    @if (component.source) {
                      <p class="component-source">
                        <a [href]="component.source" target="_blank" rel="noopener noreferrer">{{ component.source }}</a>
                      </p>
                    }
                    <pre>{{ component.text }}</pre>
                  </details>
                }
              </section>
            } @empty {
              <p class="about-empty" role="status" data-testid="about-search-empty">
                {{ 'about.searchEmpty' | transloco: { query: query().trim() } }}
              </p>
            }
          </section>
          }
        </div>
      } @else {
        <p class="about-status error" role="alert" data-testid="about-error">{{ 'about.loadError' | transloco }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" [mat-dialog-close]="true">{{ 'about.close' | transloco }}</button>
    </mat-dialog-actions>
  `,
  styles: [
    `
      :host { display: flex; flex-direction: column; min-width: 0; }
      .about-tabs { display: flex; gap: var(--df-space-2); flex-wrap: wrap; margin: 0 0 var(--df-space-4); border-bottom: 1px solid var(--mat-sys-outline-variant); }
      .about-tab { appearance: none; border: 0; border-bottom: 2px solid transparent; background: transparent; color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-label-large); padding: var(--df-space-2) var(--df-space-3); cursor: pointer; border-radius: var(--df-radius-sm) var(--df-radius-sm) 0 0; }
      .about-tab:hover { background: var(--mat-sys-surface-container-high); }
      .about-tab.active { color: var(--mat-sys-primary); border-bottom-color: var(--mat-sys-primary); }
      .about-tab:focus-visible { outline: 2px solid var(--mat-sys-primary); outline-offset: 2px; }
      mat-dialog-content.about-content { display: flex; flex-direction: column; min-height: 0; max-height: none; overflow: hidden; }
      .about-panel { display: flex; flex-direction: column; gap: var(--df-space-3); min-width: 0; }
      .about-controls { position: sticky; top: 0; z-index: 1; display: flex; flex-direction: column; gap: var(--df-space-2); padding-bottom: var(--df-space-2); background: var(--mat-sys-surface); }
      .about-name { margin: 0; font: var(--mat-sys-headline-small); }
      .about-meta { display: grid; gap: var(--df-space-2); margin: 0; }
      .about-meta > div { display: flex; gap: var(--df-space-3); align-items: baseline; flex-wrap: wrap; }
      .about-meta dt { min-width: 90px; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .about-meta dd { margin: 0; overflow-wrap: anywhere; }
      .about-meta a { color: var(--mat-sys-primary); }
      .about-own-license-label { margin: 0; font: var(--mat-sys-label-large); }
      .about-license-text, .about-component pre {
        margin: 0;
        padding: 12px;
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-surface-container);
        color: var(--mat-sys-on-surface);
        white-space: pre-wrap;
        overflow-wrap: anywhere;
        font-family: ui-monospace, monospace;
        font-size: 12px;
        line-height: 1.5;
      }
      .about-hint { margin: 0; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .about-search-field { width: 100%; }
      .about-count { margin: 0; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .about-components { display: flex; flex-direction: column; gap: var(--df-space-3); min-width: 0; max-height: clamp(120px, calc(90vh - 220px), 500px); overflow-y: auto; }
      .about-group { display: flex; flex-direction: column; gap: var(--df-space-2); min-width: 0; }
      .about-group > h3 { margin: 0; font: var(--mat-sys-title-small); }
      .about-component { border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); padding: var(--df-space-2) var(--df-space-3); min-width: 0; }
      .about-component summary { display: flex; gap: var(--df-space-3); align-items: baseline; cursor: pointer; }
      .component-name { font: var(--mat-sys-body-medium); font-weight: 500; overflow-wrap: anywhere; }
      .component-license { margin-left: auto; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); white-space: nowrap; }
      .about-component[open] summary { margin-bottom: var(--df-space-2); }
      .component-source { margin: 0 0 var(--df-space-2); font: var(--mat-sys-body-small); overflow-wrap: anywhere; }
      .component-source a { color: var(--mat-sys-primary); }
      .about-status { margin: 0; font: var(--mat-sys-body-medium); color: var(--mat-sys-on-surface-variant); }
      .about-status.error { color: var(--mat-sys-error); }
      .about-empty { margin: 0; font: var(--mat-sys-body-medium); color: var(--mat-sys-on-surface-variant); }
    `,
  ],
})
export class AboutDialogComponent {
  private readonly aboutService = inject(AboutService);
  private readonly componentsRef = viewChild<ElementRef<HTMLDivElement>>('components');

  readonly tab = signal<AboutTab>('about');
  readonly loading = signal(true);
  readonly query = signal('');
  readonly about = signal<AboutBody | undefined>(undefined);

  private readonly groups = computed(() => {
    const info = this.about();
    return info === undefined ? [] : parseNotices(info.notices);
  });
  readonly own = computed(() => {
    const group = this.groups().find((entry) => entry.name === 'DecisionForge');
    return group?.components.find((component) => component.name === 'DecisionForge') ?? group?.components[0];
  });
  private readonly thirdPartyGroups = computed(() =>
    this.groups()
      .filter((group) => group.name !== 'DecisionForge')
      .map((group) => ({ name: group.name, components: group.components })),
  );
  readonly filteredGroups = computed(() => {
    const query = this.query().trim().toLowerCase();
    if (query === '') {
      return this.thirdPartyGroups();
    }
    return this.thirdPartyGroups()
      .map((group) => ({
        name: group.name,
        components: group.components.filter((component) => matchesNotice(component, query)),
      }))
      .filter((group) => group.components.length > 0);
  });
  readonly totalCount = computed(() =>
    this.thirdPartyGroups().reduce((sum, group) => sum + group.components.length, 0),
  );
  readonly shownCount = computed(() =>
    this.filteredGroups().reduce((sum, group) => sum + group.components.length, 0),
  );

  constructor() {
    void this.load();
  }

  setTab(tab: AboutTab): void {
    this.tab.set(tab);
    this.resetScroll();
  }

  onSearch(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
    this.resetScroll();
  }

  private resetScroll(): void {
    const element = this.componentsRef()?.nativeElement;
    if (element) {
      element.scrollTop = 0;
    }
  }

  private async load(): Promise<void> {
    this.loading.set(true);
    const info = await this.aboutService.load();
    if (info !== undefined) {
      this.about.set(info);
    }
    this.loading.set(false);
  }
}
