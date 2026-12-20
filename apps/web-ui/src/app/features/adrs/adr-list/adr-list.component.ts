import { Component, HostListener, computed, effect, inject, linkedSignal, signal, untracked, viewChild, type ElementRef } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink, ActivatedRoute, type ParamMap } from '@angular/router';
import { BreakpointObserver } from '@angular/cdk/layout';
import { map } from 'rxjs';
import { Title } from '@angular/platform-browser';
import { form, FormField } from '@angular/forms/signals';
import { TranslocoPipe, translateSignal } from '@jsverse/transloco';
import { MatTableDataSource, MatTableModule } from '@angular/material/table';
import { MatSort, MatSortModule, type Sort } from '@angular/material/sort';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { AdrService } from '../../../core/adr.service';
import { AiSearchService, type AiSearchHit, type SearchMatchRating } from '../../../core/ai-search.service';
import { ConfigService } from '../../../core/config.service';
import { DataRefreshService } from '../../../core/data-refresh.service';
import { CLOCK } from '../../../core/clock.token';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { UiPreferencesService } from '../../../core/ui-preferences.service';
import { adrReadPath, CREATE_ADR_PATH } from '../../../core/adr-route';
import { DEFAULT_ADR_STATUSES, isDefaultStatusSelection, statusStyle } from '../../../shared/adr-status';
import { SkeletonComponent } from '../../../shared/skeleton/skeleton.component';
import { AiAnswerCardComponent } from '../../../shared/ai-answer-card/ai-answer-card.component';
import { LabelChipComponent } from '../../../shared/label-chip/label-chip.component';
import { renderAnswerMarkdown } from '../../../shared/markdown/markdown-pipeline';
import type { AdrStatus } from '../../../core/model/adr.model';

export interface AdrRow {
  id: string;
  title: string;
  status: AdrStatus;
  date: string;
  labels: string[];
  rating?: SearchMatchRating;
}

type SortCol = 'title' | 'status' | 'date';
type SortDir = 'asc' | 'desc';

@Component({
  selector: 'df-adr-list',
  imports: [
    MatTableModule,
    MatSortModule,
    MatButtonModule,
    MatIconModule,
    MatTooltipModule,
    MatProgressSpinnerModule,
    FormField,
    RouterLink,
    TranslocoPipe,
    SkeletonComponent,
    AiAnswerCardComponent,
    LabelChipComponent,
  ],
  template: `
    <div class="list-page">
      <header class="page-header">
        <div class="page-title-block">
          <h1>{{ 'adr.list.heading' | transloco }}</h1>
          <p class="page-subtitle result-count" aria-live="polite">
            {{ 'adr.list.showingCount' | transloco: { shown: totalAdrs(), total: searchMatchCount() } }}
          </p>
        </div>
        <a mat-flat-button class="new-adr-link" color="primary" [routerLink]="createPath">
          {{ 'adr.list.newAdr' | transloco }}
        </a>
      </header>

      <div class="toolbar">
        <div class="search-panel">
          <label class="search-caption" for="adr-search-input">{{ 'adr.list.searchLabel' | transloco }}</label>
          <div class="search-field">
            <mat-icon class="search-icon" aria-hidden="true">search</mat-icon>
            <input
              #searchInput
              id="adr-search-input"
              class="search-input"
              type="search"
              data-testid="search-input"
              [formField]="searchForm"
              [attr.aria-label]="'adr.list.searchPlaceholder' | transloco"
              [placeholder]="('adr.list.searchPlaceholder' | transloco) + ' (/)'"
              (keydown.escape)="clearSearch()"
              (keydown.enter)="commitSearch()"
            />
            @if (searchTerm()) {
              <button
                mat-icon-button
                type="button"
                class="search-clear"
                data-testid="search-clear"
                (click)="clearSearch(); searchInput.focus()"
                [attr.aria-label]="'adr.list.clearSearch' | transloco"
              >
                <mat-icon>close</mat-icon>
              </button>
            }
          </div>
          <button
            mat-stroked-button
            type="button"
            class="search-submit"
            data-testid="search-submit"
            (click)="commitSearch()"
          >
            <mat-icon aria-hidden="true">search</mat-icon>
            {{ 'adr.list.searchAction' | transloco }}
          </button>
          @if (aiSearchAvailable()) {
            <div class="search-mode" role="group" [attr.aria-label]="'search.mode.label' | transloco">
              <button
                type="button"
                class="search-mode-button"
                [class.selected]="searchMode() === 'keyword'"
                [attr.aria-pressed]="searchMode() === 'keyword'"
                data-testid="list-search-mode-keyword"
                (click)="setSearchMode('keyword')"
              >
                {{ 'search.mode.keyword' | transloco }}
              </button>
              <button
                type="button"
                class="search-mode-button"
                [class.selected]="searchMode() === 'semantic'"
                [attr.aria-pressed]="searchMode() === 'semantic'"
                data-testid="list-search-mode-ai"
                (click)="setSearchMode('semantic')"
              >
                {{ 'search.mode.ai' | transloco }}
              </button>
            </div>
          }
          @if (searching()) {
            <mat-progress-spinner
              class="search-spinner"
              mode="indeterminate"
              diameter="20"
              aria-hidden="true"
              data-testid="list-search-spinner"
            ></mat-progress-spinner>
          }
        </div>
        <div class="spacer"></div>
      </div>

      <div class="filter-bar">
        <button
          type="button"
          class="filter-toggle"
          data-testid="filter-toggle"
          aria-controls="adr-filter-panel"
          [attr.aria-expanded]="filtersOpen()"
          (click)="filtersOpen.set(!filtersOpen())"
        >
          <mat-icon aria-hidden="true">filter_list</mat-icon>
          <span>{{ 'adr.list.filters' | transloco }}</span>
          @if (activeFilterCount() > 0) {
            <span class="filter-count" data-testid="filter-count">{{ activeFilterCount() }}</span>
          }
          <mat-icon class="filter-chevron" aria-hidden="true">{{ filtersOpen() ? 'expand_less' : 'expand_more' }}</mat-icon>
        </button>
      </div>

      @if (filtersOpen()) {
        <div class="filter-panel" id="adr-filter-panel" data-testid="filter-panel">
          <div class="filter-group">
            <span class="filter-label">{{ 'adr.list.filterLabelStatus' | transloco }}</span>
            <div class="filter-chips">
              <button
                type="button"
                class="status-chip all-statuses-chip"
                [class.selected]="isDefaultStatuses(statuses())"
                [attr.aria-pressed]="isDefaultStatuses(statuses())"
                data-testid="status-all"
                (click)="selectAllStatuses()"
              >
                <mat-icon class="chip-check" aria-hidden="true">{{ isDefaultStatuses(statuses()) ? 'check' : '' }}</mat-icon>
                <span class="status-name">{{ 'adr.list.filterAllStatuses' | transloco }}</span>
              </button>
              @for (status of allStatuses; track status) {
                <button
                  type="button"
                  class="status-chip"
                  [class.selected]="statuses().includes(status)"
                  [style]="statusStyle(status)"
                  [attr.aria-pressed]="statuses().includes(status)"
                  (click)="toggleStatus(status)"
                >
                  <mat-icon class="chip-check" aria-hidden="true">{{ statuses().includes(status) ? 'check' : '' }}</mat-icon>
                  <span class="status-name">{{ 'adr.status.' + status | transloco }} ({{ statusCounts()[status] }})</span>
                </button>
              }
            </div>
          </div>

          @if (availableLabels().length > 0) {
            <div class="filter-group">
              <span class="filter-label">{{ 'adr.list.filterLabelLabels' | transloco }}</span>
              <div class="filter-chips">
                <button
                  type="button"
                  class="label-filter-chip all-labels"
                  [class.selected]="selectedLabels().length === 0"
                  [attr.aria-pressed]="selectedLabels().length === 0"
                  (click)="clearLabelFilter()"
                >
                  {{ 'adr.list.filterAllLabels' | transloco }}
                </button>
                @for (label of availableLabels(); track label) {
                  <button
                    type="button"
                    class="label-filter-chip"
                    [class.selected]="selectedLabels().includes(label)"
                    [attr.aria-pressed]="selectedLabels().includes(label)"
                    (click)="toggleLabel(label)"
                  >
                    <df-label-chip [name]="label" />
                    <span class="label-filter-count">({{ labelCounts()[label] }})</span>
                  </button>
                }
              </div>
            </div>
          }

          @if (hasActiveFilters()) {
            <div class="filter-actions">
              <button mat-button type="button" class="clear-filters" (click)="clearFilters()">
                {{ 'adr.list.clearFilters' | transloco }}
              </button>
            </div>
          }
        </div>
      }

      <div class="list-body">

        @if (notice(); as noticeKey) {
          <div class="search-notice" role="status" aria-live="polite" data-testid="search-notice">
            <span class="notice-copy">
              <span>{{ noticeKey | transloco }}</span>
              @if (noticeDetail(); as detail) {
                <details class="notice-details">
                  <summary>{{ 'search.technicalDetails' | transloco }}</summary>
                  <small class="notice-detail">{{ detail }}</small>
                </details>
              }
            </span>
            <button mat-button type="button" (click)="dismissNotice()" data-testid="search-notice-dismiss">
              {{ 'search.dismiss' | transloco }}
            </button>
          </div>
        }

        @if (semanticActive() && answerHtml(); as answer) {
          <df-ai-answer-card
            data-testid="search-answer"
            [title]="'search.answerTitle' | transloco"
            [badge]="'search.answerGenerated' | transloco"
            [grounded]="'search.answerGrounded' | transloco"
            [collapsed]="prefs.searchAnswerCollapsed()"
            (toggled)="prefs.setSearchAnswerCollapsed(!prefs.searchAnswerCollapsed())"
          >
            <div [innerHTML]="answer"></div>
          </df-ai-answer-card>
        }

        @if (firstLoad() || (searching() && totalAdrs() === 0)) {
          <div class="skeleton-rows" aria-busy="true" [attr.aria-label]="'adr.list.loadingLabel' | transloco">
            <div class="skeleton-header"><df-skeleton height="14px" width="140px"></df-skeleton></div>
            @for (i of skeletonRows; track i) {
              <div class="sk-row">
                <df-skeleton height="16px"></df-skeleton>
                <df-skeleton height="24px" width="96px"></df-skeleton>
                <df-skeleton height="16px" width="110px"></df-skeleton>
              </div>
            }
          </div>
        } @else if (loadFailed()) {
          <div class="error-banner" role="alert">
            <mat-icon aria-hidden="true">error_outline</mat-icon>
            <span>{{ 'adr.list.loadFailed' | transloco }}</span>
            <button mat-button type="button" (click)="retry()">{{ 'adr.list.retry' | transloco }}</button>
          </div>
        } @else {
          <div class="results-region">
            @if (semanticActive() && totalAdrs() === 0) {
              <p class="empty search-empty" data-testid="search-empty">{{ 'search.noResults' | transloco }}</p>
            } @else if (totalAdrs() === 0) {
              <div class="empty-state">
                <mat-icon class="empty-icon" aria-hidden="true">description</mat-icon>
                <h2>{{ 'adr.list.emptyTitle' | transloco }}</h2>
                <p>{{ 'adr.list.empty' | transloco }}</p>
                <p class="empty-hint">{{ 'adr.list.emptyHint' | transloco }}</p>
                <div class="empty-actions">
                  <a mat-flat-button color="primary" [routerLink]="createPath">{{ 'adr.list.newAdr' | transloco }}</a>
                  <a mat-stroked-button routerLink="/settings">{{ 'adr.list.openSettings' | transloco }}</a>
                </div>
              </div>
            } @else if (isNarrow()) {
              <ul class="adr-cards">
                @for (row of rows(); track row.id) {
                  <li class="adr-card">
                    <a class="adr-card-link row-link" [routerLink]="adrReadPath(row.id, row.title)">
                      <span class="adr-card-title">{{ row.title }}</span>
                      <span class="adr-card-meta">
                        <span class="status-tag df-status" [style]="statusStyle(row.status)">{{ 'adr.status.' + row.status | transloco }}</span>
                        <span class="adr-card-date">{{ row.date }}</span>
                        @if (row.rating) {
                          <span class="match-chip" [class]="'match-' + row.rating">{{ matchKey(row.rating) | transloco }}</span>
                        }
                      </span>
                      @if (row.labels.length) {
                        <span class="adr-card-labels">
                          @for (label of row.labels.slice(0, 3); track label) {
                            <df-label-chip [name]="label" />
                          }
                          @if (row.labels.length > 3) {
                            <span class="label-overflow">+{{ row.labels.length - 3 }}</span>
                          }
                        </span>
                      }
                    </a>
                  </li>
                }
              </ul>
            } @else {
              <div class="table-surface">
                <table
                  mat-table
                  matSort
                  [matSortDisabled]="semanticActive()"
                  [dataSource]="dataSource"
                  [matSortActive]="sortCol()"
                  [matSortDirection]="sortDir()"
                  (matSortChange)="onSortChange($event)"
                >
                  <caption class="df-sr-only">{{ 'adr.list.heading' | transloco }}</caption>
                  <ng-container matColumnDef="title">
                    <th mat-header-cell *matHeaderCellDef mat-sort-header>{{ 'adr.list.columnHeaderTitle' | transloco }}</th>
                    <td mat-cell *matCellDef="let row" class="title-cell">
                      <a class="row-link" [routerLink]="adrReadPath(row.id, row.title)">{{ row.title }}</a>
                    </td>
                  </ng-container>

                  <ng-container matColumnDef="status">
                    <th mat-header-cell *matHeaderCellDef mat-sort-header>{{ 'adr.list.columnHeaderStatus' | transloco }}</th>
                    <td mat-cell *matCellDef="let row">
                      <span class="status-tag df-status" [style]="statusStyle(row.status)">{{ 'adr.status.' + row.status | transloco }}</span>
                    </td>
                  </ng-container>

                  <ng-container matColumnDef="date">
                    <th mat-header-cell *matHeaderCellDef mat-sort-header>{{ 'adr.list.columnHeaderDate' | transloco }}</th>
                    <td mat-cell *matCellDef="let row" class="date-cell">{{ row.date }}</td>
                  </ng-container>

                  <ng-container matColumnDef="labels">
                    <th mat-header-cell *matHeaderCellDef>{{ 'adr.list.columnHeaderLabels' | transloco }}</th>
                    <td mat-cell *matCellDef="let row" class="labels-cell" [attr.title]="labelTooltip(row)" [attr.aria-label]="labelTooltip(row)">
                      <div class="labels-cell-inner">
                        @if (row.labels.length) {
                          @for (label of row.labels.slice(0, 2); track label) {
                            <df-label-chip [name]="label" />
                          }
                          @if (row.labels.length > 2) {
                            <span class="label-overflow" [attr.title]="labelTooltip(row)">+{{ row.labels.length - 2 }}</span>
                          }
                        } @else {
                          <span class="label-empty">—</span>
                        }
                      </div>
                    </td>
                  </ng-container>

                  <ng-container matColumnDef="match">
                    <th mat-header-cell *matHeaderCellDef>{{ 'search.match.column' | transloco }}</th>
                    <td mat-cell *matCellDef="let row">
                      @if (row.rating) {
                        <span class="match-chip" [class]="'match-' + row.rating" data-testid="search-match">
                          {{ matchKey(row.rating) | transloco }}
                        </span>
                      }
                    </td>
                  </ng-container>

                  <tr mat-header-row *matHeaderRowDef="displayedColumns(); sticky: true"></tr>
                  <tr mat-row *matRowDef="let row; columns: displayedColumns();" class="adr-row"></tr>
                </table>
              </div>
            }
          </div>
        }
      </div>
    </div>
  `,
  styles: [`
    :host { display: block; height: 100%; min-height: 0; }
    .list-page { display: flex; flex-direction: column; height: 100%; min-height: 0; box-sizing: border-box; padding: var(--df-space-6); max-width: var(--df-content-max); margin: 0 auto; width: 100%; overflow: hidden; }
    .page-header { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--df-space-4); margin-bottom: var(--df-space-4); flex-wrap: wrap; }
    .page-title-block h1 { margin: 0; font: var(--mat-sys-headline-small); color: var(--mat-sys-on-surface); }
    .page-subtitle { margin: var(--df-space-1) 0 0; font: var(--mat-sys-body-medium); color: var(--mat-sys-on-surface-variant); }
    .list-body { flex: 1 1 auto; min-height: 0; overflow: auto; }
    .toolbar { display: flex; align-items: flex-start; gap: var(--df-space-4); margin-bottom: var(--df-space-3); flex-wrap: wrap; }
    .spacer { flex: 1; }
    .search-panel { display: flex; align-items: center; gap: var(--df-space-2); flex: 1 1 420px; flex-wrap: wrap; }
    .search-caption { font: var(--mat-sys-label-large); color: var(--mat-sys-on-surface-variant); white-space: nowrap; }
    .search-field { display: flex; align-items: center; gap: var(--df-space-2); flex: 1 1 280px; min-height: 48px; padding: 0 var(--df-space-2); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-lowest); }
    .search-field:focus-within { border-color: var(--mat-sys-primary); box-shadow: 0 0 0 1px var(--mat-sys-primary); }
      .search-mode { display: inline-flex; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); overflow: hidden; }
      .search-mode-button { border: 0; background: var(--mat-sys-surface-container-lowest); color: var(--mat-sys-on-surface-variant); padding: 8px 12px; font: var(--mat-sys-label-medium); cursor: pointer; }
      .search-mode-button.selected { background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); }
      .search-spinner { margin-left: var(--df-space-2); }
      .search-notice { display: flex; align-items: center; justify-content: space-between; gap: var(--df-space-2); flex-wrap: wrap; border: 1px solid var(--mat-sys-outline-variant); background: var(--mat-sys-surface-container-low); color: var(--mat-sys-on-surface); border-radius: var(--df-radius-md); padding: var(--df-space-2) var(--df-space-3); margin-bottom: var(--df-space-3); }
      .notice-copy { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
      .notice-details { margin-top: 2px; }
      .notice-details summary { cursor: pointer; font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); }
      .notice-detail { display: block; margin-top: 2px; font-family: ui-monospace, monospace; overflow-wrap: anywhere; }
      .match-chip { display: inline-block; padding: 2px 10px; border-radius: 999px; font: var(--mat-sys-label-medium); }
    .labels-cell { vertical-align: middle; }
    .labels-cell-inner { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; max-width: 240px; }
    .mat-column-labels { width: 240px; max-width: 240px; }
    df-label-chip { display: inline-flex; min-width: 0; max-width: 100%; }
    .label-overflow { flex: none; font: var(--mat-sys-label-small); color: var(--mat-sys-on-surface-variant); white-space: nowrap; }
    .label-empty { color: var(--mat-sys-on-surface-variant); }
    .adr-card-labels { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
      .match-high { background: var(--df-diff-add-bg); color: var(--df-diff-add-fg); }
      .match-medium { background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); }
      .match-low { background: var(--mat-sys-surface-container-high); color: var(--mat-sys-on-surface-variant); }
      .search-empty { padding: var(--df-space-6) 0; text-align: center; }
    .search-icon { color: var(--mat-sys-on-surface-variant); }
    .search-input { flex: 1 1 auto; min-width: 0; height: 46px; border: 0; background: transparent; color: var(--mat-sys-on-surface); font: var(--mat-sys-body-large); outline: none; }
    .search-input::-webkit-search-cancel-button,
    .search-input::-webkit-search-decoration,
    .search-input::-webkit-search-results-button,
    .search-input::-webkit-search-results-decoration { -webkit-appearance: none; appearance: none; display: none; }
    .search-clear { flex: 0 0 auto; }
    .filter-bar { display: flex; align-items: center; flex-wrap: wrap; gap: var(--df-space-2); margin-bottom: var(--df-space-2); }
    .filter-toggle { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 0 var(--df-space-3); border: 1px solid var(--mat-sys-outline-variant); border-radius: 999px; background: transparent; color: var(--mat-sys-on-surface); font: var(--mat-sys-label-large); cursor: pointer; }
    .filter-toggle:hover { border-color: var(--mat-sys-outline); }
    .filter-toggle:focus-visible { outline: var(--df-focus-ring); outline-offset: 2px; }
    .filter-count { display: inline-flex; align-items: center; justify-content: center; min-width: 20px; height: 20px; padding: 0 6px; border-radius: 999px; background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); font: var(--mat-sys-label-small); }
    .filter-chevron { color: var(--mat-sys-on-surface-variant); }
    .filter-panel { display: flex; flex: none; flex-direction: column; gap: var(--df-space-2); padding: var(--df-space-3); margin-bottom: var(--df-space-4); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-low); max-height: 40vh; overflow: auto; }
    .filter-group { display: flex; align-items: flex-start; gap: var(--df-space-2); flex-wrap: wrap; }
    .filter-chips { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; }
    .filter-label { min-width: 56px; padding-top: 8px; font: var(--mat-sys-label-large); color: var(--mat-sys-on-surface-variant); }
    .filter-actions { display: flex; justify-content: flex-end; }
    .status-chip { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 2px var(--df-space-3); border: 1px solid transparent; border-radius: 999px; background: var(--df-pill-bg, var(--mat-sys-surface-container-high)); color: var(--df-pill-fg, var(--mat-sys-on-surface)); font: var(--mat-sys-label-large); cursor: pointer; }
    .status-chip.selected { border-color: var(--df-pill-fg, var(--mat-sys-primary)); box-shadow: 0 0 0 2px color-mix(in srgb, var(--df-pill-fg, var(--mat-sys-primary)) 25%, transparent); }
    .status-chip:hover { border-color: var(--df-pill-fg, var(--mat-sys-outline)); }
    .status-chip.all-statuses-chip { background: var(--mat-sys-surface-container-lowest); color: var(--mat-sys-on-surface); border-color: var(--mat-sys-outline-variant); }
    .status-chip.all-statuses-chip.selected { border-color: var(--mat-sys-primary); color: var(--mat-sys-primary); box-shadow: 0 0 0 2px color-mix(in srgb, var(--mat-sys-primary) 25%, transparent); }
    .chip-check { width: 18px; height: 18px; font-size: 18px; }
    .label-filter-chip { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; padding: 2px 8px 2px 2px; border: 1px solid transparent; border-radius: 999px; background: transparent; color: var(--mat-sys-on-surface); cursor: pointer; }
    .label-filter-chip:hover { border-color: var(--mat-sys-outline); }
    .label-filter-chip.selected { border-color: var(--mat-sys-primary); background: color-mix(in srgb, var(--mat-sys-primary) 8%, transparent); }
    .label-filter-chip.all-labels { min-height: 36px; padding: 0 var(--df-space-3); border-color: var(--mat-sys-outline-variant); font: var(--mat-sys-label-large); }
    .label-filter-chip.all-labels.selected { border-color: var(--mat-sys-primary); color: var(--mat-sys-primary); background: transparent; }
    .label-filter-count { font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
    .clear-filters { margin-left: var(--df-space-1); }
    .table-surface { border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); overflow: auto; background: var(--mat-sys-surface-container-low); }
    table { width: 100%; background: transparent; }
    .adr-row { position: relative; }
    .adr-row:hover td { background: color-mix(in srgb, var(--mat-sys-on-surface) 4%, transparent); }
    .row-link { color: var(--mat-sys-on-surface); text-decoration: none; font: var(--mat-sys-body-large); }
    .row-link::after { content: ''; position: absolute; inset: 0; }
    .adr-row .row-link:focus-visible::after { outline: var(--df-focus-ring); outline-offset: -2px; border-radius: var(--df-radius-sm); }
    .date-cell { color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-body-medium); }
    .status-tag, .df-status { display: inline-flex; align-items: center; padding: 2px 10px; border-radius: 999px; color: var(--df-pill-fg, var(--mat-sys-on-surface)); background: var(--df-pill-bg, var(--mat-sys-surface-container-high)); font: var(--mat-sys-label-medium); }
    .skeleton-header { margin-bottom: var(--df-space-3); }
    .skeleton-rows .sk-row { display: grid; grid-template-columns: 1fr 110px 120px; gap: var(--df-space-3); padding: var(--df-space-3) 0; border-bottom: 1px solid var(--mat-sys-outline-variant); }
    .empty-state { text-align: center; padding: var(--df-space-8) var(--df-space-4); color: var(--mat-sys-on-surface-variant); }
    .empty-icon { font-size: 48px; width: 48px; height: 48px; color: var(--mat-sys-outline); }
    .empty-state h2 { margin: var(--df-space-2) 0; font: var(--mat-sys-title-large); color: var(--mat-sys-on-surface); }
    .empty-state p { margin: 0 0 var(--df-space-4); }
    .empty-actions { display: flex; gap: var(--df-space-2); justify-content: center; flex-wrap: wrap; }
    .error-banner { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; background: var(--mat-sys-error-container); border: 1px solid color-mix(in srgb, var(--mat-sys-error) 35%, transparent); border-radius: var(--df-radius-md); padding: var(--df-space-3) var(--df-space-4); margin-bottom: var(--df-space-4); color: var(--mat-sys-on-error-container); }
    .adr-cards { display: flex; flex-direction: column; gap: var(--df-space-2); list-style: none; margin: 0; padding: 0; }
    .adr-card { border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: var(--mat-sys-surface-container-low); list-style: none; }
    .adr-card-link { display: block; padding: var(--df-space-3) var(--df-space-4); color: inherit; text-decoration: none; position: relative; }
    .adr-card-title { display: block; font: var(--mat-sys-title-small); color: var(--mat-sys-on-surface); margin-bottom: var(--df-space-2); }
    .adr-card-meta { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; }
    .adr-card-date { font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
    @media (max-width: 720px), (pointer: coarse) {
      .filter-toggle, .status-chip, .label-filter-chip, .label-filter-chip.all-labels, .search-mode-button { min-height: 44px; }
      .search-clear { min-width: 44px; min-height: 44px; }
    }
    @media (max-width: 720px) { .list-page { padding: var(--df-space-4); } }
  `],
})
export class AdrListComponent {
  private readonly adrService = inject(AdrService);
  private readonly config = inject(ConfigService);
  private readonly aiSearch = inject(AiSearchService);
  private readonly dataRefresh = inject(DataRefreshService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly clock = inject(CLOCK);
  private readonly title = inject(Title);
  private readonly pageHeadline = inject(PageHeadlineService);
  readonly prefs = inject(UiPreferencesService);
  private readonly breakpoint = inject(BreakpointObserver);
  private readonly listTitle = translateSignal('adr.list.title');
  private readonly pageTitleT = translateSignal('adr.list.pageTitle');

  readonly statusStyle = statusStyle;
  readonly adrReadPath = adrReadPath;
  readonly createPath = CREATE_ADR_PATH;
  readonly isNarrow = toSignal(this.breakpoint.observe('(max-width: 720px)').pipe(map((r) => r.matches)), { initialValue: false });
  readonly displayedColumns = computed<string[]>(() => this.semanticActive() ? ['title', 'status', 'date', 'labels', 'match'] : ['title', 'status', 'date', 'labels']);
  // eslint-disable-next-line @typescript-eslint/no-magic-numbers -- skeleton placeholder rows
  readonly skeletonRows = [1, 2, 3, 4, 5, 6, 7, 8];
  readonly allStatuses: AdrStatus[] = ['proposed', 'accepted', 'deprecated', 'superseded', 'rejected'];
  readonly dataSource = new MatTableDataSource<AdrRow>();
  readonly sort = viewChild(MatSort);
  readonly searchInput = viewChild<ElementRef<HTMLInputElement>>('searchInput');
  private searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

  readonly firstLoad = computed(() => !this.semanticActive() && this.adrService.adrs.isLoading() && this.allRows().length === 0);
  readonly loadFailed = computed(() => this.adrService.adrs.error() !== undefined);

  private readonly qp = toSignal(this.route.queryParamMap, { initialValue: this.route.snapshot.queryParamMap });
  readonly searchTerm = linkedSignal({ source: this.qp, computation: (p) => p.get('q') ?? '' });
  readonly searchMode = linkedSignal({
    source: this.qp,
    computation: (p: ParamMap): 'keyword' | 'semantic' => (p.get('mode') === 'semantic' ? 'semantic' : 'keyword'),
  });
  private readonly semanticHits = signal<AiSearchHit[]>([]);
  private readonly semanticAnswer = signal('');
  private readonly semanticSearching = signal(false);
  private readonly semanticNotice = signal<string | null>(null);
  private readonly semanticNoticeDetail = signal('');
  private readonly semanticFallback = signal(false);
  private readonly semanticRan = signal(false);
  private readonly semanticCounts = signal<Record<string, number> | null>(null);
  private lastSemanticQuery = '';
  private semanticRunSeq = 0;
  /** The list filter is keyword; AI opens the dedicated search surface. */
  readonly aiSearchAvailable = computed(() => {
    const config = this.config.currentConfig();
    const key = this.config.currentKeyStatus();
    return config?.aiEnabled === true && key?.configured === true;
  });
  readonly statuses = linkedSignal({
    source: this.qp,
    computation: (p) => {
      const raw = p.get('status');
      if (raw === null) return [...DEFAULT_ADR_STATUSES];
      return raw.split(',').filter(Boolean) as AdrStatus[];
    },
  });
  /** Project taxonomy; an empty selection means "all labels". */
  readonly availableLabels = computed(() => this.config.currentConfig()?.labels ?? []);
  readonly selectedLabels = linkedSignal({
    source: this.qp,
    computation: (p) => {
      const raw = p.get('labels');
      if (raw === null) return [];
      return raw.split(',').map((label) => label.trim()).filter(Boolean);
    },
  });
  readonly labelCounts = computed<Record<string, number>>(() => {
    const counts: Record<string, number> = {};
    for (const label of this.availableLabels()) {
      counts[label] = 0;
    }
    for (const row of this.searchFilteredRows()) {
      for (const label of row.labels) {
        if (label in counts) {
          counts[label] = (counts[label] ?? 0) + 1;
        }
      }
    }
    return counts;
  });
  readonly sortCol = linkedSignal({ source: this.qp, computation: (p) => this.parseSort(p)[0] });
  readonly sortDir = linkedSignal({ source: this.qp, computation: (p) => this.parseSort(p)[1] });

  private readonly searchModel = signal<string>('');
  readonly searchForm = form(this.searchModel);

  /** True when the ranked semantic result set replaces the corpus list. */
  readonly semanticActive = computed(
    () => this.searchMode() === 'semantic' && this.semanticRan() && !this.semanticFallback(),
  );

  readonly answerHtml = computed(() =>
    this.semanticAnswer() === '' ? '' : renderAnswerMarkdown(this.semanticAnswer()),
  );

  readonly searching = this.semanticSearching.asReadonly();
  readonly notice = this.semanticNotice.asReadonly();
  readonly noticeDetail = this.semanticNoticeDetail.asReadonly();

  private readonly corpusRows = computed<AdrRow[]>(() =>
    (this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : []).map((item) => ({
      id: item.id,
      title: item.title,
      status: item.status,
      date: item.date,
      labels: item.labels ?? [],
    })),
  );

  private readonly semanticRows = computed<AdrRow[]>(() =>
    this.semanticHits().map((hit) => ({
      id: hit.id,
      title: hit.title,
      status: hit.status as AdrStatus,
      date: hit.date,
      labels: hit.labels ?? [],
      rating: hit.rating,
    })),
  );

  private readonly allRows = computed<AdrRow[]>(() =>
    this.semanticActive() ? this.semanticRows() : this.corpusRows(),
  );

  private readonly searchFilteredRows = computed<AdrRow[]>(() => {
    if (this.semanticActive()) {
      return this.allRows();
    }
    const term = this.searchTerm().toLowerCase();
    if (term === '') return this.allRows();
    return this.allRows().filter((row) => [row.title, row.status, row.date, row.labels.join(' ')].join(' ').toLowerCase().includes(term));
  });

  readonly statusCounts = computed<Record<AdrStatus, number>>(() => {
    const counts: Record<AdrStatus, number> = { proposed: 0, accepted: 0, deprecated: 0, superseded: 0, rejected: 0 };
    const remote = this.semanticActive() ? this.semanticCounts() : null;
    if (remote !== null) {
      for (const status of this.allStatuses) counts[status] = remote[status] ?? 0;
      return counts;
    }
    for (const item of this.searchFilteredRows()) counts[item.status] += 1;
    return counts;
  });

  readonly rows = computed<AdrRow[]>(() => {
    const statuses = this.statuses();
    const selected = new Set(this.selectedLabels());
    return this.searchFilteredRows().filter(
      (row) => statuses.includes(row.status) && (selected.size === 0 || row.labels.some((label) => selected.has(label))),
    );
  });

  readonly totalAdrs = computed(() => this.rows().length);
  readonly searchMatchCount = computed(() => this.searchFilteredRows().length);
  readonly activeFilterCount = computed(() => {
    // Count the status facet once, even when every status is deselected: that
    // is still an active filter, and an empty count would look collapsed.
    const statusFacet = this.isDefaultStatuses(this.statuses()) ? 0 : 1;
    return statusFacet + this.selectedLabels().length;
  });
  readonly hasActiveFilters = computed(() => this.activeFilterCount() > 0);
  /**
   * The filter panel starts collapsed unless the initial URL already carries a
   * non-default selection. It never auto-closes while the user interacts with
   * it: collapsing a panel under a click would lose the user's place.
   */
  readonly filtersOpen = signal(this.activeFilterCount() > 0);

  constructor() {
    effect(() => this.pageHeadline.setHeadline(this.listTitle()));
    this.pageHeadline.registerRefresh(() => {
      this.adrService.adrs.reload();
    });

    // AI applies and reverts write files outside this view: refresh the list
    // immediately so the rows reflect the new state.
    effect(() => {
      this.dataRefresh.adrRevision();
      untracked(() => this.adrService.adrs.reload());
    });

    this.dataSource.sortingDataAccessor = (row, column) => {
      switch (column) {
        case 'date':
          return this.clock.parse(row.date);
        case 'title':
          return row.title.toLowerCase();
        default:
          return row.status;
      }
    };
    effect(() => {
      this.dataSource.data = this.rows();
      const sort = this.sort();
      // Semantic results keep the model order; the keyword table stays sortable.
      this.dataSource.sort = !this.semanticActive() && sort ? sort : null;
    });

    effect(() => {
      const term = this.searchTerm();
      if (untracked(this.searchModel) !== term) this.searchModel.set(term);
    });
    effect((onCleanup) => {
      const value = this.searchModel();
      if (this.searchMode() === 'semantic') {
        this.cancelSearchDebounce();
        return;
      }
      if (value === untracked(this.searchTerm)) {
        this.cancelSearchDebounce();
        return;
      }
      this.cancelSearchDebounce();
      this.searchDebounceTimer = globalThis.setTimeout(() => {
        this.searchDebounceTimer = null;
        this.commitSearchTerm(value);
      }, 600); // eslint-disable-line @typescript-eslint/no-magic-numbers -- search debounce
      onCleanup(() => this.cancelSearchDebounce());
    });
    // A deep link from the agent (`open_search_results`) asks for a semantic
    // result set on the main view.
    effect(() => {
      const params = this.qp();
      if (params.get('mode') !== 'semantic' || !this.aiSearchAvailable()) {
        return;
      }
      const q = (params.get('q') ?? '').trim();
      if (q !== '' && q !== this.lastSemanticQuery) {
        untracked(() => {
          this.lastSemanticQuery = q;
          void this.runSemantic(q);
        });
      }
    });
    effect(() => this.title.setTitle(this.pageTitleT()));
  }

  @HostListener('window:keydown', ['$event'])
  focusSearchOnSlash(event: KeyboardEvent): void {
    if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey) return;
    const target = event.target as HTMLElement | null;
    const tag = target?.tagName?.toLowerCase();
    if (tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable) return;
    event.preventDefault();
    globalThis.document?.querySelector<HTMLInputElement>('.search-input')?.focus();
  }

  clearSearch(): void {
    this.cancelSearchDebounce();
    this.searchMode.set('keyword');
    this.resetSemantic();
    this.commitSearchTerm('', { keepFocus: true });
  }

  commitSearch(): void {
    const value = this.searchModel();
    this.cancelSearchDebounce();
    if (value !== this.searchTerm()) this.commitSearchTerm(value, { keepFocus: true });
    else this.searchInput()?.nativeElement.focus({ preventScroll: true });
    if (this.searchMode() === 'semantic' && value.trim() !== '') {
      this.lastSemanticQuery = value.trim();
      void this.runSemantic(value.trim());
    }
  }

  setSearchMode(mode: 'keyword' | 'semantic'): void {
    if (mode === 'semantic' && !this.aiSearchAvailable()) {
      return;
    }
    const term = this.searchModel().trim();
    this.searchMode.set(mode);
    if (mode === 'keyword') {
      this.resetSemantic();
      this.updateQueryParams();
      this.focusSearch();
      return;
    }
    if (term !== this.searchTerm()) {
      this.commitSearchTerm(term, { keepFocus: true });
    } else {
      this.updateQueryParams();
    }
    this.lastSemanticQuery = term;
    if (term !== '') {
      void this.runSemantic(term);
    }
    this.focusSearch();
  }

  private async runSemantic(query: string): Promise<void> {
    const trimmed = query.trim();
    if (!this.aiSearchAvailable() || trimmed === '') {
      return;
    }
    const seq = ++this.semanticRunSeq;
    this.semanticSearching.set(true);
    this.semanticNotice.set(null);
    this.semanticNoticeDetail.set('');
    try {
      const result = await this.aiSearch.search(trimmed, this.statuses());
      if (seq !== this.semanticRunSeq) {
        return;
      }
      this.semanticHits.set(result.hits);
      this.semanticAnswer.set(result.answer ?? '');
      this.semanticCounts.set(result.statusCounts ?? null);
      this.semanticFallback.set(result.fallback === true);
      this.semanticRan.set(true);
      if (result.fallback === true) {
        this.semanticNotice.set('search.aiUnavailable');
        this.semanticNoticeDetail.set(result.fallbackReason ?? '');
      } else if (result.fallbackKind === 'embeddings') {
        this.semanticNotice.set('search.aiEmbeddingFallback');
        this.semanticNoticeDetail.set(result.fallbackReason ?? '');
      } else {
        this.semanticNotice.set(null);
        this.semanticNoticeDetail.set('');
      }
    } catch (err) {
      if (seq !== this.semanticRunSeq) {
        return;
      }
      this.semanticHits.set([]);
      this.semanticAnswer.set('');
      this.semanticCounts.set(null);
      this.semanticFallback.set(true);
      this.semanticRan.set(true);
      this.semanticNotice.set('search.aiUnavailable');
      this.semanticNoticeDetail.set(apiErrorDetail(err));
    } finally {
      if (seq === this.semanticRunSeq) {
        this.semanticSearching.set(false);
        this.focusSearch();
      }
    }
  }

  dismissNotice(): void {
    this.semanticNotice.set(null);
    this.semanticNoticeDetail.set('');
  }

  labelTooltip(row: AdrRow): string {
    return row.labels.length ? row.labels.join(', ') : '';
  }

  matchKey(rating: SearchMatchRating): string {
    switch (rating) {
      case 'high':
        return 'search.match.strong';
      case 'medium':
        return 'search.match.possible';
      case 'low':
        return 'search.match.weak';
      default:
        return 'search.match.possible';
    }
  }

  private resetSemantic(): void {
    this.semanticHits.set([]);
    this.semanticAnswer.set('');
    this.semanticCounts.set(null);
    this.semanticFallback.set(false);
    this.semanticRan.set(false);
    this.semanticNotice.set(null);
    this.semanticNoticeDetail.set('');
    this.semanticRunSeq++;
    this.lastSemanticQuery = '';
  }

  private rerunSemanticForStatusChange(): void {
    if (this.searchMode() !== 'semantic' || !this.semanticRan()) {
      return;
    }
    const query = (this.lastSemanticQuery || this.searchTerm()).trim();
    if (query !== '') {
      void this.runSemantic(query);
    }
  }

  private focusSearch(): void {
    const focus = (): void => this.searchInput()?.nativeElement.focus({ preventScroll: true });
    queueMicrotask(focus);
    globalThis.setTimeout(focus, 0);
  }

  private commitSearchTerm(term: string, options?: { keepFocus?: boolean }): void {
    const input = this.searchInput()?.nativeElement;
    const hadFocus = options?.keepFocus === true || !!(input && globalThis.document?.activeElement === input);
    this.setSearchTerm(term);
    if (hadFocus) {
      this.focusSearch();
    }
  }

  private cancelSearchDebounce(): void {
    if (this.searchDebounceTimer !== null) {
      globalThis.clearTimeout(this.searchDebounceTimer);
      this.searchDebounceTimer = null;
    }
  }

  clearFilters(): void {
    this.statuses.set([...DEFAULT_ADR_STATUSES]);
    this.selectedLabels.set([]);
    this.updateQueryParams();
    this.rerunSemanticForStatusChange();
  }

  selectAllStatuses(): void {
    if (this.isDefaultStatuses(this.statuses())) {
      return;
    }
    this.statuses.set([...DEFAULT_ADR_STATUSES]);
    this.updateQueryParams();
    this.rerunSemanticForStatusChange();
  }

  toggleLabel(label: string): void {
    const current = this.selectedLabels();
    this.selectedLabels.set(current.includes(label) ? current.filter((value) => value !== label) : [...current, label]);
    this.updateQueryParams();
  }

  clearLabelFilter(): void {
    if (this.selectedLabels().length === 0) {
      return;
    }
    this.selectedLabels.set([]);
    this.updateQueryParams();
  }

  private isSortCol(value: string | undefined): value is SortCol {
    return value === 'title' || value === 'status' || value === 'date';
  }

  private parseSort(p: ParamMap): [SortCol, SortDir] {
    const sortParam = p.get('sort');
    if (sortParam) {
      const [col, dir] = sortParam.split(',');
      if (this.isSortCol(col) && (dir === 'asc' || dir === 'desc')) return [col, dir];
    }
    return ['date', 'desc'];
  }

  retry(): void {
    this.adrService.adrs.reload();
  }

  setSearchTerm(term: string): void {
    this.searchTerm.set(term);
    this.updateQueryParams();
  }

  toggleStatus(status: AdrStatus): void {
    const current = this.statuses();
    this.statuses.set(current.includes(status) ? current.filter((s) => s !== status) : [...current, status]);
    this.updateQueryParams();
    this.rerunSemanticForStatusChange();
  }

  onSortChange(event: Sort): void {
    if (event.direction !== 'asc' && event.direction !== 'desc') return;
    this.sortCol.set(event.active as SortCol);
    this.sortDir.set(event.direction);
    this.updateQueryParams();
  }

  private updateQueryParams(): void {
    const queryParams: Record<string, string | null> = {
      q: this.searchTerm() === '' ? null : this.searchTerm(),
      status: this.isDefaultStatuses(this.statuses()) ? null : this.statuses().join(','),
      labels: this.selectedLabels().length === 0 ? null : this.selectedLabels().join(','),
      sort: this.sortCol() === 'date' && this.sortDir() === 'desc' ? null : this.sortCol() + ',' + this.sortDir(),
      mode: this.searchMode() === 'semantic' ? 'semantic' : null,
    };
    const input = this.searchInput()?.nativeElement;
    const hadFocus = !!(input && globalThis.document?.activeElement === input);
    void Promise.resolve(
      this.router.navigate([], { relativeTo: this.route, queryParams, queryParamsHandling: 'merge' }),
    ).then(() => {
      if (hadFocus) {
        this.searchInput()?.nativeElement.focus({ preventScroll: true });
      }
    });
  }

  isDefaultStatuses(statuses: AdrStatus[]): boolean {
    return isDefaultStatusSelection(statuses);
  }
}

/** Extracts the server's safe error detail from an Angular HTTP failure. */
function apiErrorDetail(err: unknown): string {
  const candidate = err as {
    error?: { detail?: unknown; message?: unknown };
    message?: unknown;
  };
  const detail = candidate?.error?.detail;
  if (typeof detail === 'string' && detail.trim() !== '') {
    return detail;
  }
  const message = candidate?.error?.message ?? candidate?.message;
  return typeof message === 'string' ? message : '';
}
