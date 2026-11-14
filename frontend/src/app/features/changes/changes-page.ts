import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';

import { Area, ChangesStore, LineAction } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { StashStore } from '../../core/state/stash-store';
import { ChangeKind } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { HunkAction, LineToggle } from '../../shared/diff/diff-viewer';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { CommitPanel } from './commit-panel';
import { ConflictPanel } from './conflict-panel';
import { FileList, FileView } from './file-list';
import { AskClaude } from '../assistant/ask-claude';
import { stashChanges } from '../stash/stash-dialog';

const LIST_WIDTH_KEY = 'changes-list-width';
const VIEW_KEY = 'changes-view';

/**
 * De weergave Wijzigingen: links de gewijzigde bestanden en het commitpaneel, rechts de diff van
 * het gekozen bestand.
 */
@Component({
  selector: 'app-changes-page',
  imports: [FileList, CommitPanel, ConflictPanel, DiffPanel, Splitter, Icon, AskClaude],
  templateUrl: './changes-page.html',
  styleUrl: './changes-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--list-width.px]': 'listWidth()' },
})
export class ChangesPage {

  protected readonly store = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  protected readonly stash = inject(StashStore);
  protected readonly navigation = inject(FileNavigation);

  protected readonly listWidth = signal(Number(read(LIST_WIDTH_KEY)) || 340);
  protected readonly view = signal<FileView>(read(VIEW_KEY) === 'tree' ? 'tree' : 'list');

  protected readonly hasChanges = computed(() => (this.store.status()?.files.length ?? 0) > 0);
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly actionErrorMessage = computed(() => {
    const error = this.store.actionError();

    return error === null ? null : describeError(error);
  });
  /** De kop boven de diff: het pad, bij een hernoeming met het oude pad erbij. */
  protected readonly diffTitle = computed(() => {
    const file = this.store.selectedFile();
    const selection = this.store.selection();

    if (file === null || selection === null) {
      return null;
    }

    // Een wijziging in de werkmap is het gewone geval en krijgt geen label; gestaged of een
    // conflict wel, want dan is het een andere versie van het bestand.
    const where = { staged: 'Gestaged', unstaged: '', conflicted: 'Conflict' }[selection.area];

    return { path: file.path, origPath: selection.area === 'staged' ? file.origPath : '', where };
  });

  /** De knoppen per hunk: wat er met de wijzigingen van die hunk kan. */
  protected readonly hunkActions = computed<HunkAction[]>(() => {
    if (!this.store.linesSelectable()) {
      return [];
    }

    return this.store.selection()?.area === 'staged'
      ? [{ id: 'unstage', label: 'Hunk unstagen' }]
      : [
          { id: 'stage', label: 'Hunk stagen' },
          { id: 'discard', label: 'Weggooien' },
        ];
  });
  protected readonly lineCount = computed(() => this.store.lines().size);
  protected readonly stagedArea = computed(() => this.store.selection()?.area === 'staged');

  /** Historie en blame alleen voor een bestand dat er in HEAD al was. */
  protected readonly fileWithHistory = computed(() => {
    const file = this.store.selectedFile();

    if (file === null || file.unstaged === ChangeKind.ChangeUntracked || file.staged === ChangeKind.ChangeAdded) {
      return null;
    }

    return file.origPath || file.path;
  });

  /** Opbergen kan met wijzigingen en zonder conflicten: git kan een conflict niet opbergen. */
  protected readonly canStash = computed(() => this.hasChanges() && this.store.conflicted().length === 0 && !this.stash.busy());

  constructor() {

    effect(() => write(LIST_WIDTH_KEY, String(this.listWidth())));
    effect(() => write(VIEW_KEY, this.view()));
  }

  /** Bergt de lokale wijzigingen op, na een vraag om een omschrijving. */
  protected stashChanges(): void {

    void stashChanges(this.dialog, this.stash, this.store);
  }

  protected selected(area: Area): string | null {

    const selection = this.store.selection();

    return selection?.area === area ? selection.path : null;
  }

  protected toggleLine(toggle: LineToggle): void {

    this.store.toggleLine(toggle.key, toggle.extend);
  }

  protected onHunkAction(event: { hunk: number; action: string }): void {

    void this.applyLines(event.action as LineAction, event.hunk);
  }

  /** Voert een actie uit op de gekozen regels, of met `hunk` op een hele hunk. Weggooien vraagt eerst. */
  protected async applyLines(action: LineAction, hunk?: number): Promise<void> {

    if (action === 'discard') {
      const what = hunk === undefined ? (this.lineCount() === 1 ? 'deze regel' : `deze ${this.lineCount()} regels`) : 'deze hunk';
      const ok = await confirm(this.dialog, {
        title: 'Regels weggooien?',
        message: `De wijzigingen in ${what} gaan verloren.\nDe huidige versie van het bestand gaat eerst naar de prullenbak, dus een vergissing is terug te halen.`,
        confirm: 'Weggooien',
        danger: true,
      });

      if (!ok) {
        return;
      }
    }

    await this.store.applyLines(action, hunk);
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

  protected async discard(paths: string[]): Promise<void> {

    const single = paths.length === 1;
    const message = single ? `De wijzigingen in ${paths[0]} gaan verloren.` : `De wijzigingen in ${paths.length} bestanden gaan verloren.`;
    const ok = await confirm(this.dialog, {
      title: single ? 'Wijzigingen weggooien?' : `Wijzigingen in ${paths.length} bestanden weggooien?`,
      message: `${message}\nDe huidige versie gaat eerst naar de prullenbak, dus een vergissing is terug te halen.`,
      confirm: 'Weggooien',
      danger: true,
    });

    if (ok) {
      await this.store.discard(paths);
    }
  }

  protected discardAll(): void {

    void this.discard(this.store.unstaged().map((f) => f.path));
  }
}

function read(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
