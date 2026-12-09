import { CdkContextMenuTrigger } from '@angular/cdk/menu';
import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  TemplateRef,
  afterRenderEffect,
  computed,
  effect,
  inject,
  input,
  linkedSignal,
  output,
  signal,
  untracked,
} from '@angular/core';

import { Backend, TreeItem } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { parentDir, sortEntries } from './entry-list';

/** Hoeveel regels van een map de boom hoogstens toont; de rest staat in de lijst van die map. */
export const TREE_LIMIT = 500;

/** Een regel van de boom links, met hoe diep hij staat en of hij open is. */
interface Row {
  /** Uniek in de boom: het pad, en bij de regel "and N more" iets wat geen pad kan zijn. */
  id: string;
  /** Het soort zoals de backend het noemt, of `more`: de laatste regel van een map die meer heeft dan de grens. */
  kind: string;
  /** Het pad; bij `more` de map waar een klik heen gaat. */
  path: string;
  name: string;
  depth: number;
  open: boolean;
  /** Of er iets open te klappen is: bij een map `true` tot ze geladen is; daarna weet de boom het. */
  hasChildren: boolean;
}

/**
 * Het navigatiepaneel van Browse, zoals links in Verkenner: de mappen en bestanden van de commit. Een map laadt pas als
 * hij opengaat. Wat de pagina toont (een map, of een bestand) is gekozen en alle mappen erboven staan open.
 */
@Component({
  selector: 'app-browse-tree',
  imports: [CdkContextMenuTrigger, Icon],
  template: `
    <ul class="tree" role="tree" aria-label="Files">
      @for (row of rows(); track row.id) {
        <li role="none">
          <div
            class="tree__row"
            role="treeitem"
            [attr.tabindex]="row.id === tabStop() ? 0 : -1"
            [class.tree__row--current]="isSelected(row)"
            [class.tree__row--more]="row.kind === 'more'"
            [attr.aria-level]="row.depth + 1"
            [attr.aria-expanded]="row.hasChildren ? row.open : null"
            [attr.aria-selected]="isSelected(row)"
            [attr.title]="row.kind === 'submodule' ? 'A submodule: its files are in another repository' : null"
            [style.padding-left.rem]="0.25 + row.depth * 1.1"
            [cdkContextMenuTriggerFor]="menu()"
            [cdkContextMenuTriggerData]="{ $implicit: { path: row.path, kind: row.kind } }"
            [cdkContextMenuDisabled]="menu() === null || row.kind === 'more'"
            (click)="choose(row)"
            (focus)="focused.set(row.id)"
            (keydown)="key($event, row)"
          >
            @if (row.hasChildren) {
              <button
                type="button"
                class="tree__toggle"
                [class.tree__toggle--open]="row.open"
                tabindex="-1"
                [attr.aria-label]="(row.open ? 'Collapse ' : 'Expand ') + row.name"
                (click)="toggle(row.path); $event.stopPropagation()"
              >
                <app-icon name="chevron" [size]="12" />
              </button>
            } @else {
              <span class="tree__toggle" aria-hidden="true"></span>
            }
            @if (row.kind !== 'more') {
              <app-icon [name]="icon(row)" [size]="14" />
            }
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

    .tree__row app-icon[data-icon='folder'] {
      color: var(--color-folder);
    }

    .tree__row--more {
      color: var(--color-text-muted);
      font-style: italic;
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
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly root = input.required<string>();
  readonly rev = input.required<string>();
  /** De map waar de pagina nu staat (`''` is de root van de commit); bij een open bestand de map ervan. */
  readonly current = input.required<string>();
  /** Het open bestand; leeg als de pagina een map toont. */
  readonly file = input('');
  /** De naam van de bovenste regel: de commit. */
  readonly label = input('');
  /** Het contextmenu van een regel; krijgt `{ path, kind }` als `$implicit`. Zonder menu is er geen contextmenu. */
  readonly menu = input<TemplateRef<unknown> | null>(null);
  readonly navigate = output<string>();
  readonly openFile = output<string>();

  /** Wat al geladen is: de inhoud van elke map, op pad. Een map die er niet in staat is nog niet geladen. */
  private readonly children = signal<ReadonlyMap<string, TreeItem[]>>(new Map());
  private readonly opened = signal<ReadonlySet<string>>(new Set(['']));
  /** Wat er nu geladen wordt, `commit:map`, zodat twee redenen om dezelfde map te laden maar een vraag geven. */
  private readonly pending = new Set<string>();
  /** Welke keuze al in beeld geschoven is, zodat open- en dichtklappen daarna niet terugspringt. */
  private revealed = '';

  /** Het pad dat gekozen is: het open bestand, anders de map. */
  private readonly selected = computed(() => this.file() || this.current());

  protected readonly rows = computed<Row[]>(() => {
    const children = this.children();
    const opened = this.opened();
    const selected = this.selected();
    const rows: Row[] = [];

    const add = (path: string, name: string, kind: string, depth: number): void => {
      const folder = kind === 'directory';
      const known = children.get(path);
      const open = folder && opened.has(path) && known !== undefined;

      rows.push({ id: path, kind, path, name, depth, open, hasChildren: folder && (known === undefined || known.length > 0) });

      if (!open) {
        return;
      }

      // Boven de grens blijft alleen staan wat nodig is om de keuze te laten zien.
      const shown = known.filter((item, index) => index < TREE_LIMIT || item.path === selected || selected.startsWith(`${item.path}/`));

      for (const item of shown) {
        add(item.path, item.name, item.kind, depth + 1);
      }

      const rest = known.length - shown.length;

      if (rest > 0) {
        // Een pad in git bevat geen NUL, dus dit botst met geen bestand.
        rows.push({ id: `${path}\0more`, kind: 'more', path, name: `and ${rest} more: open the folder`, depth: depth + 1, open: false, hasChildren: false });
      }
    };

    add('', this.label(), 'directory', 0);

    return rows;
  });

  /** De regel die Tab binnenkomt (roving tabindex): waar de focus het laatst was; een andere keuze zet dat terug. */
  protected readonly focused = linkedSignal<string, string | null>({ source: this.selected, computation: () => null });
  protected readonly tabStop = computed(() => {
    const rows = this.rows();
    const wanted = [this.focused(), this.selected()].find((id) => rows.some((row) => row.id === id));

    return wanted ?? rows[0]?.id;
  });

  constructor() {

    // Een andere commit of repository: de boom begint opnieuw.
    effect(() => {
      this.root();
      this.rev();

      untracked(() => {
        this.children.set(new Map());
        this.pending.clear();
        this.opened.set(new Set(['']));
        this.revealed = '';
        void this.load('');
      });
    });

    // Waar de pagina staat: alle mappen erboven gaan open, en wat nog niet geladen is, laadt. Ook na een andere commit.
    effect(() => {
      this.root();
      this.rev();
      this.file();

      const current = this.current();

      untracked(() => {
        const ancestors = ancestorsOf(current);

        this.opened.update((opened) => new Set([...opened, ...ancestors]));

        for (const dir of ancestors) {
          void this.load(dir);
        }
      });
    });

    // Een nieuwe keuze, ook uit een link, schuift in beeld zodra haar regel er is.
    afterRenderEffect(() => {
      const selected = this.selected();

      if (selected === this.revealed || !this.rows().some((row) => row.id === selected)) {
        return;
      }

      this.revealed = selected;
      this.host.nativeElement.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
    });
  }

  protected isSelected(row: Row): boolean {

    return row.kind !== 'more' && row.path === this.selected();
  }

  /** Het icoon zoals de lijst in het midden het toont; de bovenste regel is de repository. */
  protected icon(row: Row): 'repository' | 'folder' | 'file' {

    if (row.path === '') {
      return 'repository';
    }

    return row.kind === 'directory' || row.kind === 'submodule' ? 'folder' : 'file';
  }

  /** Een klik of Enter. Een submodule doet niets, net als in de lijst: haar bestanden staan in een andere repository. */
  protected choose(row: Row): void {

    if (row.kind === 'directory' || row.kind === 'more') {
      this.navigate.emit(row.path);
    } else if (row.kind === 'file' || row.kind === 'symlink') {
      this.openFile.emit(row.path);
    }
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

  /** De toetsen van een boom: op en neer langs de regels, rechts en links open, dicht en omhoog, Enter opent. */
  protected key(event: KeyboardEvent, row: Row): void {

    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
      return;
    }

    const rows = this.rows();
    const index = rows.findIndex((other) => other.id === row.id);

    switch (event.key) {
      case 'ArrowDown':
        this.focusRow(index + 1);
        break;
      case 'ArrowUp':
        this.focusRow(index - 1);
        break;
      case 'Home':
        this.focusRow(0);
        break;
      case 'End':
        this.focusRow(rows.length - 1);
        break;
      case 'ArrowRight':
        if (row.hasChildren && !row.open) {
          // Open volgens `opened` maar zonder inhoud is nog aan het laden: dan niet weer dichtklappen.
          if (this.opened().has(row.path)) {
            void this.load(row.path);
          } else {
            this.toggle(row.path);
          }
        } else if (row.open && rows[index + 1]?.depth > row.depth) {
          this.focusRow(index + 1);
        }

        break;
      case 'ArrowLeft':
        if (row.open) {
          this.toggle(row.path);
        } else {
          this.focusRow(rows.slice(0, index).map((other) => other.depth < row.depth).lastIndexOf(true));
        }

        break;
      case 'Enter':
        this.choose(row);
        break;
      default:
        return;
    }

    // Anders schuift het paneel mee, of klikt Enter ook de knop die de focus heeft.
    event.preventDefault();
  }

  /** Zet de focus op de zoveelste regel; buiten de boom gebeurt er niets. */
  private focusRow(index: number): void {

    const row = this.rows()[index];

    if (row !== undefined) {
      this.focused.set(row.id);
      this.host.nativeElement.querySelectorAll<HTMLElement>('[role="treeitem"]')[index]?.focus();
    }
  }

  /** Laadt de inhoud van `dir`, als dat nog niet gebeurd is. Een fout laat de map zonder kinderen: de pagina zelf meldt fouten. */
  private async load(dir: string): Promise<void> {

    const root = this.root();
    const rev = this.rev();

    const key = `${rev}:${dir}`;

    if (this.children().has(dir) || rev === '' || this.pending.has(key)) {

      return;
    }

    this.pending.add(key);

    let entries: TreeItem[] = [];

    try {
      const listing = await this.backend.browseTree(root, rev, dir);

      entries = sortEntries(listing.entries, { key: 'name', descending: false });
    } catch {
      // De pagina rechts laat de fout zien; hier blijft de map gewoon dicht.
    }

    this.pending.delete(key);

    // Te laat: de commit is intussen een andere.
    if (root === this.root() && rev === this.rev()) {
      this.children.update((children) => new Map(children).set(dir, entries));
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
