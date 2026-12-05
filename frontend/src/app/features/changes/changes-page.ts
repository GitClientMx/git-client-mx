import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ChangesStore, LineAction } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { LfsLockStore } from '../../core/state/lfs-lock-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { ChangeKind, SubmoduleState } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { DiffToolActions, diffSide } from '../../shared/diff/diff-tool-actions';
import { DiffLines } from '../../shared/diff/diff-rows';
import { HunkAction, LineToggle } from '../../shared/diff/diff-viewer';
import { DiffSources, lineHistoryActions } from '../../shared/diff/line-history';
import { StructureScope } from '../../shared/diff/structure';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { CommitPanel } from './commit-panel';
import { ConflictPanel } from './conflict-panel';
import { ChangeGroups } from './change-groups';
import { historyPath } from './file-list';
import { AskClaude } from '../assistant/ask-claude';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { HotspotHint } from '../history/hotspot-hint';
import { LfsLockList } from '../submodules/lfs-lock-list';
import { lockFileWithPrompt } from '../submodules/lfs-lock-dialog';
import { LfsNotice } from '../submodules/lfs-notice';
import { openLfsPatterns } from '../submodules/lfs-patterns-dialog';
import { SubmoduleList } from '../submodules/submodule-list';
import { addSubmoduleWithDialog } from '../submodules/add-submodule-dialog';
import { stashLines } from '../stash/stash-dialog';
import { readStored, writeStored } from '../../shared/storage';

const LIST_WIDTH_KEY = 'changes-list-width';

/**
 * De weergave Wijzigingen: links de gewijzigde bestanden en het commitpaneel, rechts de diff van
 * het gekozen bestand.
 *
 * Heeft de repository submodules, dan staan die als eigen groep onder de bestanden, met Initialize,
 * Update en Open as tab: daar zie je ze naast de wijziging die een submodule in de lijst geeft. Een
 * gewijzigde submodule in de lijst toont rechts de commit ervoor en erna, met dezelfde knoppen.
 */
@Component({
  selector: 'app-changes-page',
  imports: [
    ErrorBanner,
    HotspotHint,
    PluralPipe,
    ChangeGroups,
    CommitPanel,
    ConflictPanel,
    DiffPanel,
    Splitter,
    Icon,
    AskClaude,
    LfsLockList,
    LfsNotice,
    SubmoduleList,
  ],
  templateUrl: './changes-page.html',
  styleUrl: './changes-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--list-width.px]': 'listWidth()' },
})
export class ChangesPage {

  protected readonly store = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  protected readonly navigation = inject(FileNavigation);
  private readonly diffTool = inject(DiffToolActions);
  protected readonly submodules = inject(SubmoduleStore);
  protected readonly lfsLocks = inject(LfsLockStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly stash = inject(StashStore);

  protected readonly listWidth = signal(Number(readStored(LIST_WIDTH_KEY)) || 340);

  /** De repository gebruikt Git LFS en git-lfs is er: dan zijn er locks, en toont de pagina ze. */
  protected readonly lfsLocksAvailable = this.submodules.lfsAvailable;

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionErrorMessage = errorText(this.store.actionError);
  /** De kop boven de diff: het pad, bij een hernoeming met het oude pad erbij. */
  protected readonly diffTitle = computed(() => {
    const file = this.store.selectedFile();
    const selection = this.store.selection();

    if (file === null || selection === null) {
      return null;
    }

    // Een wijziging in de werkmap is het gewone geval en krijgt geen label; gestaged of een
    // conflict wel, want dan is het een andere versie van het bestand.
    const where = { staged: 'Staged', unstaged: '', conflicted: 'Conflict' }[selection.area];

    return { path: file.path, origPath: selection.area === 'staged' ? file.origPath : '', where };
  });

  /** De structuurweergave kijkt naar de gestagede of de ongestagede wijzigingen, net als de diff; bij een conflict is er niets. */
  protected readonly structureScope = computed<StructureScope | null>(() => {
    const area = this.store.selection()?.area;

    return area === undefined || area === 'conflicted' ? null : { kind: 'worktree', staged: area === 'staged' };
  });

  /** Losse regels stashen kan alleen bij ongestagede wijzigingen in een bestaand, gevolgd bestand. */
  protected readonly linesStashable = computed(
    () => this.store.linesSelectable() && this.store.selection()?.area === 'unstaged' && this.store.selectedFile()?.unstaged === ChangeKind.ChangeModified,
  );

  /** De knoppen per hunk: wat er met de wijzigingen van die hunk kan. */
  protected readonly hunkActions = computed<HunkAction[]>(() => {
    if (!this.store.linesSelectable()) {
      return [];
    }

    return this.store.selection()?.area === 'staged'
      ? [{ id: 'unstage', label: 'Unstage hunk', icon: 'minus' }]
      : [
          { id: 'stage', label: 'Stage hunk', icon: 'plus' },
          { id: 'discard', label: 'Discard hunk', icon: 'undo' },
          ...(this.linesStashable() ? [{ id: 'stash', label: 'Stash hunk…', icon: 'stash' } as const] : []),
        ];
  });
  /** De bestanden van de wijziging, voor het label bij hotspots; alleen een andere lijst telt als verandering. */
  protected readonly changePaths = computed(() => [...new Set([...this.store.staged(), ...this.store.unstaged()].map((file) => file.path))], {
    equal: (a, b) => a.join('\0') === b.join('\0'),
  });
  protected readonly lineCount = computed(() => this.store.lines().size);
  protected readonly stagedArea = computed(() => this.store.selection()?.area === 'staged');

  /** Historie en blame alleen voor een bestand dat er in HEAD al was. */
  protected readonly fileWithHistory = computed(() => {
    const file = this.store.selectedFile();

    return file === null ? null : historyPath(file);
  });

  /** Het contextmenu van de diff: de gekozen regels, en historie en blame van het bestand. */
  protected readonly diffMenu = computed<DiffMenuAction[][]>(() => {
    const busy = this.store.busy();
    const lines: DiffMenuAction[] = [];

    if (this.lineCount() > 0) {
      if (this.stagedArea()) {
        lines.push({ label: 'Unstage selected lines', icon: 'minus', disabled: busy, run: () => void this.applyLines('unstage') });
      } else {
        lines.push({ label: 'Stage selected lines', icon: 'plus', disabled: busy, run: () => void this.applyLines('stage') });
        lines.push({ label: 'Discard selected lines', icon: 'undo', disabled: busy, run: () => void this.applyLines('discard') });

        if (this.linesStashable()) {
          lines.push({ label: 'Stash selected lines…', icon: 'stash', disabled: busy, run: () => void this.stashLines() });
        }
      }

      lines.push({ label: 'Clear selection', icon: 'close', run: () => this.store.clearLines() });
    }

    const path = this.fileWithHistory();
    const file: DiffMenuAction[] = path === null ? [] : [
      { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(path) },
      { label: 'Blame', icon: 'blame', run: () => void this.navigation.showBlame(path) },
    ];

    // Gestaged: HEAD tegen de index. Ongestaged: de index tegen de werkmap.
    const selected = this.store.selectedFile();
    const sides = selected === null
      ? null
      : this.stagedArea()
        ? { old: diffSide('HEAD', selected.origPath || selected.path), new: diffSide(':', selected.path) }
        : { old: diffSide(':', selected.path), new: diffSide('', selected.path) };

    return [lines, file, this.diffTool.action(sides)];
  });

  /**
   * "History of these lines" in de diff. Gestaged is de oude kant HEAD (de nieuwe is de index,
   * zonder geschiedenis); ongestaged is de nieuwe kant de werkmap, die de backend naar HEAD
   * omrekent. De oude kant is daar de index: die is HEAD als er van dit bestand niets gestaged is,
   * en anders rekent de backend de regels van de index om naar HEAD (`indexLinesAtHead`), zodat ook een
   * verwijderde regel zijn geschiedenis heeft. Een nieuw bestand heeft nog geen geschiedenis.
   */
  protected readonly diffLineMenu = computed(() => {
    const file = this.store.selectedFile();
    const path = this.fileWithHistory();
    const head = this.store.status()?.head.commit ?? '';

    if (file === null || path === null || head === '') {
      return null;
    }

    const atHead = { path, rev: head };
    const sources: DiffSources = this.stagedArea()
      ? { old: atHead, new: null, fn: atHead }
      : {
          old: file.staged === ChangeKind.ChangeNone ? atHead : { ...atHead, resolve: (range) => this.store.indexLinesAtHead(path, range) },
          new: { path: file.path, rev: '' },
          fn: { path: file.path, rev: '' },
        };

    return (lines: DiffLines): DiffMenuAction[] => lineHistoryActions(lines, sources, this.navigation);
  });

  /** De submodule van het gekozen bestand, als dat er een is. */
  protected readonly selectedSubmodule = computed(() => {
    const file = this.store.selectedFile();

    return file?.submodule ? (this.submodules.list().find((module) => module.path === file.path) ?? null) : null;
  });

  /** Update boven de diff: alleen voor een submodule in de werkmap die op een andere commit staat. */
  protected readonly canUpdateSelected = computed(
    () => this.store.selection()?.area === 'unstaged' && this.selectedSubmodule()?.state === SubmoduleState.SubmoduleDifferent,
  );

  /**
   * Update all: als er iets op te halen of bij te werken is, en geen adres dat de app weigert (dan
   * weigert de backend ze allemaal).
   */
  protected readonly canUpdateSubmodules = computed(() => {
    const list = this.submodules.list();
    const pending = list.some((module) => module.state === SubmoduleState.SubmoduleUninitialized || module.state === SubmoduleState.SubmoduleDifferent);

    return pending && !this.submodules.busy() && list.every((module) => module.unsafeUrl === '');
  });

  /**
   * Een submodule met alleen nieuwe bestanden erin heeft geen diff: git vergelijkt alleen commits.
   * Dan een uitleg in plaats van "No content changes".
   */
  protected readonly submoduleNotice = computed(() => {
    const file = this.store.selectedFile();
    const diff = this.store.diff();

    if (file === null || !file.submodule || !file.submoduleUntracked || diff === null || diff.submodule !== null || this.store.diffLoading()) {
      return null;
    }

    return 'The submodule has new files that are not committed in it yet. Open it as a tab to see and commit them.';
  });

  constructor() {

    effect(() => writeStored(LIST_WIDTH_KEY, String(this.listWidth())));

    // De sloten vragen git-lfs en een server: pas als de repository LFS gebruikt, en met de root erbij,
    // zodat de sloten van een andere repository nooit blijven staan.
    effect(() => {
      const root = this.repositories.repository()?.root ?? null;

      if (this.lfsLocksAvailable()) {
        untracked(() => this.lfsLocks.activate(root));
      }
    });
  }

  /** Vraagt om een bestand en legt er een slot op. */
  protected async lockFile(): Promise<void> {

    await lockFileWithPrompt(this.dialog, this.lfsLocks);
  }

  protected lfsPatterns(): void {

    openLfsPatterns(this.dialog);
  }

  protected addSubmodule(): void {

    void addSubmoduleWithDialog(this.dialog, this.submodules);
  }

  /** Haalt submodules op en zet ze op de vastgelegde commit; een lege lijst is allemaal. */
  protected updateSubmodules(paths: string[]): void {

    void this.submodules.update(paths);
  }

  protected toggleLine(toggle: LineToggle): void {

    this.store.toggleLine(toggle.key, toggle.extend);
  }

  protected onHunkAction(event: { hunk: number; action: string }): void {

    if (event.action === 'stash') {
      void this.stashLines(event.hunk);

      return;
    }

    void this.applyLines(event.action as LineAction, event.hunk);
  }

  /** Bergt de gekozen regels op, of met `hunk` die hele hunk. */
  protected async stashLines(hunk?: number): Promise<void> {

    const file = this.store.selectedFile();
    const selection = this.store.lineSelection(hunk);

    if (file === null || selection.length === 0) {
      return;
    }

    if (await stashLines(this.dialog, this.stash, this.store, file.path, selection)) {
      this.store.clearLines();
    }
  }

  /** Voert een actie uit op de gekozen regels, of met `hunk` op een hele hunk. Weggooien vraagt eerst. */
  protected async applyLines(action: LineAction, hunk?: number): Promise<void> {

    if (action === 'discard') {
      const what = hunk === undefined ? (this.lineCount() === 1 ? 'this line' : `these ${this.lineCount()} lines`) : 'this hunk';
      const ok = await confirm(this.dialog, {
        title: 'Discard lines?',
        message: `The changes in ${what} will be lost.\nThe current version of the file is moved to the trash first, so a mistake can be undone.`,
        confirm: 'Discard',
        danger: true,
      });

      if (!ok) {
        return;
      }
    }

    await this.store.applyLines(action, hunk);
  }
}
