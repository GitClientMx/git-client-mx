import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { HistoryStore } from '../../core/state/history-store';
import { OperationStore } from '../../core/state/operation-store';
import { ChangeKind, HistoryQuery } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { Splitter } from '../../shared/ui/splitter';
import { AskClaude } from '../assistant/ask-claude';
import { StashRetry } from '../stash/stash-retry';
import { CommitDetailsView } from './commit-details';
import { CommitList } from './commit-list';
import { askReset } from './reset-dialog';

const LIST_HEIGHT_KEY = 'history-list-height';
const DETAILS_WIDTH_KEY = 'history-details-width';

/** Zo lang na de laatste toetsaanslag wordt er pas gezocht. */
const SEARCH_DELAY = 300;

type SearchField = keyof Pick<HistoryQuery, 'text' | 'author' | 'path'>;

/** Een commit waar het menu over gaat: uit de lijst of de details. */
interface MenuCommit {
  hash: string;
  parents: string[];
  subject: string;
}

/**
 * De weergave Historie: boven de commits met graph, onder de gekozen commit met zijn bestanden en
 * de diff van het gekozen bestand. Op een commit (rechtsklik, of Acties bij de details): een
 * branch of tag maken, cherry-pick, revert, checkout en reset.
 */
@Component({
  selector: 'app-history-page',
  imports: [CdkMenu, CdkMenuItem, CommitList, CommitDetailsView, DiffPanel, Icon, Splitter, AskClaude, StashRetry],
  templateUrl: './history-page.html',
  styleUrl: './history-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--list-height.px]': 'listHeight()',
    '[style.--details-width.px]': 'detailsWidth()',
  },
})
export class HistoryPage {

  protected readonly store = inject(HistoryStore);
  protected readonly branches = inject(BranchStore);
  protected readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly clipboard = inject(Clipboard);
  protected readonly navigation = inject(FileNavigation);

  protected readonly listHeight = signal(Number(read(LIST_HEIGHT_KEY)) || 360);
  protected readonly detailsWidth = signal(Number(read(DETAILS_WIDTH_KEY)) || 380);

  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly detailsErrorMessage = computed(() => {
    const error = this.store.detailsError();

    return error === null ? null : describeError(error);
  });
  protected readonly diffLabel = computed(() => this.store.selected()?.slice(0, 7) ?? '');

  /** Blame op deze commit kan niet voor een bestand dat de commit verwijderde. */
  protected readonly canBlameFile = computed(() => {
    const file = this.store.selectedFile();

    return file !== null && file.change !== ChangeKind.ChangeDeleted;
  });

  /** Het contextmenu van de diff: historie en blame van het gekozen bestand. */
  protected readonly diffMenu = computed<DiffMenuAction[][]>(() => {
    const file = this.store.selectedFile();
    const hash = this.store.selected() ?? '';

    if (file === null) {
      return [];
    }

    return [
      [
        { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(file.path) },
        { label: 'Blame', icon: 'blame', disabled: !this.canBlameFile(), run: () => void this.navigation.showBlame(file.path, hash) },
      ],
    ];
  });

  /** De gekozen commit, voor het menu. */
  protected readonly menuCommit = computed<MenuCommit | null>(() => {
    const hash = this.store.selected();

    return this.store.entries().find((entry) => entry.hash === hash) ?? this.store.details() ?? null;
  });
  protected readonly head = computed(() => this.changes.status()?.head ?? null);
  /** De branch die een actie verandert: de huidige, of HEAD als die los staat. */
  protected readonly branchLabel = computed(() => this.head()?.branch || 'HEAD');
  protected readonly actionsBusy = computed(() => this.branches.busy() || this.operations.busy() || this.operations.operation() !== null);
  /** De fout van de laatste actie uit het menu. */
  protected readonly actionError = computed(() => this.branches.actionError() ?? this.operations.error());
  protected readonly actionErrorMessage = computed(() => {
    const error = this.actionError();

    return error === null ? null : describeError(error);
  });

  private readonly timers = new Map<SearchField, ReturnType<typeof setTimeout>>();

  constructor() {

    this.store.activate();

    effect(() => write(LIST_HEIGHT_KEY, String(this.listHeight())));
    effect(() => write(DETAILS_WIDTH_KEY, String(this.detailsWidth())));

    inject(DestroyRef).onDestroy(() => this.timers.forEach((timer) => clearTimeout(timer)));
  }

  protected toggleAll(): void {

    this.store.setQuery({ all: !this.store.query().all });
  }

  /** Zoekt pas als er even niet getypt wordt, anders draait git bij elke letter. */
  protected onSearch(field: SearchField, event: Event): void {

    const value = (event.target as HTMLInputElement).value.trim();

    clearTimeout(this.timers.get(field));
    this.timers.set(
      field,
      setTimeout(() => this.store.setQuery({ [field]: value }), SEARCH_DELAY),
    );
  }

  protected select(hash: string): void {

    void this.store.select(hash);
  }

  protected loadMore(): void {

    void this.store.loadMore();
  }

  protected isMerge(commit: MenuCommit): boolean {

    return commit.parents.length > 1;
  }

  protected isHead(commit: MenuCommit): boolean {

    return commit.hash === this.head()?.commit;
  }

  protected dismissActionError(): void {

    this.branches.dismissActionError();
    this.operations.dismissError();
  }

  protected async createBranch(commit: MenuCommit): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Create branch at ${commit.hash.slice(0, 7)}`,
      label: 'Name',
      confirm: 'Create',
      checkbox: { label: 'Switch to the new branch', value: true },
    });

    if (answer !== null) {
      await this.branches.create(answer.value.trim(), commit.hash, answer.checked);
    }
  }

  protected async createTag(commit: MenuCommit): Promise<void> {

    const answer = await prompt(this.dialog, { title: `Create tag at ${commit.hash.slice(0, 7)}`, label: 'Name', confirm: 'Create', hint: 'For example v1.2.0.' });

    if (answer !== null) {
      await this.branches.createTag(answer.value.trim(), commit.hash);
    }
  }

  protected async cherryPick(commit: MenuCommit): Promise<void> {

    if ((await this.operations.cherryPick(commit.hash)) === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async revert(commit: MenuCommit): Promise<void> {

    if ((await this.operations.revert(commit.hash)) === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async checkout(commit: MenuCommit): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Check out ${commit.hash.slice(0, 7)}?`,
      message: 'HEAD will be detached, not on a branch. To keep working here, create a branch at this commit.',
      confirm: 'Check out',
    });

    if (ok) {
      await this.branches.checkoutCommit(commit.hash);
    }
  }

  protected async reset(commit: MenuCommit): Promise<void> {

    const mode = await askReset(this.dialog, { branch: this.branchLabel(), commit: `${commit.hash.slice(0, 7)} "${commit.subject}"` });

    if (mode !== null) {
      await this.branches.resetTo(commit.hash, mode);
    }
  }

  protected copyHash(commit: MenuCommit): void {

    this.clipboard.copy(commit.hash);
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
