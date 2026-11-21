import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';

import { Backend, TreeItem } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { parentDir } from './entry-list';

/** Een regel van de boom links, met hoe diep hij staat en of hij open is. */
interface Row {
  dir: string;
  name: string;
  depth: number;
  open: boolean;
  /** Of er mappen in zitten: onbekend (`true`) tot de map geladen is; daarna weet de boom het. */
  hasChildren: boolean;
}

/**
 * Het navigatiepaneel van Browse, zoals links in Verkenner: alleen de mappen van de commit, die je openklapt. Een map laadt
 * pas als hij opengaat, en de map waar de pagina nu staat is gekozen en alle mappen erboven staan open.
 */
@Component({
  selector: 'app-browse-tree',
  imports: [Icon],
  template: `
    <ul class="tree" role="tree" aria-label="Folders">
      @for (row of rows(); track row.dir) {
        <li role="none">
          <div
            class="tree__row"
            role="treeitem"
            tabindex="-1"
            [class.tree__row--current]="row.dir === current()"
            [attr.aria-level]="row.depth + 1"
            [attr.aria-expanded]="row.hasChildren ? row.open : null"
            [attr.aria-selected]="row.dir === current()"
            [style.padding-left.rem]="0.25 + row.depth * 1.1"
            (click)="choose(row.dir)"
            (keydown.enter)="choose(row.dir)"
          >
            @if (row.hasChildren) {
              <button
                type="button"
                class="tree__toggle"
                [class.tree__toggle--open]="row.open"
                tabindex="-1"
                [attr.aria-label]="(row.open ? 'Collapse ' : 'Expand ') + row.name"
                (click)="toggle(row.dir); $event.stopPropagation()"
              >
                <app-icon name="chevron" [size]="12" />
              </button>
            } @else {
              <span class="tree__toggle" aria-hidden="true"></span>
            }
            <app-icon [name]="row.dir === '' ? 'repository' : 'folder'" [size]="14" />
            <span class="tree__name">{{ row.name }}</span>
          </div>
        </li>
      }
    </ul>
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
      overflow: auto;
    }

    .tree {
      margin: 0;
      padding: var(--space-1) 0;
      list-style: none;
    }

    .tree__row {
      display: flex;
      align-items: center;
      gap: var(--space-1);
      padding-block: 2px;
      padding-right: var(--space-2);
      cursor: default;
      white-space: nowrap;

      &:hover {
        background: var(--color-bg-hover);
      }

      &--current,
      &--current:hover {
        background: var(--color-bg-selected, var(--color-bg-hover));
        font-weight: 600;
      }
    }

    .tree__toggle {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      width: 1rem;
      height: 1rem;
      padding: 0;
      border: 0;
      background: none;
      color: var(--color-text-muted);
      transform: rotate(-90deg);

      &--open {
        transform: none;
      }
    }

    .tree__name {
      overflow: hidden;
      text-overflow: ellipsis;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BrowseTree {

  private readonly backend = inject(Backend);

  readonly root = input.required<string>();
  readonly rev = input.required<string>();
  /** De map waar de pagina nu staat (`''` is de root van de commit). */
  readonly current = input.required<string>();
  /** De naam van de bovenste regel: de commit. */
  readonly label = input('');
  readonly navigate = output<string>();

  /** Wat al geladen is: de mappen in elke map, op pad. Een map die er niet in staat is nog niet geladen. */
  private readonly children = signal<Record<string, string[]>>({});
  private readonly opened = signal<ReadonlySet<string>>(new Set(['']));
  /** Wat er nu geladen wordt, `commit:map`, zodat twee redenen om dezelfde map te laden maar een vraag geven. */
  private readonly pending = new Set<string>();

  protected readonly rows = computed<Row[]>(() => {
    const children = this.children();
    const opened = this.opened();
    const rows: Row[] = [];

    const add = (dir: string, name: string, depth: number): void => {
      const known = children[dir];
      const open = opened.has(dir) && known !== undefined;

      rows.push({ dir, name, depth, open, hasChildren: known === undefined || known.length > 0 });

      if (open) {
        for (const child of known.filter((path) => path !== dir)) {
          add(child, child.slice(dir === '' ? 0 : dir.length + 1), depth + 1);
        }
      }
    };

    add('', this.label(), 0);

    return rows;
  });

  constructor() {

    // Een andere commit of repository: de boom begint opnieuw.
    effect(() => {
      this.root();
      this.rev();

      untracked(() => {
        this.children.set({});
        this.pending.clear();
        this.opened.set(new Set(['']));
        void this.load('');
      });
    });

    // De map waar de pagina staat: alle mappen erboven gaan open, en wat nog niet geladen is, laadt.
    effect(() => {
      const current = this.current();

      untracked(() => {
        const ancestors = ancestorsOf(current);

        this.opened.update((opened) => new Set([...opened, ...ancestors]));

        for (const dir of ancestors) {
          void this.load(dir);
        }
      });
    });
  }

  protected choose(dir: string): void {

    this.navigate.emit(dir);
  }

  protected toggle(dir: string): void {

    const open = this.opened().has(dir);

    this.opened.update((opened) => {
      const next = new Set(opened);

      if (open) {
        next.delete(dir);
      } else {
        next.add(dir);
      }

      return next;
    });

    if (!open) {
      void this.load(dir);
    }
  }

  /** Laadt de mappen in `dir`, als dat nog niet gebeurd is. Een fout laat de map zonder kinderen: de pagina zelf meldt fouten. */
  private async load(dir: string): Promise<void> {

    const root = this.root();
    const rev = this.rev();

    const key = `${rev}:${dir}`;

    if (this.children()[dir] !== undefined || rev === '' || this.pending.has(key)) {

      return;
    }

    this.pending.add(key);

    let folders: string[] = [];

    try {
      const listing = await this.backend.browseTree(root, rev, dir);

      folders = listing.entries.filter((item: TreeItem) => item.kind === 'directory').map((item) => item.path);
    } catch {
      // De pagina rechts laat de fout zien; hier blijft de map gewoon dicht.
    }

    this.pending.delete(key);

    // Te laat: de commit is intussen een andere.
    if (root === this.root() && rev === this.rev()) {
      this.children.update((children) => ({ ...children, [dir]: folders }));
    }
  }
}

/** De mappen boven een map en de map zelf, van de root af: `a/b` geeft `''`, `a` en `a/b`. */
function ancestorsOf(dir: string): string[] {

  const result = [''];

  for (let current = dir; current !== ''; current = parentDir(current)) {
    result.splice(1, 0, current);
  }

  return result;
}
