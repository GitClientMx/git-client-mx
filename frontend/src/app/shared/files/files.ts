import { Listbox, Option } from '@angular/aria/listbox';
import { Tree, TreeItem, TreeItemGroup } from '@angular/aria/tree';
import { CdkContextMenuTrigger } from '@angular/cdk/menu';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, TemplateRef, computed, inject, input, output } from '@angular/core';

import { FileBadge } from '../file-badge';
import { TreeNode, buildTree, splitPath } from '../paths';
import { Icon } from '../ui/icon';

/** Als lijst of als mappenboom. */
export type FileView = 'list' | 'tree';

/** Wat een rij kan: stagen (met eventueel terugdraaien), unstagen, of alleen kiezen. */
export type FileActions = 'stage' | 'unstage' | 'none';

/** Eén bestand in de lijst, met de bron erbij voor het contextmenu van de pagina. */
export interface FileItem<T = unknown> {
  path: string;
  origPath: string;
  badge: FileBadge;
  /** Een klein label na de naam, zoals "submodule" of "match"; leeg als er geen is. */
  tag?: string;
  tagTitle?: string;
  /** Regels erbij en eraf, als de bron ze kent: dan staan er staafjes rechts. Leeg bij een binair bestand. */
  lines?: { added: number; deleted: number } | null;
  source: T;
}

/** Een map in de boom, voor het menu van een map. */
export interface FolderItem {
  key: string;
  paths: string[];
}

/** Prefix voor de waarde van een map in de boom, zodat die nooit gelijk is aan een bestandspad. */
const DIR_PREFIX = '\u0000dir:';

/** Hoeveel bestanden er hoogstens getekend worden; daarboven wordt de lijst traag. */
export const MAX_RENDERED = 2000;

/** Hoeveel staafjes er bij een bestand staan voor erbij en eraf. */
const BARS = 5;

type Bar = 'added' | 'deleted' | 'none';

/** Wat een regel van een bestand toont, eenmaal uitgerekend. */
interface FileFacts {
  name: string;
  dir: string;
  bars: Bar[];
}

/** De staafjes voor erbij (groen) en eraf (rood), of leeg als de getallen niet bekend zijn. */
function barsOf(lines: FileItem['lines']): Bar[] {

  if (lines === undefined || lines === null) {
    return [];
  }

  const total = lines.added + lines.deleted;
  const added = total === 0 ? 0 : Math.round((lines.added / total) * BARS);

  return Array.from({ length: BARS }, (_, i) => (total === 0 ? 'none' : i < added ? 'added' : 'deleted'));
}

function factsOf(item: FileItem<unknown>): FileFacts {

  return { ...splitPath(item.path), bars: barsOf(item.lines) };
}

/** Elke map in de boom met de paden van alle bestanden erin, in één keer van onder naar boven verzameld. */
function foldersOf<T>(nodes: readonly TreeNode<FileItem<T>>[], into = new Map<TreeNode<FileItem<T>>, FolderItem>()): string[] {

  const paths: string[] = [];

  for (const node of nodes) {
    if (node.item !== null) {
      paths.push(node.item.path);
    } else {
      const inside = foldersOf(node.children, into);

      into.set(node, { key: node.key, paths: inside });
      paths.push(...inside);
    }
  }

  return paths;
}

/**
 * De bestandenlijst van de app (docs/ONTWIKKELEN.md, canvas D7 en D9): één component voor Changes,
 * Compare, History, Stash, Worktrees en de dossiers. Als lijst of als boom; de soort wijziging is een
 * gekleurd vlakje, een verwijderd bestand is doorgestreept, en deelt de hele boom één map dan staat
 * dat pad één keer bovenaan. Wat verschilt per plek, is een invoer: de acties per rij, het contextmenu
 * (een template van de pagina), en of er staafjes voor erbij en eraf staan.
 *
 * Toetsenbord: pijltjes kiezen een bestand; met acties staget of unstaget Enter of Spatie het, en
 * Delete draait het terug als dat kan.
 */
@Component({
  selector: 'app-files',
  imports: [Listbox, Option, Tree, TreeItem, TreeItemGroup, NgTemplateOutlet, CdkContextMenuTrigger, Icon],
  templateUrl: './files.html',
  styleUrl: './files.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  // Op de host en niet op de lijst: de focus staat op een optie, en de events bubbelen omhoog.
  host: { '(keydown)': 'onKeydown($event)', '(focusin)': 'onFocusIn($event)' },
})
export class Files<T = unknown> {

  readonly items = input.required<FileItem<T>[]>();
  readonly view = input<FileView>('list');
  /** Het pad van het gekozen bestand in deze lijst, of `null`. */
  readonly selected = input<string | null>(null);
  readonly busy = input(false);
  readonly label = input.required<string>();
  readonly actions = input<FileActions>('none');
  /** Of een rij ook terug te draaien is (↺ en Delete); alleen bij `stage`. */
  readonly discardable = input(false);
  /** Het contextmenu van een bestand; krijgt de bron van het bestand als `$implicit`. */
  readonly menu = input<TemplateRef<unknown> | null>(null);
  /** Het contextmenu van een map in de boom; krijgt een FolderItem als `$implicit`. */
  readonly folderMenu = input<TemplateRef<unknown> | null>(null);

  /** De gebruiker koos een bestand. */
  readonly selectFile = output<string>();
  /** Stagen (`stage`) of unstagen (`unstage`). */
  readonly toggleFiles = output<string[]>();
  /** Terugdraaien. */
  readonly discard = output<string[]>();

  protected readonly rendered = computed(() => this.items().slice(0, MAX_RENDERED));
  protected readonly hidden = computed(() => Math.max(0, this.items().length - MAX_RENDERED));
  protected readonly tree = computed(() => buildTree(this.rendered(), (item) => item.path));
  /**
   * De map die alle bestanden delen: staat de hele boom onder één map (de boom voegt mappen met één
   * kind al samen), dan staat dat pad één keer als regel boven de boom en beginnen de submappen daaronder.
   */
  protected readonly prefix = computed(() => {
    const tree = this.tree();

    return tree.length === 1 && tree[0].item === null && tree[0].children.some((child) => child.item === null) ? tree[0] : null;
  });
  protected readonly nodes = computed(() => this.prefix()?.children ?? this.tree());
  /**
   * Naam, map en staafjes per bestand, en de inhoud per map: eenmaal per lijst uitgerekend. Een klik of pijltoets tekent de rijen
   * opnieuw; zonder dit werd daarbij elk pad opnieuw gesplitst en elke map opnieuw tot op de bodem doorzocht.
   */
  private readonly facts = computed(() => new Map(this.rendered().map((item) => [item, factsOf(item)])));
  private readonly folders = computed(() => {
    const folders = new Map<TreeNode<FileItem<T>>, FolderItem>();

    foldersOf(this.tree(), folders);

    return folders;
  });
  protected readonly value = computed(() => {
    const selected = this.selected();

    return selected === null ? [] : [selected];
  });
  protected readonly canToggle = computed(() => this.actions() !== 'none');
  protected readonly canDiscard = computed(() => this.actions() === 'stage' && this.discardable());
  protected readonly toggleLabel = computed(() => (this.actions() === 'unstage' ? 'Unstage' : 'Stage'));
  protected readonly toggleIcon = computed(() => (this.actions() === 'unstage' ? 'minus' : 'plus'));
  protected readonly dirPrefix = DIR_PREFIX;

  constructor() {

    // Spatie vangt Aria zelf af (kiezen en typeahead) voordat hij bij de host bubbelt; daarom in de capture-fase.
    inject<ElementRef<HTMLElement>>(ElementRef).nativeElement.addEventListener('keydown', (event: KeyboardEvent) => this.onSpace(event), true);
  }

  protected onValueChange(value: string[]): void {

    this.choose(value[0]);
  }

  /**
   * De selectie volgt de focus: met pijltjes, klikken of Tab naar een bestand toont de diff ervan.
   * Ook een klik op een knop in een regel telt, want die knop zit in het bestand.
   */
  protected onFocusIn(event: FocusEvent): void {

    const item = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-path]') : null;

    this.choose(item?.dataset['path']);
  }

  protected onContextMenu(path: string): void {

    this.choose(path);
  }

  /** De map voor het menu van een map: zijn pad en de paden van alle bestanden erin. */
  protected folder(node: TreeNode<FileItem<T>>): FolderItem {

    return this.folders().get(node) ?? { key: node.key, paths: [] };
  }

  /** Naam, map en staafjes van een bestand. */
  protected factsOf(item: FileItem<T>): FileFacts {

    return this.facts().get(item) ?? factsOf(item);
  }

  protected onToggle(event: Event, item: FileItem<T>): void {

    event.stopPropagation();
    this.toggleFiles.emit([item.path]);
  }

  protected onDiscard(event: Event, item: FileItem<T>): void {

    event.stopPropagation();
    this.discard.emit([item.path]);
  }

  protected onKeydown(event: KeyboardEvent): void {

    const path = this.selected();

    if (path === null || this.busy()) {
      return;
    }

    if (event.key === 'Enter' && this.canToggle()) {
      this.toggleFiles.emit([path]);
      event.preventDefault();
    } else if (event.key === 'Delete' && this.canDiscard()) {
      this.discard.emit([path]);
      event.preventDefault();
    }
  }

  /** Spatie staget of unstaget het gekozen bestand, zoals Enter. */
  private onSpace(event: KeyboardEvent): void {

    const path = this.selected();

    if (event.key !== ' ' || path === null || this.busy() || !this.canToggle() || !(event.target instanceof Element) || event.target.closest('[data-path]') === null) {
      return;
    }

    event.preventDefault();
    event.stopPropagation();
    this.toggleFiles.emit([path]);
  }

  private choose(path: string | undefined): void {

    if (path !== undefined && !path.startsWith(DIR_PREFIX) && path !== this.selected()) {
      this.selectFile.emit(path);
    }
  }
}
