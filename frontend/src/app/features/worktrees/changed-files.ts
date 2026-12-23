import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, input, linkedSignal, output } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { AppError } from '../../core/wails/app-error';
import { CommitFile, FileDiff } from '../../core/wails/backend';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { fileBadge } from '../../shared/file-badge';
import { splitPath } from '../../shared/paths';
import { CopyText } from '../../shared/ui/copy-text';
import { Icon } from '../../shared/ui/icon';

/** Zoveel bestanden staan er meteen; de rest komt na een klik. */
export const SHOWN_FILES = 6;

/** De hoogte van een regel in de diff, en die van de kop met de randen; zie DiffViewer en DiffPanel. */
const ROW_HEIGHT = 20;
const HEAD_HEIGHT = 56;
const MIN_HEIGHT = 96;
const MAX_HEIGHT = 460;

/**
 * Gewijzigde bestanden in een kaart van de tijdlijn, met de diff van het open bestand direct eronder: zo hoog als de diff zelf,
 * tot een grens; daarna schuift hij in zijn eigen vak.
 */
@Component({
  selector: 'app-changed-files',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, DiffPanel, Icon],
  template: `
    <ul class="files" [attr.aria-label]="label()">
      @for (row of shown(); track row.file.path) {
        <li>
          <button
            type="button"
            class="files__row"
            [class.files__row--open]="row.file.path === open()"
            [attr.aria-expanded]="row.file.path === open()"
            [title]="row.badge.title + ': ' + row.file.path"
            [cdkContextMenuTriggerFor]="menu"
            [cdkContextMenuTriggerData]="{ $implicit: row.file }"
            (click)="toggleFile.emit(row.file)"
          >
            <app-icon class="files__chevron" [class.files__chevron--open]="row.file.path === open()" name="chevron" [size]="12" />
            <span class="files__letter mono" [class]="'files__letter files__letter--' + row.badge.tone">{{ row.badge.letter }}</span>
            <span class="files__path mono">@if (row.place.dir) {<span class="files__dir">{{ row.place.dir }}/</span>}{{ row.place.name }}</span>
            @if (row.file.lines; as lines) {
              <span class="files__stat mono"><span class="tone--added">+{{ lines.added }}</span><span class="tone--deleted">−{{ lines.deleted }}</span></span>
            }
          </button>
          @if (row.file.path === open()) {
            <app-diff-panel
              class="files__diff"
              storageKey="worktree-diff-mode"
              [style.height.px]="height()"
              [path]="row.file.path"
              [origPath]="row.file.origPath"
              [diff]="diff()"
              [loading]="loading()"
              [error]="error()"
            />
          }
        </li>
      }
    </ul>
    @if (more() > 0) {
      <button type="button" class="files__more" (click)="all.set(true)">Show {{ more() }} more</button>
    }

    <ng-template #menu let-file>
      <div class="menu" cdkMenu>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="navigation.showHistory(file.path)">
          <app-icon name="history" [size]="14" />
          <span>History</span>
        </button>
        <div class="menu__separator" role="separator"></div>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="copyText.copy(file.path, 'the path')">
          <app-icon name="copy" [size]="14" />
          <span>Copy path</span>
        </button>
      </div>
    </ng-template>
  `,
  styles: `
    :host {
      display: block;
    }

    .files {
      margin: 0;
      padding: 0;
      list-style: none;

      &__row,
      &__more {
        border: 0;
        border-top: 1px solid var(--color-border);
        background: none;
        color: inherit;
        font: inherit;
        text-align: left;
        cursor: pointer;

        &:hover {
          background: var(--color-bg-hover);
        }

        &:focus-visible {
          outline-offset: -2px;
        }
      }

      &__row {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        width: 100%;
        min-height: 30px;
        padding: 0 var(--space-4);

        &--open {
          background: var(--color-bg-selected);
        }
      }

      &__more {
        display: block;
        width: 100%;
        padding: var(--space-2) var(--space-4);
        color: var(--color-accent);
        font-size: var(--font-size-sm);
      }

      &__chevron {
        display: flex;
        color: var(--color-text-muted);
        transform: rotate(-90deg);

        &--open {
          transform: none;
        }
      }

      &__letter {
        font-size: var(--font-size-sm);
        font-weight: 600;

        &--added {
          color: var(--color-success);
        }

        &--deleted,
        &--conflict {
          color: var(--color-danger);
        }

        &--modified,
        &--renamed {
          color: var(--color-text-muted);
        }
      }

      &__path {
        flex: 1;
        min-width: 0;
        overflow: hidden;
        font-size: var(--font-size-sm);
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      &__dir {
        color: var(--color-text-muted);
      }

      &__stat {
        display: flex;
        flex: none;
        gap: var(--space-2);
        font-size: var(--font-size-sm);
      }

      &__diff {
        border-top: 1px solid var(--color-border);
        background: var(--color-bg);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ChangedFiles {

  protected readonly navigation = inject(FileNavigation);
  protected readonly copyText = inject(CopyText);

  readonly files = input.required<readonly CommitFile[]>();
  /** Wat de lijst is, voor schermlezers. */
  readonly label = input.required<string>();
  /** Het pad van het bestand waarvan de diff openstaat, of null. */
  readonly open = input<string | null>(null);
  readonly diff = input<FileDiff | null>(null);
  readonly loading = input(false);
  readonly error = input<AppError | null>(null);

  /** Een klik op een bestand: openen, of sluiten als het al openstaat. */
  readonly toggleFile = output<CommitFile>();

  private readonly rows = computed(() =>
    this.files().map((file) => ({ file, badge: fileBadge(file.change, file.origPath), place: splitPath(file.path) })),
  );
  /** Alles tonen; ook vanzelf als het open bestand anders buiten beeld valt, zoals na terugkomen uit de volledige diff. */
  protected readonly all = linkedSignal<boolean, boolean>({
    source: () => this.files().findIndex((file) => file.path === this.open()) >= SHOWN_FILES,
    computation: (hidden, previous) => hidden || (previous?.value ?? false),
  });
  protected readonly shown = computed(() => (this.all() ? this.rows() : this.rows().slice(0, SHOWN_FILES)));
  protected readonly more = computed(() => this.rows().length - this.shown().length);

  protected readonly height = computed(() => {
    const rows = (this.diff()?.hunks ?? []).reduce((sum, hunk) => sum + hunk.lines.length + 1, 0);

    return Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, rows * ROW_HEIGHT + HEAD_HEIGHT));
  });
}
