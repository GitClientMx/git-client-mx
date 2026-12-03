import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { UndoStore } from '../../core/state/undo-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, SparseTree } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import {
  SparseNode,
  buildSparseTree,
  filterSparseDirs,
  sameSelection,
  sparseSelection,
  sparseState,
  toggleSparse,
  visibleSparseNodes,
} from './sparse-tree';
import { InputText } from '../../shared/ui/field-events';

/** Welke repository het dialoog van de sparse checkout aanpast. */
export interface SparseContext {
  root: string;
  name: string;
}

/**
 * Kiest de mappen die in de werkmap staan (`git sparse-checkout set --cone`), of zet sparse checkout
 * uit. Een gekozen map komt altijd met alles erin; de bestanden in de root staan er altijd. In een
 * partial clone haalt git de bestanden van nieuwe mappen op, en dat kan duren: dat is wachten, geen
 * fout. Alles kan terug via Ongedaan maken.
 */
@Component({
  selector: 'app-sparse-dialog',
  imports: [Icon, InputText],
  template: `
    <div class="dialog dialog--wide sparse">
      <h2 id="sparse-title" class="dialog__title">Sparse checkout</h2>
      <p class="dialog__hint">
        Check out only the folders you work in. The files in the root and the folders you choose, with everything inside them, are in your working
        folder; the other folders stay in the repository but not on your disk.
      </p>

      @if (tree(); as tree) {
        @if (tree.enabled && !tree.cone) {
          <p class="dialog__hint" role="status">
            Sparse checkout is on with patterns, and the app can only show folders. Choosing folders here replaces those patterns, and cannot be undone.
          </p>
        }

        <label class="sparse__filter">
          <span class="sparse__label">Find a folder</span>
          <input type="search" class="input" [value]="query()" (appInput)="query.set($event)" [disabled]="busy()" />
        </label>

        @if (rows().length > 0) {
          <ul class="sparse__tree" role="tree" aria-label="Folders in the repository">
            @for (node of rows(); track node.path) {
              <li
                class="row"
                role="treeitem"
                [attr.aria-expanded]="node.children.length > 0 ? isOpen(node) : null"
                [attr.aria-level]="node.depth + 1"
                [attr.aria-selected]="state(node) === 'on' || state(node) === 'inherited'"
                [attr.data-path]="node.path"
                [style.padding-left.px]="node.depth * 18"
              >
                @if (node.children.length > 0) {
                  <button
                    type="button"
                    class="row__toggle"
                    [class.row__toggle--open]="isOpen(node)"
                    [attr.aria-label]="(isOpen(node) ? 'Collapse ' : 'Expand ') + node.name"
                    (click)="expand(node)"
                  >
                    <app-icon name="chevron" [size]="14" />
                  </button>
                } @else {
                  <span class="row__toggle row__toggle--none"></span>
                }
                <label class="row__label" [title]="stateTitle(node)">
                  <input
                    type="checkbox"
                    [checked]="state(node) === 'on' || state(node) === 'inherited'"
                    [indeterminate]="state(node) === 'partial'"
                    [disabled]="busy() || state(node) === 'inherited'"
                    (change)="toggle(node)"
                  />
                  <app-icon name="folder" [size]="14" />
                  <span class="row__name" [class.row__name--inherited]="state(node) === 'inherited'">{{ node.name }}</span>
                </label>
              </li>
            }
          </ul>
        } @else if (query() !== '') {
          <p class="dialog__hint">No folder matches "{{ query() }}".</p>
        } @else {
          <p class="dialog__hint">This repository has no folders: all files are in the root.</p>
        }

        @if (tree.truncated) {
          <p class="dialog__hint">The repository has more folders than the list can show. The first ones are listed.</p>
        }
        <p class="dialog__hint">{{ summary() }} You can undo this under Undo.</p>
      } @else if (loadError() === null) {
        <p class="dialog__message" role="status">{{ partial() ? 'Reading the folders. A partial clone may fetch them from the remote first, which can take a moment…' : 'Reading the folders…' }}</p>
      }

      @if (busy() && tree() !== null) {
        <p class="dialog__message" role="status">
          @if (tree()?.partial) {
            Updating your working folder. This is a partial clone: git fetches the files of new folders from the remote first, which can take a while. It is
            waiting, not failing.
          } @else {
            Updating your working folder…
          }
        </p>
      }

      @if (problem(); as text) {
        <div role="alert">
          <p class="dialog__error">{{ text }}</p>
          @if (error()?.detail; as detail) {
            <p class="sparse__detail mono selectable">{{ detail }}</p>
          }
        </div>
      }

      <div class="dialog__actions">
        @if (tree()?.enabled) {
          <button type="button" class="button sparse__off" [disabled]="busy()" (click)="turnOff()">Turn off sparse checkout</button>
        }
        @if (busy()) {
          <button type="button" class="button" (click)="stop()">Stop</button>
        } @else {
          <button type="button" class="button" (click)="ref.close(false)">Cancel</button>
        }
        <button type="button" class="button button--primary" cdkFocusInitial [disabled]="!canApply()" (click)="apply()">Apply</button>
      </div>
    </div>
  `,
  styles: `
    .sparse {
      &__filter {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
      }

      &__label {
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
      }

      &__tree {
        max-height: 320px;
        margin: 0;
        padding: var(--space-1);
        overflow: auto;
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm);
        background: var(--color-bg-subtle);
        list-style: none;
      }

      &__detail {
        max-height: 120px;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }

      &__off {
        margin-right: auto;
      }
    }

    .row {
      display: flex;
      align-items: center;
      gap: var(--space-1);

      &__toggle {
        display: inline-flex;
        flex: none;
        align-items: center;
        justify-content: center;
        width: 20px;
        height: 20px;
        padding: 0;
        border: 0;
        background: transparent;
        color: var(--color-text-muted);
        cursor: pointer;

        &--none {
          cursor: default;
        }

        &--open app-icon {
          transform: rotate(90deg);
        }
      }

      &__label {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        min-width: 0;
        padding: 2px 0;
        cursor: pointer;
      }

      &__name {
        overflow-wrap: anywhere;

        &--inherited {
          color: var(--color-text-muted);
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SparseDialog {

  private readonly backend = inject(Backend);
  private readonly undo = inject(UndoStore);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
  protected readonly context = inject<SparseContext>(DIALOG_DATA);

  protected readonly tree = signal<SparseTree | null>(null);
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  private readonly initial = signal<ReadonlySet<string>>(new Set());
  protected readonly expanded = signal<ReadonlySet<string>>(new Set());
  protected readonly query = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loadError = signal<AppError | null>(null);
  /** Of de repository een partial clone is, ook voor de boom er is. */
  protected readonly partial = signal(false);

  private running: Operation<void> | null = null;
  private loading: Operation<SparseTree> | null = null;

  protected readonly rows = computed(() => {
    const tree = this.tree();

    if (tree === null) {
      return [];
    }

    const query = this.query().trim();
    const roots = buildSparseTree(filterSparseDirs(tree.dirs, query));

    // Bij zoeken staat alles open, anders zou een treffer onder een dichte map verborgen zijn.
    return visibleSparseNodes(roots, query === '' ? this.expanded() : new Set(tree.dirs));
  });
  protected readonly problem = computed(() => {
    const error = this.error() ?? this.loadError();

    return error === null ? null : describeError(error);
  });
  protected readonly summary = computed(() => {
    const chosen = sparseSelection(this.selected());

    return chosen.length === 0
      ? 'Only the files in the root are checked out.'
      : `${plural(chosen.length, 'folder')} chosen, with everything inside.`;
  });
  protected readonly canApply = computed(() => {
    const tree = this.tree();

    if (tree === null || this.busy()) {
      return false;
    }

    // Aan met patronen is nooit gelijk aan een keuze van mappen.
    return !tree.enabled || !tree.cone || !sameSelection(this.selected(), this.initial());
  });

  constructor() {

    inject(DestroyRef).onDestroy(() => {
      this.loading?.cancel();
      this.running?.cancel();
    });

    void this.backend.isPartialClone(this.context.root).then((partial) => this.partial.set(partial), () => undefined);
    void this.load();
  }

  protected state(node: SparseNode): ReturnType<typeof sparseState> {

    return sparseState(node.path, this.selected());
  }

  protected stateTitle(node: SparseNode): string {

    switch (this.state(node)) {
      case 'inherited':
        return 'Included because a folder above it is chosen';
      case 'partial':
        return 'Some folders inside are chosen';
      default:
        return '';
    }
  }

  protected isOpen(node: SparseNode): boolean {

    return this.query().trim() !== '' || this.expanded().has(node.path);
  }

  protected expand(node: SparseNode): void {

    const next = new Set(this.expanded());

    if (!next.delete(node.path)) {
      next.add(node.path);
    }

    this.expanded.set(next);
  }

  protected toggle(node: SparseNode): void {

    this.selected.set(toggleSparse(node.path, this.selected()));
  }

  protected async apply(): Promise<void> {

    const dirs = sparseSelection(this.selected());

    await this.run(this.backend.setSparse(this.context.root, dirs));
  }

  protected async turnOff(): Promise<void> {

    await this.run(this.backend.disableSparse(this.context.root));
  }

  /** Breekt af wat loopt: git stopt, en een halve checkout kan met Ongedaan maken of opnieuw. */
  protected stop(): void {

    this.running?.cancel();
  }

  private async run(operation: Operation<void>): Promise<void> {

    this.running = operation;
    this.busy.set(true);
    this.error.set(null);

    try {
      await operation.result;
      void this.undo.load();
      this.ref.close(true);
    } catch (error) {
      this.error.set(toAppError(error));
      // Wat git wel deed, staat nu in de werkmap: laad de boom opnieuw.
      void this.undo.load();
      await this.load();
    } finally {
      this.running = null;
      this.busy.set(false);
    }
  }

  private async load(): Promise<void> {

    this.loading = this.backend.sparseTree(this.context.root);
    this.loadError.set(null);

    try {
      const tree = await this.loading.result;
      const chosen = new Set(tree.selected);

      this.tree.set(tree);
      this.initial.set(chosen);
      this.selected.set(chosen);
      // Wat gekozen is, staat open, zodat de keuze zichtbaar is.
      this.expanded.set(new Set(tree.selected.flatMap((path) => parents(path))));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}

/** De mappen boven `path`: "a/b/c" geeft "a" en "a/b". */
function parents(path: string): string[] {

  const result: string[] = [];

  for (let cut = path.indexOf('/'); cut >= 0; cut = path.indexOf('/', cut + 1)) {
    result.push(path.slice(0, cut));
  }

  return result;
}

/**
 * Opent het dialoog van de sparse checkout van de repository `root`.
 *
 * @returns `true` als de sparse checkout veranderde.
 */
export async function chooseSparseFolders(dialog: Dialog, context: SparseContext): Promise<boolean> {

  return (await openDialog<boolean, SparseContext>(dialog, SparseDialog, { data: context, ariaLabelledBy: 'sparse-title' })) === true;
}
