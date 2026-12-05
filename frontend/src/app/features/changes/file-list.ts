import { CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';

import { Area } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { ChangeKind, ConflictKind, FileStatus } from '../../core/wails/backend';
import { CONFLICT_BADGE, FileBadge, fileBadge } from '../../shared/file-badge';
import { FileItem, Files, FileView } from '../../shared/files/files';
import { Icon } from '../../shared/ui/icon';
import { CopyText } from '../../shared/ui/copy-text';

export type { FileView } from '../../shared/files/files';
export { MAX_RENDERED } from '../../shared/files/files';

/**
 * Het pad waarop historie en blame van een gewijzigd bestand te vinden zijn: bij een hernoeming het
 * oude pad. `null` voor een bestand dat er in HEAD nog niet was, en voor een submodule (die heeft
 * geen regels om te blamen; Changes toont er Update en Open as tab).
 */
export function historyPath(file: FileStatus): string | null {

  if (file.unstaged === ChangeKind.ChangeUntracked || file.staged === ChangeKind.ChangeAdded || file.submodule) {
    return null;
  }

  return file.origPath || file.path;
}

/**
 * Eén lijst gewijzigde bestanden van Changes (gestaged, ongestaged of conflicten): de gedeelde
 * bestandenlijst (shared/files) met stagen en terugdraaien, en het contextmenu van Changes.
 *
 * Toetsenbord: pijltjes kiezen een bestand, Enter of Spatie staget of unstaget het, Delete gooit de
 * wijzigingen weg (alleen in de ongestagede lijst). Een rechtsklik op een bestand of een map
 * opent een menu met dezelfde acties, plus historie, blame en het pad kopiëren.
 */
@Component({
  selector: 'app-file-list',
  imports: [Files, CdkMenu, CdkMenuItem, Icon],
  templateUrl: './file-list.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { style: 'display: block' },
})
export class FileList {

  readonly files = input.required<FileStatus[]>();
  readonly area = input.required<Area>();
  readonly view = input<FileView>('list');
  /** Het pad van het geselecteerde bestand in deze lijst, of `null`. */
  readonly selected = input<string | null>(null);
  readonly busy = input(false);
  /** Of stashen nu kan: niet bij conflicten of terwijl een stash-actie loopt. */
  readonly canStash = input(false);
  readonly label = input.required<string>();

  /** De gebruiker koos een bestand. */
  readonly selectFile = output<string>();
  /** Stagen (ongestaged) of unstagen (gestaged). */
  readonly toggleStaged = output<string[]>();
  /** Wijzigingen weggooien; alleen in de ongestagede lijst. */
  readonly discard = output<string[]>();
  /** Deze bestanden opbergen in een stash. */
  readonly stash = output<string[]>();
  /** De gebruiker wil dit bestand negeren (.gitignore). */
  readonly ignore = output<string>();
  /** De gebruiker wil dat git de lokale wijzigingen in dit bestand negeert (skip-worktree). */
  readonly skip = output<string>();
  /** De repository gebruikt Git LFS en git-lfs is er. */
  readonly canTrackLfs = input(false);
  /** De gebruiker wil dit bestand, of bestanden zoals dit, in Git LFS. */
  readonly trackLfs = output<string>();

  protected readonly navigation = inject(FileNavigation);
  protected readonly copyText = inject(CopyText);
  protected readonly historyPath = historyPath;
  protected readonly modified = ChangeKind.ChangeModified;

  protected readonly items = computed<FileItem<FileStatus>[]>(() =>
    this.files().map((file) => ({
      path: file.path,
      origPath: file.origPath,
      badge: this.badge(file),
      tag: file.submodule ? 'submodule' : '',
      tagTitle: file.submodule ? this.submoduleTitle(file) : '',
      source: file,
    })),
  );
  protected readonly actions = computed(() => ({ staged: 'unstage', unstaged: 'stage', conflicted: 'none' } as const)[this.area()]);
  protected readonly toggleLabel = computed(() => (this.area() === 'staged' ? 'Unstage' : 'Stage'));
  protected readonly canDiscard = computed(() => this.area() === 'unstaged');
  protected readonly canToggle = computed(() => this.area() !== 'conflicted');

  /** Wat er met een submodule aan de hand is, voor de tooltip bij "submodule". */
  private submoduleTitle(file: FileStatus): string {

    const what = [
      file.submoduleCommit ? 'on a different commit' : '',
      file.submoduleModified ? 'changed files' : '',
      file.submoduleUntracked ? 'new files' : '',
    ].filter((part) => part !== '');

    return what.length === 0 ? 'Submodule' : `Submodule: ${what.join(', ')}`;
  }

  private badge(file: FileStatus): FileBadge {

    if (file.conflict !== ConflictKind.ConflictNone) {
      return CONFLICT_BADGE;
    }

    return fileBadge(this.area() === 'staged' ? file.staged : file.unstaged, file.origPath);
  }
}
