import {
  Component,
  computed,
  DestroyRef,
  effect,
  HostListener,
  inject,
  input,
  signal,
  untracked,
  viewChild,
  ElementRef,
  type OnInit,
} from '@angular/core';
import { form, FormField } from '@angular/forms/signals';
import { Router } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { translateSignal } from '@jsverse/transloco';
import { PageHeadlineService } from '../../../core/page-headline.service';
import { ListReturnService } from '../../../core/list-return.service';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule, type MatSelect } from '@angular/material/select';
import { MatDatepickerModule } from '@angular/material/datepicker';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatIconModule } from '@angular/material/icon';
import { MatSidenavModule, type MatSidenav } from '@angular/material/sidenav';
import { MatSnackBar, MatSnackBarModule } from '@angular/material/snack-bar';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatDialog, MatDialogModule, MAT_DIALOG_DATA } from '@angular/material/dialog';
import { MAT_DATE_FORMATS, type MatDateFormats } from '@angular/material/core';
import { firstValueFrom } from 'rxjs';
import { TranslocoPipe } from '@jsverse/transloco';
import { AdrService, type AdrDetailResource } from '../../../core/adr.service';
import { AttachmentService } from '../../../core/attachment.service';
import { DataRefreshService } from '../../../core/data-refresh.service';
import { ConfigService } from '../../../core/config.service';
import { LintService } from '../../../core/lint.service';
import { AdrTemplateService } from '../../../core/adr-template.service';
import { CLOCK } from '../../../core/clock.token';
import { joinAdrDocument, splitAdrDocument, templateDocumentBody } from '../../../core/adr-document';
import { adrEditPath, adrIdSlug, adrReadPath, parseAdrId } from '../../../core/adr-route';
import { adrReference, parseAdrReference } from '../../../core/adr-reference';
import { statusStyle } from '../../../shared/adr-status';
import { summarizeRoles } from '../../../shared/role-summary';
import { UiPreferencesService, type EditorModePreference } from '../../../core/ui-preferences.service';
import { ChatStateService } from '../../chat/chat-state.service';
import { EditorStateService } from '../../../core/editor-state.service';
import { installBeforeUnloadPrompt } from '../../../core/before-unload';
import { AdrSchemaRejectedError, AdrValidationRejectedError, PreconditionFailedError } from '../../../core/errors';
import type { AdrLinkOption } from '../adr-link-option.model';
import type { CanDeactivateComponent, UnsavedChangesDialogResult } from '../../../core/has-unsaved-changes.guard';
import { UnsavedChangesDialogComponent } from '../../../core/unsaved-changes-dialog.component';
import { MarkdownComponent } from '../../../shared/markdown/markdown.component';
import { LintFindingsComponent } from '../../../shared/lint-findings/lint-findings.component';
import { AttachmentsPanelComponent } from '../attachments-panel/attachments-panel.component';
import type { AdrDetail, AdrListItem, AdrRole, AdrRoleMember, AdrStatus, Finding, RoleMember } from '../../../core/model/adr.model';
import { ADR_ROLES } from '../../../core/model/adr.model';
import type { ProjectConfigTemplate } from '../../../core/model/config.model';

export const ISO_DATE_FORMATS: MatDateFormats = {
  parse: {
    dateInput: 'YYYY-MM-DD',
  },
  display: {
    dateInput: 'YYYY-MM-DD',
    monthYearLabel: 'MMM YYYY',
    dateA11yLabel: 'LL',
    monthYearA11yLabel: 'MMMM YYYY',
  },
};

const VALIDATE_DEBOUNCE_MS = 3000;
const LABEL_SUGGEST_DEBOUNCE_MS = 1500;
const MIN_LABEL_SUGGEST_BODY_CHARS = 20;
/** Let the drawer open and its findings render before moving focus. */
const META_FOCUS_DELAY_MS = 150;

export type ConflictDialogResult = 'cancel' | 'reload' | 'overwrite';
export type TemplateChangeDialogResult = 'change' | 'stay';

/** The word a user must type to confirm an irreversible overwrite. */
export const CONFLICT_OVERWRITE_TOKEN = 'OVERWRITE';

@Component({
  selector: 'df-conflict-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, MatFormFieldModule, MatInputModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'adr.form.conflictTitle' | transloco }}</h2>
    <mat-dialog-content>
      <p>{{ 'adr.form.conflictMessage' | transloco }}</p>
      <p class="conflict-version" data-testid="conflict-version">
        {{ 'adr.form.conflictDiscardedVersion' | transloco: { version: data.version } }}
      </p>
      <mat-form-field appearance="outline">
        <mat-label>{{ 'adr.form.conflictOverwriteLabel' | transloco }}</mat-label>
        <input matInput [value]="typed()" (input)="typed.set($any($event.target).value)" data-testid="conflict-overwrite-input" />
      </mat-form-field>
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button [mat-dialog-close]="'cancel'">{{ 'adr.form.conflictCancel' | transloco }}</button>
      <button mat-stroked-button [mat-dialog-close]="'reload'">{{ 'adr.form.conflictReload' | transloco }}</button>
      <button
        mat-flat-button
        color="warn"
        [disabled]="typed() !== token"
        [mat-dialog-close]="'overwrite'"
        data-testid="conflict-overwrite"
      >
        {{ 'adr.form.conflictOverwrite' | transloco }}
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    .conflict-version { font-weight: 600; }
  `,
})
export class ConflictDialogComponent {
  readonly data = inject<{ version: string }>(MAT_DIALOG_DATA);
  readonly token = CONFLICT_OVERWRITE_TOKEN;
  readonly typed = signal('');
}

@Component({
  selector: 'df-template-change-dialog',
  standalone: true,
  imports: [MatButtonModule, MatDialogModule, TranslocoPipe],
  template: `
    <h2 mat-dialog-title>{{ 'adr.form.templateChangeTitle' | transloco }}</h2>
    <mat-dialog-content>{{ 'adr.form.templateChangeMessage' | transloco }}</mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button [mat-dialog-close]="'stay'">{{ 'adr.form.templateChangeStay' | transloco }}</button>
      <button mat-flat-button color="primary" [mat-dialog-close]="'change'">
        {{ 'adr.form.templateChangeConfirm' | transloco }}
      </button>
    </mat-dialog-actions>
  `,
})
export class TemplateChangeDialogComponent {}

/** Fallback year for the ADR date when the stored value cannot be parsed. */
const FALLBACK_ADR_YEAR = 2000;

/** Formats a month/day number as two digits with a leading zero, e.g. 07. */
function padTwo(value: number): string {
  const PAD_WIDTH = 2;
  return String(value).padStart(PAD_WIDTH, '0');
}

function dateToString(date: Date): string {
  const year = date.getFullYear();
  const month = padTwo(date.getMonth() + 1);
  const day = padTwo(date.getDate());
  return `${year}-${month}-${day}`;
}

function stringToDate(value: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) {
    return null;
  }
  const [, year, month, day] = match;
  return new Date(Number(year), Number(month) - 1, Number(day));
}

function membersForRole(roles: readonly AdrRoleMember[], role: AdrRole): RoleMember[] {
  return roles
    .filter(member => member.role === role)
    .map(({ name, email, stance }) =>
      role === 'decision-makers' && stance ? { name, email, stance: stance as RoleMember['stance'] } : { name, email },
    );
}

function flattenRoles(detail: AdrDetail): AdrRoleMember[] {
  return ADR_ROLES.flatMap(role =>
    (detail[role] ?? []).map(member => ({ role, name: member.name, email: member.email, stance: member.stance ?? '' })),
  );
}

interface AdrFormModel {
  status: AdrStatus;
  date: Date | null;
  supersededBy: string;
  notes: string;
  labels: string[];
  body: string;
  roles: AdrRoleMember[];
}

@Component({
  selector: 'df-adr-form',
  standalone: true,
  imports: [
    FormField,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatDatepickerModule,
    MatAutocompleteModule,
    MatIconModule,
    MatSidenavModule,
    MatSnackBarModule,
    MatTooltipModule,
    MatDialogModule,
    TranslocoPipe,
    MarkdownComponent,
    LintFindingsComponent,
    AttachmentsPanelComponent,
  ],
  providers: [{ provide: MAT_DATE_FORMATS, useValue: ISO_DATE_FORMATS }],
  templateUrl: './adr-form.component.html',
  styles: [
    `
      :host { display: block; height: 100%; min-height: 0; }
      .editor-shell-form { display: block; height: 100%; min-height: 0; }
      .editor-shell-form.is-refreshing { opacity: 0.7; }
      .editor-shell { height: 100%; min-height: 0; background: transparent; }
      .editor-shell ::ng-deep .mat-drawer-container { background: transparent; }
      .editor-page {
        display: flex;
        flex-direction: column;
        height: 100%;
        min-height: 0;
        gap: var(--df-space-2);
        padding: var(--df-space-3) var(--df-space-6) var(--df-space-6);
        max-width: var(--df-content-max);
        margin: 0 auto;
      }
      .schema-rejection {
        margin-bottom: 8px;
        padding: 8px 12px;
        border: 1px solid color-mix(in srgb, var(--mat-sys-error) 35%, transparent);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-error-container);
        color: var(--mat-sys-on-error-container);
        font-size: 13px;
      }
      .validation-summary {
        display: flex;
        align-items: center;
        gap: var(--df-space-2);
        flex-wrap: wrap;
        margin-bottom: 8px;
        padding: 6px 12px;
        border: 1px solid color-mix(in srgb, var(--mat-sys-error) 35%, transparent);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-error-container);
        color: var(--mat-sys-on-error-container);
        font: var(--mat-sys-body-small);
      }
      .validation-summary mat-icon { font-size: 18px; width: 18px; height: 18px; }
      .details-button.has-errors { border-color: var(--mat-sys-error); color: var(--mat-sys-error); }
      .details-error-count {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 18px;
        height: 18px;
        padding: 0 5px;
        border-radius: 999px;
        background: var(--mat-sys-error);
        color: var(--mat-sys-on-error);
        font: var(--mat-sys-label-small);
      }
      .filename-banner {
        display: flex;
        align-items: center;
        gap: var(--df-space-2);
        margin-bottom: 8px;
        padding: 6px 12px;
        border: 1px solid color-mix(in srgb, var(--mat-sys-tertiary) 35%, transparent);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-tertiary-container);
        color: var(--mat-sys-on-tertiary-container);
        font-size: 13px;
      }
      .refresh-banner {
        margin: 0 var(--df-space-6);
        padding: 6px 12px;
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-surface-container-high);
        color: var(--mat-sys-on-surface-variant);
        font-size: 13px;
      }
      .agent-writing-banner {
        margin: 0 var(--df-space-6);
        padding: 6px 12px;
        border: 1px solid color-mix(in srgb, var(--mat-sys-tertiary) 35%, transparent);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-tertiary-container);
        color: var(--mat-sys-on-tertiary-container);
        font-size: 13px;
      }
      .editor-toolbar {
        display: flex;
        align-items: center;
        gap: var(--df-space-2);
        flex-wrap: wrap;
        align-content: flex-start;
        flex: 0 0 auto;
        min-height: 48px;
      }
      .toolbar-actions {
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: var(--df-space-2);
        margin-left: auto;
      }
      .spacer { flex: 1 1 auto; }
      .summary-chip {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 2px 10px;
        border-radius: 999px;
        background: var(--mat-sys-surface-container-high);
        color: var(--mat-sys-on-surface-variant);
        font: var(--mat-sys-label-medium);
        white-space: nowrap;
      }
      .summary-chip mat-icon { font-size: 16px; width: 16px; height: 16px; }
      .status-pill {
        color: var(--df-pill-fg, var(--mat-sys-on-surface));
        background: var(--df-pill-bg, var(--mat-sys-surface-container-high));
      }
      .template-field { width: 220px; max-width: 100%; }
      .surface-toggle {
        display: inline-flex;
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: 999px;
        overflow: hidden;
      }
      .surface-toggle button {
        border: 0;
        background: transparent;
        color: var(--mat-sys-on-surface-variant);
        font: var(--mat-sys-label-large);
        padding: 6px 12px;
        cursor: pointer;
      }
      .surface-toggle button + button { border-left: 1px solid var(--mat-sys-outline-variant); }
      .surface-toggle button:hover { background: color-mix(in srgb, var(--mat-sys-on-surface) 6%, transparent); }
      .surface-toggle button.selected { background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); }
      .editor-body { flex: 1 1 auto; min-height: 320px; display: flex; flex-direction: column; }
      .editor-body df-markdown { flex: 1 1 auto; min-height: 0; }
      .meta-sheet { width: min(460px, 94vw); }
      .meta-sheet ::ng-deep .mat-drawer-inner-container { display: flex; flex-direction: column; }
      .meta-sheet-head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--df-space-2);
        padding: var(--df-space-3) var(--df-space-4);
        border-bottom: 1px solid var(--mat-sys-outline-variant);
      }
      .meta-sheet-head h2 { margin: 0; font: var(--mat-sys-title-medium); }
      .meta-sheet-body {
        flex: 1 1 auto;
        overflow: auto;
        padding: var(--df-space-4);
        display: flex;
        flex-direction: column;
        gap: var(--df-space-3);
      }
      .meta-sheet-actions {
        display: flex;
        justify-content: flex-end;
        padding: var(--df-space-3) var(--df-space-4);
        border-top: 1px solid var(--mat-sys-outline-variant);
      }
      .meta-sheet h3 { margin: 0; font: var(--mat-sys-title-small); }
      .field-row { display: flex; gap: var(--df-space-3); flex-wrap: wrap; }
      .label-suggest-row { display: flex; align-items: center; gap: var(--df-space-2); flex-wrap: wrap; margin-bottom: var(--df-space-3); }
      .label-suggestion { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; font: var(--mat-sys-label-medium); }
      .suggest-add { color: var(--df-diff-add-fg); }
      .suggest-remove { color: var(--df-diff-del-fg); }
      .suggest-none { color: var(--mat-sys-on-surface-variant); }
      .label-suggestion-notice { color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-body-small); }
      .field-block { display: flex; flex-direction: column; gap: 2px; flex: 1 1 160px; min-width: 0; }
      .field-block .mat-mdc-form-field { width: 100%; }
      .field-block.full-width { flex-basis: 100%; }
      .full-width { width: 100%; }
      .role-card { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--mat-sys-outline-variant); }
      .role-info { display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; min-width: 0; }
      .role-email { font-weight: 500; color: var(--mat-sys-primary); text-decoration: none; }
      .role-email:hover { text-decoration: underline; }
      .role-pill { font-size: 13px; padding: 2px 10px; border-radius: 999px; white-space: nowrap; color: var(--df-pill-fg, var(--mat-sys-on-surface-variant)); background: var(--df-pill-bg, var(--mat-sys-surface-container-high)); }
      .role-card-actions { display: flex; gap: 4px; }
      .role-editor { display: flex; flex-direction: column; gap: 12px; padding: 16px; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); margin-bottom: 12px; }
      .role-editor .field-block { flex: 1 1 140px; }
      .role-editor-actions { display: flex; gap: 8px; justify-content: flex-end; }
      .role-actions { margin: 4px 0 0; }
      .error-state { text-align: center; padding: 48px; color: var(--mat-sys-error); }
      @media (max-width: 900px) {
        .editor-page { padding: var(--df-space-4); }
        .refresh-banner { margin: 0 var(--df-space-4); }
        .surface-toggle button { padding: 6px 8px; }
        .template-field { width: 100%; }
        .toolbar-actions { width: 100%; margin-left: 0; }
      }
    `,
  ],
})
export class AdrFormComponent implements OnInit, CanDeactivateComponent {
  readonly idSlug = input<string>();
  private readonly createdAdrId = signal<string | null>(null);
  private readonly createdResource = signal<AdrDetailResource | null>(null);

  readonly mode = computed<'create' | 'edit'>(() => (this.idSlug() || this.createdAdrId() ? 'edit' : 'create'));

  readonly uuid = computed<string>(() => {
    const created = this.createdAdrId();
    if (created) {
      return created;
    }
    if (this.mode() === 'create') {
      return '';
    }
    return parseAdrId(this.idSlug() ?? '');
  });

  private readonly router = inject(Router);
  private readonly adrService = inject(AdrService);
  private readonly dataRefresh = inject(DataRefreshService);
  private readonly configService = inject(ConfigService);
  private readonly templateService = inject(AdrTemplateService);
  private readonly clock = inject(CLOCK);
  private readonly snackBar = inject(MatSnackBar);
  private readonly dialog = inject(MatDialog);
  private readonly pageTitle = inject(Title);
  private readonly pageHeadline = inject(PageHeadlineService);
  private readonly listReturn = inject(ListReturnService);
  private readonly prefs = inject(UiPreferencesService);
  readonly chat = inject(ChatStateService);
  private readonly editorState = inject(EditorStateService);
  private readonly lintService = inject(LintService);
  private readonly attachments = inject(AttachmentService);
  private readonly tAttachmentUploadFailed = translateSignal('adr.form.attachmentUploadFailed');
  private readonly templateSelect = viewChild<MatSelect>('templateSelect');
  private readonly metaDrawer = viewChild<MatSidenav>('metaDrawer');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  private readonly tUpdateFailed = translateSignal('adr.form.updateFailed');
  private readonly tCreateFailed = translateSignal('adr.form.createFailed');
  private readonly tPageTitleCreate = translateSignal('adr.form.pageTitleCreate');
  private readonly tFormTitleCreate = translateSignal('adr.form.titleCreate');
  private readonly tValidationBlocked = translateSignal('adr.form.validationBlocked');
  private readonly tValidationRejected = translateSignal('adr.form.validationRejected');
  private readonly tSchemaRejected = translateSignal('adr.form.schemaRejected');

  private readonly adrRes = this.adrService.getAdrResource(this.uuid);

  readonly detail = computed<AdrDetail | undefined>(() => {
    const loaded = this.adrRes.hasValue() ? this.adrRes.value() : undefined;
    if (loaded?.detail.id === this.uuid()) {
      return loaded.detail;
    }
    return this.createdResource()?.detail ?? loaded?.detail;
  });
  readonly etag = computed<string>(() => {
    const loaded = this.adrRes.hasValue() ? this.adrRes.value() : undefined;
    if (loaded?.detail.id === this.uuid()) {
      return loaded.etag;
    }
    return this.createdResource()?.etag ?? loaded?.etag ?? '';
  });
  readonly errorCode = computed<string | null>(() => {
    const err = this.adrRes.error();
    if (err === null || err === undefined) {
      return null;
    }
    return err instanceof Error ? err.message : String(err);
  });

  private readonly createdId = crypto.randomUUID();
  private prefilledForId: string | null = null;
  private forcePrefill = false;
  /** Serialized form at the start of a clean reload; null for forced reloads. */
  private reloadBaseline: string | null = null;
  private targetUuid: string | null = null;
  private initialSnapshot = '';
  private readonly snapshotReady = signal(false);
  /** Bumped after every snapshot so the dirty-publishing effect re-runs. */
  private readonly snapshotRevision = signal(0);
  private discarding = false;
  /** Set while the form rewrites its own URL to the canonical slug form. */
  private canonicalizing = false;
  private templateSelectionInitialized = false;
  private seededTemplateName: string | null = null;
  private forceTemplateReseed = false;

  readonly templates = computed<ProjectConfigTemplate[]>(
    () => this.configService.currentConfig()?.templates ?? [],
  );
  readonly showTemplatePicker = computed(
    () => this.mode() === 'create' && this.templates().length > 1,
  );
  readonly selectedTemplateName = signal<string | null>(null);

  readonly availableLabels = computed(() => this.configService.currentConfig()?.labels ?? []);
  readonly aiAvailable = computed(() => {
    const config = this.configService.currentConfig();
    const key = this.configService.currentKeyStatus();
    return config?.aiEnabled === true && key?.configured === true;
  });
  readonly extraLabels = computed(() => {
    const available = this.availableLabels();
    return (this.model().labels ?? []).filter(label => !available.includes(label));
  });
  readonly labelSuggestion = signal<{ suggested: string[]; added: string[]; removed: string[] } | null>(null);
  readonly labelSuggestionLoading = signal(false);
  /** User-facing reason a suggestion produced nothing; never silent. */
  readonly labelSuggestionNotice = signal<string | null>(null);
  private labelSuggestionTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly suggestionKey = computed(() => {
    const m = this.model();
    const { title, body } = splitAdrDocument(m.body);
    if (!title.trim() || body.trim().length < MIN_LABEL_SUGGEST_BODY_CHARS) {
      return '';
    }
    return `${title}\u0000${m.status}\u0000${body}`;
  });

  /** ETag the form was loaded with; only a save advances it, so an external
   *  reload cannot turn a dirty save into a silent overwrite. */
  private readonly baseEtag = signal('');

  readonly model = signal<AdrFormModel>({
    status: 'proposed',
    date: null,
    supersededBy: '',
    notes: '',
    labels: [],
    body: '',
    roles: [],
  });

  readonly form = form<AdrFormModel>(this.model);

  readonly editingIndex = signal<number | null>(null);
  private readonly editSnapshots = new Map<number, AdrRoleMember>();

  readonly statuses: AdrStatus[] = ['proposed', 'accepted', 'deprecated', 'superseded', 'rejected'];
  readonly roles = ADR_ROLES;
  readonly stances = ['agree', 'disagree', 'neutral'] as const;
  readonly statusStyle = statusStyle;

  /** Writing surface preference shared by every ADR (per user, per browser). */
  readonly surface = this.prefs.editorMode;
  readonly metaDate = computed(() => {
    const date = this.model().date;
    return date ? dateToString(date) : '';
  });
  readonly roleSummary = computed(() => summarizeRoles(this.model().roles));

  setSurface(surface: EditorModePreference): void {
    this.prefs.setEditorMode(surface);
  }

  openDetails(): void {
    void this.metaDrawer()?.open();
  }

  /**
   * Escape closes the metadata drawer. Material's drawer only handles the key
   * while it holds focus, but opening from the toolbar leaves focus on the
   * trigger, so handle it at the document level. Dialogs keep their own Escape
   * handling.
   */
  @HostListener('document:keydown.escape')
  closeDetailsOnEscape(): void {
    if (this.dialog.openDialogs.length > 0) {
      return;
    }
    const drawer = this.metaDrawer();
    if (drawer?.opened) {
      void drawer.close();
    }
  }

  readonly supersededOptions = computed<AdrListItem[]>(() =>
    this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : []);

  readonly supersededTerm = signal<string>('');

  readonly filteredSuperseded = computed(() => {
    const q = this.supersededTerm().toLowerCase();
    const options = this.supersededOptions();
    if (!q) {
      return options;
    }
    return options.filter(adr => adr.title.toLowerCase().includes(q) || adr.id.includes(q));
  });

  readonly isSuperseded = computed(() => this.form.status().value() === 'superseded');

  /** True while an existing ADR is (re)loading; the form is read-only then. */
  readonly isRefreshing = computed(
    () => this.mode() === 'edit' && this.createdResource() === null && this.adrRes.isLoading(),
  );

  /** True while validation/save is in flight; editing is inert until it settles. */
  readonly isSaving = signal(false);

  /** Unsaved changes, exposed on the form for tests and the chat guard. */
  readonly isDirty = computed(() => {
    this.snapshotRevision();
    return this.snapshotReady() && this.serializeForm() !== this.initialSnapshot;
  });

  /** The latest selectable ADR date is today (the backend rejects future dates). */
  readonly maxDate = (): Date => {
    const now = this.clock.now();
    return new Date(now.getFullYear(), now.getMonth(), now.getDate());
  };

  readonly adrLinks = computed<AdrLinkOption[]>(() => {
    const adrs = this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : [];
    return adrs
      .filter(adr => adr.id !== this.uuid())
      .map(adr => ({
        id: adr.id,
        title: adr.title,
        linkPath: adrReference(adr.id, adr.title),
      }));
  });

  readonly findings = signal<Finding[]>([]);
  /** Fields rendered inside the metadata drawer rather than the main form. */
  private static readonly META_FIELDS = new Set([
    'status',
    'date',
    'supersededBy',
    'notes',
    'labels',
    'decision-makers',
    'consulted',
    'informed',
  ]);
  readonly blockingErrorCount = computed(
    () => this.findings().filter(finding => finding.severity === 'error' && finding.field !== 'filename').length,
  );
  readonly metaErrorCount = computed(
    () =>
      this.findings().filter(
        finding => finding.severity === 'error' && AdrFormComponent.META_FIELDS.has(finding.field ?? ''),
      ).length,
  );
  /** Field-level detail when the draft does not satisfy the API schema (422). */
  readonly schemaRejection = signal<string | null>(null);
  readonly findingsByField = computed(() => {
    const map = new Map<string, Finding[]>();
    for (const finding of this.findings()) {
      if (finding.field === 'filename') {
        continue;
      }
      const key = finding.field || 'body';
      map.set(key, [...(map.get(key) ?? []), finding]);
    }
    return map;
  });

  /** File-level rename findings rendered in a banner, never in a field slot. */
  readonly persistedFilenameFindings = computed(() => {
    if (this.mode() !== 'edit') {
      return [];
    }
    const id = this.uuid();
    const file = this.lintService.files().find(candidate => candidate.adrUuid === id);
    return (file?.findings ?? []).filter(finding => finding.field === 'filename');
  });

  /** True while the draft title differs from the persisted title. */
  readonly draftTitleChanged = computed(() => {
    const detail = this.detail();
    if (!detail) {
      return false;
    }
    return splitAdrDocument(this.form.body().value()).title.trim() !== detail.title;
  });

  private readonly hasDraftFilenameFinding = computed(() =>
    this.findings().some(finding => finding.field === 'filename'),
  );

  /**
   * Before a save the fixer would act on the persisted corpus, so the banner
   * can only explain that the rename happens afterwards. The actionable Fix
   * control is reserved for a clean form whose stored filename is stale.
   */
  readonly showFilenameNotice = computed(() =>
    this.hasDraftFilenameFinding() ||
    (!this.form().dirty() && this.persistedFilenameFindings().length > 0),
  );

  readonly filenameNoticeActionable = computed(() =>
    !this.draftTitleChanged() && this.persistedFilenameFindings().length > 0,
  );

  /** Fields that have a rendered <df-lint-findings> outlet in the template. */
  private static readonly RENDERED_FIELDS = ['title', 'status', 'date', 'supersededBy', 'notes', 'decision-makers', 'consulted', 'informed', 'body'];

  /** Findings whose field has no rendered outlet (e.g. id) so they are not swallowed. */
  readonly unmappedFindings = computed(() => {
    const rendered = new Set(AdrFormComponent.RENDERED_FIELDS);
    return this.findings().filter(
      finding => finding.field !== 'filename' && !rendered.has(finding.field),
    );
  });
  private readonly validateToken = signal(0);

  constructor() {
    // AI applies and reverts write the open ADR behind this editor's back;
    // reload it (never clobber unsaved edits).
    effect(() => {
      const revision = this.dataRefresh.adrRevision();
      if (revision === 0 || this.mode() !== 'edit') {
        return;
      }
      if (!this.dataRefresh.changedAdrIds().has(this.uuid())) {
        return;
      }
      const clean = untracked(() => this.canDeactivate());
      if (clean) {
        this.reloadDetail();
      }
    });

    // The watcher reports external writes. A clean editor reloads silently; a
    // dirty one keeps its input and shows the change banner instead.
    effect(() => {
      const revision = this.dataRefresh.corpusRevision();
      if (revision === 0 || this.mode() !== 'edit') {
        return;
      }
      const clean = untracked(() => this.canDeactivate());
      if (clean) {
        this.reloadDetail();
        this.externalChange.set(false);
        return;
      }
      this.externalChange.set(true);
    });

    // The router reuses this component when only the ADR changes
    // (/adrs/a/edit -> /adrs/b/edit). Reset the prefill bookkeeping so the new
    // detail is applied.
    effect(() => {
      const uuid = this.uuid();
      if (this.targetUuid === uuid) {
        return;
      }
      this.targetUuid = uuid;
      this.prefilledForId = null;
      this.forcePrefill = false;
      this.reloadBaseline = null;
      this.snapshotReady.set(false);
    });

    // Once the resource catches up with the locally created ADR, its loaded
    // value becomes authoritative and the temporary fallback can go.
    effect(() => {
      const created = this.createdResource();
      if (!created) {
        return;
      }
      const loaded = this.adrRes.hasValue() ? this.adrRes.value() : undefined;
      if (loaded?.detail.id === created.detail.id) {
        untracked(() => this.createdResource.set(null));
      }
    });

    // The configured template list arrives asynchronously. Once it is
    // available, select the first entry: it is the implicit default.
    effect(() => {
      if (this.mode() !== 'create' || this.templateSelectionInitialized) {
        return;
      }
      const templates = this.templates();
      if (templates.length === 0) {
        return;
      }
      this.templateSelectionInitialized = true;
      const first = templates[0];
      if (first) {
        this.applyTemplate(first.name, false);
      }
    });

    // The template content is loaded asynchronously. Seed the create form when
    // the selected template arrives, but never overwrite content the author
    // already typed unless they explicitly confirmed a template change.
    effect(() => {
      if (this.mode() !== 'create') {
        return;
      }
      const selected = this.selectedTemplateName();
      const loaded = this.templateService.template.hasValue() ? this.templateService.template.value() : undefined;
      if (!selected || loaded?.template.name !== selected) {
        return;
      }
      if (this.seededTemplateName === loaded.template.name && !this.forceTemplateReseed) {
        return;
      }
      const clean = !this.snapshotReady() || this.serializeForm() === this.initialSnapshot;
      if (!this.forceTemplateReseed && !clean) {
        this.seededTemplateName = loaded.template.name;
        return;
      }
      this.seededTemplateName = loaded.template.name;
      this.forceTemplateReseed = false;
      this.form.body().value.set(joinAdrDocument('', templateDocumentBody(loaded.template.content)));
      this.takeSnapshot();
    });

    effect(() => {
      const detail = this.detail();
      if (!detail) {
        return;
      }
      // While the new ADR loads, the resource keeps returning the previous
      // value; never prefill from an ADR that is not the routed target.
      if (this.mode() === 'edit' && detail.id !== this.uuid()) {
        return;
      }
      if (!this.forcePrefill && this.prefilledForId === detail.id) {
        return;
      }
      const force = this.forcePrefill;
      this.forcePrefill = false;
      const baseline = this.reloadBaseline;
      this.reloadBaseline = null;
      if (force && baseline !== null && untracked(() => this.serializeForm()) !== baseline) {
        // The form stayed clean when the reload started, but the user edited
        // it while the request was in flight. Keep the edits and let the
        // external-change banner offer the reload instead of clobbering them.
        this.externalChange.set(true);
        return;
      }
      this.prefilledForId = detail.id;
      this.prefillForm(detail);
      this.ensureSlugInUrl(detail);
    });

    effect(() => {
      const detail = this.detail();
      if (this.mode() === 'edit' && detail) {
        this.pageHeadline.setHeadline(detail.title);
        this.pageTitle.setTitle(`${detail.title} — DecisionForge`);
      } else if (this.mode() === 'create') {
        this.pageHeadline.setHeadline(this.tFormTitleCreate());
        this.pageTitle.setTitle(this.tPageTitleCreate());
      }
    });

    effect(() => {
      if (this.mode() === 'edit') {
        this.pageHeadline.registerRefresh(() => {
          void this.refresh();
        });
      } else {
        this.pageHeadline.registerRefresh(null);
      }
    });

    effect((onCleanup) => {
      this.model();
      if (!this.snapshotReady() || !this.form().dirty()) {
        return;
      }
      const timer = setTimeout(() => {
        void this.runValidate();
      }, VALIDATE_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });

    effect(() => {
      const value = this.form.supersededBy().value();
      if (typeof value === 'string') {
        this.supersededTerm.set(value);
      }
      if (typeof value !== 'string' || value === '') {
        return;
      }
      const ref = parseAdrReference(value);
      if (!ref) {
        return;
      }
      const adr = this.supersededOptions().find(candidate => candidate.id === ref.uuid);
      if (!adr) {
        return;
      }
      const canonical = adrReference(adr.id, adr.title);
      if (canonical !== value) {
        this.form.supersededBy().value.set(canonical);
      }
    });

    // Propose labels on create only, after the user has entered a title and
    // some body. Edit mode uses the explicit Suggest labels button.
    effect(() => {
      const key = this.suggestionKey();
      if (!key || this.mode() !== 'create' || !this.aiAvailable()) {
        return;
      }
      if (this.labelSuggestionTimer) {
        clearTimeout(this.labelSuggestionTimer);
      }
      this.labelSuggestionTimer = setTimeout(() => {
        void this.suggestLabels();
      }, LABEL_SUGGEST_DEBOUNCE_MS);
    });

    // Publish the dirty state (and open ADR UUID) so the chat can protect the
    // document with `dirtyAdrId` and so `ui.open` knows navigation would lose
    // work. The handler saves in place for the dirty-target confirmation.
    effect(() => {
      this.model();
      this.snapshotRevision();
      const dirty = this.snapshotReady() && this.serializeForm() !== this.initialSnapshot;
      this.editorState.publish(this.mode() === 'edit' ? this.uuid() : '', dirty);
    });
    this.editorState.registerSaveHandler(() => this.saveForChat());
    const removeBeforeUnload = installBeforeUnloadPrompt(() => this.isDirty());
    inject(DestroyRef).onDestroy(() => {
      removeBeforeUnload();
      if (this.labelSuggestionTimer) {
        clearTimeout(this.labelSuggestionTimer);
      }
      this.editorState.unregisterSaveHandler();
      this.editorState.release();
    });
  }

  ngOnInit(): void {
    if (this.mode() === 'create') {
      const now = this.clock.now();
      this.form.date().value.set(new Date(now.getFullYear(), now.getMonth(), now.getDate()));
      this.form.body().value.set(joinAdrDocument('', ''));
      this.takeSnapshot();
    }
  }

  canDeactivate(): boolean {
    if (this.canonicalizing || this.discarding || !this.snapshotReady()) {
      return true;
    }
    return this.serializeForm() === this.initialSnapshot;
  }

  /**
   * Switches the create form to another configured template. The template body
   * is replaced; if the form already has changes, the user must confirm first.
   */
  async onTemplateSelected(name: string | null): Promise<void> {
    if (this.mode() !== 'create' || !name || name === this.selectedTemplateName()) {
      return;
    }
    if (!this.canDeactivate()) {
      const dialogRef = this.dialog.open(TemplateChangeDialogComponent, { width: '460px' });
      const result = (await firstValueFrom(dialogRef.afterClosed())) as TemplateChangeDialogResult | undefined;
      if (result !== 'change') {
        this.templateSelect()?.writeValue(this.selectedTemplateName());
        return;
      }
    }
    this.applyTemplate(name, true);
  }

  private applyTemplate(name: string, force: boolean): void {
    this.selectedTemplateName.set(name);
    this.forceTemplateReseed = force;
    this.templateService.select(name);
  }

  fieldFindings(field: string): Finding[] {
    return this.findingsByField().get(field) ?? [];
  }

  /** Opens the metadata drawer and focuses its first blocking finding. */
  openDetailsForErrors(): void {
    const drawer = this.metaDrawer();
    if (!drawer) {
      return;
    }
    if (drawer.opened) {
      this.scheduleMetaFocus();
    } else {
      void drawer.open();
    }
  }

  /** On drawer open, focus the first error or the close button. */
  onMetaDrawerOpened(): void {
    this.scheduleMetaFocus();
  }

  /** Wait for the drawer and its rendered findings before focusing them. */
  private scheduleMetaFocus(): void {
    globalThis.setTimeout(() => {
      const root = this.host.nativeElement.querySelector<HTMLElement>('.meta-sheet');
      const firstError = root?.querySelector<HTMLElement>('.lint-finding.lint-error');
      (firstError ?? root?.querySelector<HTMLElement>('.meta-sheet-head button'))?.focus();
    }, META_FOCUS_DELAY_MS);
  }

  async suggestLabels(): Promise<void> {
    if (!this.aiAvailable() || this.availableLabels().length === 0) {
      return;
    }
    const m = this.model();
    const { title, body } = splitAdrDocument(m.body);
    if (!title.trim() && !body.trim()) {
      return;
    }
    this.labelSuggestionLoading.set(true);
    this.labelSuggestionNotice.set(null);
    try {
      const result = await this.adrService.suggestLabels({
        title,
        body,
        status: m.status,
        currentLabels: m.labels ?? [],
      });
      if (!result.available) {
        this.labelSuggestion.set(null);
        this.labelSuggestionNotice.set('adr.form.labelSuggestionUnavailable');
        return;
      }
      this.labelSuggestion.set({
        suggested: result.suggested ?? [],
        added: result.added ?? [],
        removed: result.removed ?? [],
      });
    } catch {
      this.labelSuggestion.set(null);
      this.labelSuggestionNotice.set('adr.form.labelSuggestionFailed');
    } finally {
      this.labelSuggestionLoading.set(false);
    }
  }

  applyLabelSuggestion(): void {
    const suggestion = this.labelSuggestion();
    if (!suggestion) {
      return;
    }
    this.model.update(m => ({ ...m, labels: [...suggestion.suggested] }));
    this.labelSuggestion.set(null);
    this.labelSuggestionNotice.set(null);
  }

  dismissLabelSuggestion(): void {
    this.labelSuggestion.set(null);
    this.labelSuggestionNotice.set(null);
  }

  addRoleMember(role: AdrRole, member?: RoleMember): void {
    this.model.update(m => ({
      ...m,
      roles: [
        ...m.roles,
        {
          role,
          name: member?.name ?? '',
          email: member?.email ?? '',
          stance: member?.stance ?? '',
        },
      ],
    }));
  }

  startAddRoleMember(role: AdrRole = 'decision-makers'): void {
    this.addRoleMember(role);
    this.editingIndex.set(this.model().roles.length - 1);
  }

  startEditRoleMember(index: number): void {
    const member = this.model().roles[index];
    this.editSnapshots.set(index, {
      role: member?.role ?? 'decision-makers',
      name: member?.name ?? '',
      email: member?.email ?? '',
      stance: member?.stance ?? '',
    });
    this.editingIndex.set(index);
  }

  onRoleChanged(index: number, role: AdrRole): void {
    if (role !== 'decision-makers') {
      this.form.roles[index]?.stance().value.set('');
    }
  }

  saveRoleMember(index: number): void {
    const member = this.form.roles[index];
    if (!member) {
      return;
    }
    this.editSnapshots.delete(index);
    this.editingIndex.set(null);
  }

  cancelRoleMember(index: number): void {
    const snapshot = this.editSnapshots.get(index);
    if (snapshot) {
      this.editingIndex.set(null);
      this.editSnapshots.delete(index);
      const field = this.form.roles[index];
      if (field) {
        field.role().value.set(snapshot.role);
        field.name().value.set(snapshot.name);
        field.email().value.set(snapshot.email);
        field.stance().value.set(snapshot.stance ?? '');
      }
      return;
    }
    this.editingIndex.set(null);
    queueMicrotask(() => this.removeRoleMember(index));
  }

  /** Uploads files chosen from the toolbar and inserts them into the body. */
  async onToolbarUpload(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = '';
    const adrId = this.uuid();
    if (adrId === '') {
      return;
    }
    for (const file of files) {
      try {
        const uploaded = await this.attachments.upload(adrId, file);
        const alt = file.name.replace(/\.[^.]+$/, '');
        this.insertAttachment(uploaded.inline ? `![${alt}](${uploaded.path})` : `[${file.name}](${uploaded.path})`);
      } catch {
        this.snackBar.open(this.tAttachmentUploadFailed(), undefined, { duration: 5000 });
      }
    }
  }

  /** Appends an attachment Markdown snippet to the body. */
  insertAttachment(markdown: string): void {
    const control = this.form.body();
    const current = control.value();
    const separator = current.endsWith('\n') ? '\n' : '\n\n';
    control.value.set(`${current}${separator}${markdown}\n`);
  }

  removeRoleMember(index: number): void {
    this.editSnapshots.delete(index);
    this.model.update(m => ({
      ...m,
      roles: m.roles.filter((_, i) => i !== index),
    }));
  }

  displaySuperseded: (value: AdrListItem | string | null) => string = (value) => {
    if (!value) {
      return '';
    }
    if (typeof value === 'object') {
      return `${value.title} (${adrReference(value.id, value.title)})`;
    }
    const ref = parseAdrReference(value);
    if (!ref) {
      return value;
    }
    const adr = this.supersededOptions().find(candidate => candidate.id === ref.uuid);
    return adr ? `${adr.title} (${value})` : value;
  };

  onSupersededPicked(adr: AdrListItem): void {
    this.form.supersededBy().value.set(adrReference(adr.id, adr.title));
  }

  async fixFilename(): Promise<void> {
    const report = await this.lintService.fix();
    if (report) {
      this.dataRefresh.notifyCorpusChange();
      this.reloadDetail();
    }
  }

  async save(event?: Event): Promise<void> {
    event?.preventDefault();
    await this.persist(true);
  }

  /**
   * Saves the form in place for the chat's dirty-target prompt. Unlike the
   * toolbar save it never navigates away, so the agent can retry against the
   * saved content while the user stays in the editor.
   */
  async saveForChat(): Promise<boolean> {
    return this.persist(false);
  }

  private async persist(navigate: boolean): Promise<boolean> {
    if (this.isRefreshing() || this.isSaving()) {
      return false;
    }
    this.isSaving.set(true);
    try {
      // Snapshot exactly what this save submits. The request may be slow (or
      // validation may await first); any newer live edits stay dirty instead of
      // being marked clean or navigated away.
      const payload = this.buildPayload();
      const submittedSnapshot = this.serializeForm();
      let findings: Finding[];
      try {
        findings =
          this.mode() === 'edit'
            ? await this.adrService.validateAdrEdit(this.uuid(), payload)
            : await this.adrService.validateAdr(payload);
      } catch {
        findings = [];
      }
      this.findings.set(findings);
      // Filename findings are the deferred-rename state: the server deliberately
      // accepts the write, and the fixer repairs the filename afterwards. Only
      // real field errors block a save.
      if (findings.some(f => f.severity === 'error' && f.field !== 'filename')) {
        if (findings.some(f => f.severity === 'error' && AdrFormComponent.META_FIELDS.has(f.field ?? ''))) {
          this.openDetailsForErrors();
        }
        this.snackBar.open(this.tValidationBlocked(), undefined, { duration: 4000 });
        return false;
      }

      if (this.mode() === 'edit') {
        try {
          const updated = await this.adrService.updateAdr(payload.id, payload, this.baseEtag());
          const stillSubmitted = this.applySavedSnapshot(submittedSnapshot, updated);
          this.adrService.adrs.reload();
          if (navigate && stillSubmitted) {
            void this.router.navigate([adrReadPath(payload.id, payload.title)]);
          }
          return stillSubmitted;
        } catch (error) {
          if (error instanceof PreconditionFailedError) {
            await this.handleConflict(payload, submittedSnapshot);
            return false;
          }
          if (error instanceof AdrValidationRejectedError) {
            void this.runValidate();
            this.snackBar.open(this.tValidationRejected(), undefined, { duration: 4000 });
            return false;
          }
          if (error instanceof AdrSchemaRejectedError) {
            this.schemaRejection.set(error.detail);
            this.snackBar.open(`${this.tSchemaRejected()}: ${error.detail}`, undefined, { duration: 6000 });
            return false;
          }
          this.snackBar.open(this.tUpdateFailed(), undefined, { duration: 4000 });
          return false;
        }
      }

      try {
        const created = await this.adrService.createAdr(payload);
        this.adrService.adrs.reload();
        if (navigate && this.serializeForm() === submittedSnapshot) {
          this.applySavedSnapshot(submittedSnapshot);
          void this.router.navigate([adrReadPath(created.detail.id, created.detail.title)]);
          return true;
        }
        return this.applyCreatedSnapshot(created, submittedSnapshot);
      } catch (error) {
        if (error instanceof AdrValidationRejectedError) {
          void this.runValidate();
          this.snackBar.open(this.tValidationRejected(), undefined, { duration: 4000 });
          return false;
        }
        if (error instanceof AdrSchemaRejectedError) {
          this.schemaRejection.set(error.detail);
          this.snackBar.open(`${this.tSchemaRejected()}: ${error.detail}`, undefined, { duration: 6000 });
          return false;
        }
        this.snackBar.open(this.tCreateFailed(), undefined, { duration: 4000 });
        return false;
      }
    } finally {
      this.isSaving.set(false);
    }
  }

  /**
   * Records the submitted snapshot as the clean baseline. If the live form
   * changed while the request was in flight, the form stays dirty against the
   * submitted state so the newer edits are neither lost nor silently saved.
   */
  private applySavedSnapshot(submittedSnapshot: string, updated?: AdrDetailResource): boolean {
    const stillSubmitted = this.serializeForm() === submittedSnapshot;
    if (updated !== undefined) {
      this.baseEtag.set(updated.etag);
      this.adrRes.set(updated);
    }
    this.initialSnapshot = submittedSnapshot;
    this.snapshotReady.set(true);
    this.snapshotRevision.update((value) => value + 1);
    return stillSubmitted;
  }

  /**
   * A create that returns while the user kept typing becomes an edit of the
   * newly created ADR: the newer draft stays dirty and the next save updates
   * that ID instead of creating a duplicate or losing the in-flight edits.
   */
  private applyCreatedSnapshot(created: AdrDetailResource, submittedSnapshot: string): boolean {
    this.targetUuid = created.detail.id;
    this.prefilledForId = created.detail.id;
    this.createdResource.set(created);
    this.createdAdrId.set(created.detail.id);
    return this.applySavedSnapshot(submittedSnapshot, created);
  }

  cancel(): void {
    this.discarding = true;
    const detail = this.detail();
    if (this.mode() === 'edit' && detail) {
      void this.router.navigate([adrReadPath(detail.id, detail.title)]);
      return;
    }
    void this.router.navigateByUrl(this.listReturn.target());
  }

  retry(): void {
    this.adrRes.reload();
  }

  async refresh(): Promise<void> {
    if (this.isRefreshing()) {
      return;
    }
    if (this.canDeactivate()) {
      this.reloadDetail();
      return;
    }
    const dialogRef = this.dialog.open(UnsavedChangesDialogComponent, { width: '420px' });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as UnsavedChangesDialogResult | undefined;
    if (result === 'leave') {
      this.discardAndReloadDetail();
    }
  }

  private reloadDetail(): void {
    this.forcePrefill = true;
    // Capture the baseline outside the effect's dependency graph so a clean
    // background reload does not re-trigger when the form signals change.
    this.reloadBaseline = untracked(() => (this.snapshotReady() ? this.serializeForm() : null));
    this.adrRes.reload();
  }

  /** Reloads after the user explicitly chose to discard unsaved edits. */
  private discardAndReloadDetail(): void {
    this.forcePrefill = true;
    this.reloadBaseline = null;
    this.adrRes.reload();
  }

  /** Banner state for an external write that arrived while the editor is dirty. */
  readonly externalChange = signal(false);

  reloadFromDisk(): void {
    this.externalChange.set(false);
    this.discardAndReloadDetail();
  }

  dismissExternalChange(): void {
    this.externalChange.set(false);
  }

  /** Ensures the canonical `/adrs/<uuid>_<slug>/edit` URL once the title is known. */
  private ensureSlugInUrl(detail: AdrDetail): void {
    const current = (this.idSlug() ?? '').trim();
    const canonical = adrIdSlug(detail.id, detail.title);
    if (canonical === current) {
      return;
    }
    // This is an internal canonicalization, never a user navigation; it must
    // not trigger the unsaved-changes guard.
    this.canonicalizing = true;
    const navigation = this.router.navigate([adrEditPath(detail.id, detail.title)], { replaceUrl: true });
    void Promise.resolve(navigation).finally(() => {
      this.canonicalizing = false;
    });
  }

  private async runValidate(): Promise<void> {
    const token = this.validateToken() + 1;
    this.validateToken.set(token);
    try {
      const payload = this.buildPayload();
      const findings =
        this.mode() === 'edit'
          ? await this.adrService.validateAdrEdit(this.uuid(), payload)
          : await this.adrService.validateAdr(payload);
      if (this.validateToken() !== token) {
        return;
      }
      this.findings.set(findings);
      this.schemaRejection.set(null);
    } catch (error) {
      // Keep the last-known findings while typing; save-time validation is the
      // backstop. A schema rejection carries the field detail the findings
      // endpoint cannot produce, so surface it instead of staying silent.
      if (error instanceof AdrSchemaRejectedError) {
        this.schemaRejection.set(error.detail);
      }
    }
  }

  private buildPayload(): AdrDetail {
    const m = this.model();
    const supersededBy = typeof m.supersededBy === 'string' ? m.supersededBy : '';
    const { title, body } = splitAdrDocument(m.body);
    return {
      id: this.mode() === 'edit' ? this.uuid() : this.createdId,
      title,
      status: m.status,
      supersededBy,
      date: dateToString(m.date ?? new Date()),
      'decision-makers': membersForRole(m.roles, 'decision-makers'),
      consulted: membersForRole(m.roles, 'consulted'),
      informed: membersForRole(m.roles, 'informed'),
      notes: m.notes,
      labels: m.labels ?? [],
      body,
    };
  }

  private serializeForm(): string {
    const m = this.model();
    const supersededBy = typeof m.supersededBy === 'string' ? m.supersededBy : '';
    return JSON.stringify({
      title: splitAdrDocument(m.body).title,
      status: m.status,
      date: dateToString(m.date ?? new Date()),
      supersededBy,
      notes: m.notes,
      labels: m.labels ?? [],
      body: m.body.trimEnd(),
      roles: m.roles,
    });
  }

  private takeSnapshot(): void {
    this.initialSnapshot = this.serializeForm();
    this.snapshotReady.set(true);
    this.snapshotRevision.update((value) => value + 1);
  }

  private prefillForm(detail: AdrDetail): void {
    this.baseEtag.set(this.etag());
    this.model.set({
      status: detail.status,
      supersededBy: detail.supersededBy ?? '',
      notes: detail.notes ?? '',
      labels: detail.labels ?? [],
      body: joinAdrDocument(detail.title, detail.body),
      date: stringToDate(detail.date) ?? new Date(FALLBACK_ADR_YEAR, 0, 1),
      roles: flattenRoles(detail),
    });
    this.takeSnapshot();
  }

  private async handleConflict(payload: AdrDetail, submittedSnapshot: string): Promise<void> {
    const version = this.detail()?.title ?? this.uuid();
    const dialogRef = this.dialog.open(ConflictDialogComponent, {
      width: '460px',
      data: { version },
    });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as ConflictDialogResult | undefined;
    if (result === 'reload') {
      this.discardAndReloadDetail();
      return;
    }
    if (result === 'overwrite') {
      // The external version is discarded irreversibly (F13/D12); the typed
      // confirmation above is the only gate, so fetch the fresh ETag and write.
      const fresh = await this.adrService.fetchAdr(this.uuid());
      const updated = await this.adrService.updateAdr(this.uuid(), payload, fresh.etag);
      this.applySavedSnapshot(submittedSnapshot, updated);
      this.adrService.adrs.reload();
    }
  }
}
