import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';

import { Area, ChangesStore } from '../../core/state/changes-store';
import { describeError } from '../../core/wails/error-messages';
import { DiffMode, DiffViewer } from '../../shared/diff/diff-viewer';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Splitter } from '../../shared/ui/splitter';
import { CommitPanel } from './commit-panel';
import { FileList, FileView } from './file-list';

const LIST_WIDTH_KEY = 'changes-list-width';
const VIEW_KEY = 'changes-view';
const DIFF_MODE_KEY = 'changes-diff-mode';

/**
 * De weergave Wijzigingen: links de gewijzigde bestanden en het commitpaneel, rechts de diff van
 * het gekozen bestand.
 */
@Component({
  selector: 'app-changes-page',
  imports: [FileList, CommitPanel, DiffViewer, Splitter],
  templateUrl: './changes-page.html',
  styleUrl: './changes-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--list-width.px]': 'listWidth()' },
})
export class ChangesPage {

  protected readonly store = inject(ChangesStore);
  private readonly dialog = inject(Dialog);

  protected readonly listWidth = signal(Number(read(LIST_WIDTH_KEY)) || 340);
  protected readonly view = signal<FileView>(read(VIEW_KEY) === 'tree' ? 'tree' : 'list');
  protected readonly diffMode = signal<DiffMode>(read(DIFF_MODE_KEY) === 'split' ? 'split' : 'unified');

  protected readonly hasChanges = computed(() => (this.store.status()?.files.length ?? 0) > 0);
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly actionErrorMessage = computed(() => {
    const error = this.store.actionError();

    return error === null ? null : describeError(error);
  });
  protected readonly diffErrorMessage = computed(() => {
    const error = this.store.diffError();

    return error === null ? null : describeError(error);
  });

  /** De kop boven de diff: het pad, bij een hernoeming met het oude pad erbij. */
  protected readonly diffTitle = computed(() => {
    const file = this.store.selectedFile();
    const selection = this.store.selection();

    if (file === null || selection === null) {
      return null;
    }

    const where = { staged: 'Gestaged', unstaged: 'Werkmap', conflicted: 'Conflict' }[selection.area];

    return { path: file.path, origPath: selection.area === 'staged' ? file.origPath : '', where };
  });

  constructor() {

    effect(() => write(LIST_WIDTH_KEY, String(this.listWidth())));
    effect(() => write(VIEW_KEY, this.view()));
    effect(() => write(DIFF_MODE_KEY, this.diffMode()));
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
