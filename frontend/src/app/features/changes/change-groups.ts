import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';

import { Area, ChangesStore } from '../../core/state/changes-store';
import { StashStore } from '../../core/state/stash-store';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { PatchActions, stagedPatch } from '../patches/patch-actions';
import { stashChanges, stashFiles } from '../stash/stash-dialog';
import { openLfsPatterns } from '../submodules/lfs-patterns-dialog';
import { FileList, FileView } from './file-list';
import { askIgnore } from './ignore-dialog';
import { readStored, writeStored } from '../../shared/storage';

const VIEW_KEY = 'changes-view';

/**
 * De gewijzigde bestanden van de werkmap in groepen (docs/ONTWIKKELEN.md, De bestandenlijst; canvas
 * D7): een rustige werkbalk (List / Tree, één regel samenvatting, Park… en verversen), en daaronder de
 * groepen Conflicts, In the commit en Changes, elk met een klein label, een teller en hun knoppen
 * (Unstage all, Discard all…, Stage all). Staat in Changes en in vlak 2 van het Your work-dossier,
 * zodat die er hetzelfde uitzien en hetzelfde doen.
 *
 * Wat een pagina erbij wil, komt via content: meldingen onder de werkbalk (`[changeNotices]`), en
 * eigen groepen onder de bestanden (de rest), zoals de submodules en de LFS-sloten van Changes. Die
 * gebruiken de klassen `change-group` uit styles/_change-groups.scss.
 */
@Component({
  selector: 'app-change-groups',
  imports: [FileList, Icon, CdkContextMenuTrigger, CdkMenu, CdkMenuItem],
  templateUrl: './change-groups.html',
  styleUrl: './change-groups.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ChangeGroups {

  /** Park… in de werkbalk; het dossier heeft die knop al in zijn beslissing. */
  readonly park = input(true);

  protected readonly store = inject(ChangesStore);
  protected readonly stash = inject(StashStore);
  protected readonly patches = inject(PatchActions);
  protected readonly stagedPatch = stagedPatch;
  protected readonly submodules = inject(SubmoduleStore);
  private readonly dialog = inject(Dialog);

  /** List of Tree; dezelfde keuze in Changes en in het dossier. */
  protected readonly view = signal<FileView>(readStored(VIEW_KEY) === 'tree' ? 'tree' : 'list');

  protected readonly hasChanges = computed(() => (this.store.status()?.files.length ?? 0) > 0);

  /** Eén regel in de werkbalk: hoeveel bestanden, en hoeveel daarvan in de commit of met een conflict. */
  protected readonly summary = computed(() => {
    const total = this.store.status()?.files.length ?? 0;
    const conflicts = this.store.conflicted().length;

    if (total === 0) {
      return '';
    }

    return `${plural(total, 'file')} · ${conflicts > 0 ? plural(conflicts, 'conflict') : `${this.store.staged().length} in the commit`}`;
  });

  /** Opbergen kan met wijzigingen en zonder conflicten: git kan een conflict niet opbergen. */
  protected readonly canStash = computed(() => this.hasChanges() && this.store.conflicted().length === 0 && !this.stash.busy());

  constructor() {

    effect(() => writeStored(VIEW_KEY, this.view()));
  }

  /** Bergt de lokale wijzigingen op, na een vraag om een omschrijving. */
  protected stashChanges(): void {

    void stashChanges(this.dialog, this.stash, this.store);
  }

  /** Bergt alleen deze bestanden op. */
  protected stashSelection(paths: string[]): void {

    void stashFiles(this.dialog, this.stash, this.store, paths);
  }

  /** Bergt de bestanden van "In the commit" op; zo is elke selectie te maken door te stagen. */
  protected trackLfs(path: string): void {

    openLfsPatterns(this.dialog, path);
  }

  protected stashStaged(): void {

    this.stashSelection(this.store.staged().map((file) => file.path));
  }

  protected selected(area: Area): string | null {

    const selection = this.store.selection();

    return selection?.area === area ? selection.path : null;
  }

  protected select(area: Area, path: string): void {

    this.store.select({ path, area });
  }

  protected stage(paths: string[]): void {

    void this.store.stage(paths);
  }

  protected unstage(paths: string[]): void {

    void this.store.unstage(paths);
  }

  protected stageAll(): void {

    void this.store.stage(this.store.unstaged().map((f) => f.path));
  }

  protected unstageAll(): void {

    void this.store.unstage(this.store.staged().map((f) => f.path));
  }

  protected discardAll(): void {

    void this.discard(this.store.unstaged().map((f) => f.path));
  }

  /** Gooit de wijzigingen weg, na een vraag; de huidige versie gaat eerst naar de prullenbak. */
  protected async discard(paths: string[]): Promise<void> {

    const single = paths.length === 1;
    const message = single ? `The changes in ${paths[0]} will be lost.` : `The changes in ${paths.length} files will be lost.`;
    const ok = await confirm(this.dialog, {
      title: single ? 'Discard changes?' : `Discard changes in ${paths.length} files?`,
      message: `${message}\nThe current version is moved to the trash first, so a mistake can be undone.`,
      confirm: 'Discard',
      danger: true,
    });

    if (ok) {
      await this.store.discard(paths);
    }
  }

  /** Na bevestiging negeert git de lokale wijzigingen in `path`; terug via "Files with ignored changes". */
  protected async skipLocalChanges(path: string): Promise<void> {

    const agreed = await confirm(this.dialog, {
      title: 'Ignore local changes?',
      message:
        `Git stops showing and committing what you change in ${path} (skip-worktree). Only in this folder.\n\n` +
        'To undo it: "Files with ignored changes" in the command palette.',
      confirm: 'Ignore changes',
    });

    if (agreed) {
      await this.store.skipWorktree([path]);
    }
  }

  /**
   * Negeert een bestand: de dialoog laat het bereik kiezen (dit bestand, de extensie, de naam, de map), en de
   * regel komt onderaan .gitignore. Een bestand dat al gevolgd wordt, blijft gevolgd: dan biedt de app aan het uit
   * de index te halen (git rm --cached). Ongedaan maken zet .gitignore terug.
   */
  protected async ignore(path: string): Promise<void> {

    const options = await this.store.ignoreOptions(path);
    const scope = await askIgnore(this.dialog, path, options);

    if (scope === null) {
      return;
    }

    const result = await this.store.ignore(path, scope);

    if (result === null || result.tracked.length === 0) {
      return;
    }

    const list = result.tracked.slice(0, 8).join('\n') + (result.tracked.length > 8 ? `\n… and ${result.tracked.length - 8} more` : '');
    const stop = await confirm(this.dialog, {
      title: `${plural(result.tracked.length, 'file')} already tracked`,
      message:
        `"${result.pattern}" is in .gitignore, but git keeps tracking files it already tracks:\n${list}\n\n` +
        'Stop tracking them? They stay in your working tree; the removal is staged, so commit it to finish. Unstage brings the tracking back.',
      confirm: 'Stop tracking',
    });

    if (stop) {
      await this.store.stopTracking(result.tracked);
    }
  }
}
