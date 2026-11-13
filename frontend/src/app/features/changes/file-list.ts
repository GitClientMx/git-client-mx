import { Listbox, Option } from '@angular/aria/listbox';
import { Tree, TreeItem, TreeItemGroup } from '@angular/aria/tree';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { Area } from '../../core/state/changes-store';
import { ChangeKind, ConflictKind, FileStatus } from '../../core/wails/backend';
import { buildTree, splitPath } from '../../shared/paths';

/** Als lijst of als mappenboom. */
export type FileView = 'list' | 'tree';

/** Prefix voor de waarde van een map in de boom, zodat die nooit gelijk is aan een bestandspad. */
const DIR_PREFIX = '\u0000dir:';

/** Hoeveel bestanden er hoogstens getekend worden; daarboven wordt de lijst traag. */
export const MAX_RENDERED = 2000;

interface Badge {
  letter: string;
  title: string;
  tone: 'modified' | 'added' | 'deleted' | 'renamed' | 'conflict';
}

/**
 * Eén lijst gewijzigde bestanden (gestaged, ongestaged of conflicten), als lijst of als boom.
 *
 * Toetsenbord: pijltjes kiezen een bestand, Enter staget of unstaget het, Delete gooit de
 * wijzigingen weg (alleen in de ongestagede lijst).
 */
@Component({
  selector: 'app-file-list',
  imports: [Listbox, Option, Tree, TreeItem, TreeItemGroup, NgTemplateOutlet],
  templateUrl: './file-list.html',
  styleUrl: './file-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  // Op de host en niet op de lijst: de focus staat op een optie, en de events bubbelen omhoog.
  host: { '(keydown)': 'onKeydown($event)', '(focusin)': 'onFocusIn($event)' },
})
export class FileList {

  readonly files = input.required<FileStatus[]>();
  readonly area = input.required<Area>();
  readonly view = input<FileView>('list');
  /** Het pad van het geselecteerde bestand in deze lijst, of `null`. */
  readonly selected = input<string | null>(null);
  readonly busy = input(false);
  readonly label = input.required<string>();

  /** De gebruiker koos een bestand. */
  readonly selectFile = output<string>();
  /** Stagen (ongestaged) of unstagen (gestaged). */
  readonly toggleStaged = output<string[]>();
  /** Wijzigingen weggooien; alleen in de ongestagede lijst. */
  readonly discard = output<string[]>();

  protected readonly rendered = computed(() => this.files().slice(0, MAX_RENDERED));
  protected readonly hidden = computed(() => Math.max(0, this.files().length - MAX_RENDERED));
  protected readonly tree = computed(() => buildTree(this.rendered(), (file) => file.path));
  protected readonly value = computed(() => {
    const selected = this.selected();

    return selected === null ? [] : [selected];
  });
  protected readonly toggleLabel = computed(() => (this.area() === 'staged' ? 'Unstagen' : 'Stagen'));
  protected readonly toggleIcon = computed(() => (this.area() === 'staged' ? '−' : '+'));
  protected readonly canDiscard = computed(() => this.area() === 'unstaged');
  protected readonly canToggle = computed(() => this.area() !== 'conflicted');
  protected readonly dirPrefix = DIR_PREFIX;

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

  private choose(path: string | undefined): void {

    if (path !== undefined && !path.startsWith(DIR_PREFIX) && path !== this.selected()) {
      this.selectFile.emit(path);
    }
  }

  protected onKeydown(event: KeyboardEvent): void {

    const path = this.selected();

    if (path === null || this.busy()) {
      return;
    }

    if (event.key === 'Enter' && this.canToggle()) {
      this.toggleStaged.emit([path]);
      event.preventDefault();
    } else if (event.key === 'Delete' && this.canDiscard()) {
      this.discard.emit([path]);
      event.preventDefault();
    }
  }

  protected onToggle(event: Event, file: FileStatus): void {

    event.stopPropagation();
    this.toggleStaged.emit([file.path]);
  }

  protected onDiscard(event: Event, file: FileStatus): void {

    event.stopPropagation();
    this.discard.emit([file.path]);
  }

  protected name(file: FileStatus): string {

    return splitPath(file.path).name;
  }

  protected dir(file: FileStatus): string {

    return splitPath(file.path).dir;
  }

  protected badge(file: FileStatus): Badge {

    if (file.conflict !== ConflictKind.ConflictNone) {
      return { letter: '!', title: 'Conflict', tone: 'conflict' };
    }

    const kind = this.area() === 'staged' ? file.staged : file.unstaged;

    switch (kind) {
      case ChangeKind.ChangeAdded:
        return { letter: 'A', title: 'Nieuw', tone: 'added' };
      case ChangeKind.ChangeUntracked:
        return { letter: 'U', title: 'Niet gevolgd', tone: 'added' };
      case ChangeKind.ChangeDeleted:
        return { letter: 'D', title: 'Verwijderd', tone: 'deleted' };
      case ChangeKind.ChangeRenamed:
        return { letter: 'R', title: `Hernoemd van ${file.origPath}`, tone: 'renamed' };
      case ChangeKind.ChangeCopied:
        return { letter: 'C', title: `Gekopieerd van ${file.origPath}`, tone: 'renamed' };
      case ChangeKind.ChangeTypeChange:
        return { letter: 'T', title: 'Soort bestand gewijzigd', tone: 'modified' };
      default:
        return { letter: 'M', title: 'Gewijzigd', tone: 'modified' };
    }
  }
}
