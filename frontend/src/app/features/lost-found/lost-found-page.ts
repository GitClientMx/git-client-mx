import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { LostFoundStore, LostFoundTab, MAX_REFLOG_ENTRIES, REFLOG_DAYS, reflogKey, reflogReason } from '../../core/state/lost-found-store';
import { OperationStore } from '../../core/state/operation-store';
import { ReflogEntry } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { Splitter } from '../../shared/ui/splitter';
import { CopyText } from '../../shared/ui/copy-text';
import { AskClaude } from '../assistant/ask-claude';
import { CommitDetailsView } from '../history/commit-details';
import { askReset } from '../history/reset-dialog';
import { StashRetry } from '../stash/stash-retry';
import { groupByDay } from './lost-found-days';
import { SnapshotsPanel } from './snapshots-panel';

/** De tabs bovenaan, met hun uitleg. */
const TABS: readonly { id: LostFoundTab; label: string; title: string }[] = [
  { id: 'reflog', label: 'Commits', title: 'Where HEAD and your branches pointed: commits that are on no branch anymore' },
  { id: 'snapshots', label: 'Saved work', title: 'Uncommitted work, untracked files included, saved before risky actions and every few minutes' },
];

/**
 * De weergave Lost & found: links de reflog van HEAD en de lokale branches (waar ze stonden,
 * wanneer en waarom), rechts de commit van de gekozen regel zoals in Historie. Commits die op geen
 * branch of tag meer staan, zijn gemarkeerd: die vindt alleen de reflog nog. Per regel een branch
 * daar maken (Restore as branch) of de huidige branch erheen zetten (Reset to here, met de uitleg
 * uit Historie en Ongedaan maken).
 *
 * Een eigen weergave en geen paneel bij Historie: de lijst gaat over stappen (een commit kan er vaak
 * in staan, en verloren commits staan juist niet in de log van Historie), en zo blijft Historie
 * zelf rustig.
 *
 * Een tweede tab toont het vangnet: snapshots van ongecommit werk (SnapshotsPanel). De reflog vindt
 * verloren commits terug, de snapshots wat nog niet gecommit was.
 */
@Component({
  selector: 'app-lost-found-page',
  imports: [AskClaude, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CommitDetailsView, DatePipe, DiffPanel, ErrorBanner, Icon, SnapshotsPanel, Splitter, StashRetry],
  templateUrl: './lost-found-page.html',
  styleUrl: './lost-found-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LostFoundPage {

  protected readonly store = inject(LostFoundStore);
  private readonly branches = inject(BranchStore);
  private readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  private readonly copier = inject(CopyText);

  protected readonly tabs = TABS;
  protected readonly days = REFLOG_DAYS;
  protected readonly maxEntries = MAX_REFLOG_ENTRIES;
  protected readonly key = reflogKey;
  protected readonly reason = reflogReason;
  protected readonly listWidth = signal(420);
  protected readonly detailsWidth = signal(340);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly detailsErrorMessage = errorText(this.store.detailsError);
  protected readonly head = computed(() => this.changes.status()?.head ?? null);
  /** De branch die een reset verzet: de huidige, of HEAD als die los staat. */
  protected readonly branchLabel = computed(() => this.head()?.branch || 'HEAD');
  protected readonly busy = computed(() => this.branches.busy() || this.operations.busy() || this.operations.operation() !== null);
  protected readonly actionError = this.branches.actionError;
  protected readonly actionErrorMessage = errorText(this.actionError);
  protected readonly selectedKey = computed(() => {
    const entry = this.store.selected();

    return entry === null ? null : reflogKey(entry);
  });
  protected readonly diffLabel = computed(() => this.store.details()?.hash.slice(0, 7) ?? '');
  /** De lijst per dag, met een kop erboven: "Today", "Yesterday" of een datum. */
  protected readonly entryDays = computed(() => groupByDay(this.store.shown(), (entry) => entry.time));
  /** Eén zin onder de tabs over wat de tab toont. */
  protected readonly lead = computed(() =>
    this.store.tab() === 'snapshots'
      ? 'Your uncommitted work, saved before risky actions and every few minutes. Restore puts the files back, and your current work is kept.'
      : 'Where HEAD and your branches have been. A commit that no branch holds anymore is marked Lost: restore it as a branch to keep it.',
  );
  /** Wat de beslissing onderaan zegt, voordat er iets gebeurt. */
  protected readonly decisionText = computed(() => {
    const entry = this.store.selected();

    if (entry === null) {
      return 'Choose a step to restore it or move the branch to it. Nothing changes until you do.';
    }

    return entry.lost ? 'Restoring puts this commit on a branch again, and git no longer cleans it up.' : 'Resetting can be undone like any other action.';
  });

  constructor() {

    this.store.activate();
  }

  /** Het getal bij een tab: de verloren commits. Saved work heeft er geen, want die laadt pas als je de tab opent. Nul laat het weg. */
  protected count(tab: LostFoundTab): number {

    return tab === 'reflog' ? this.store.lostCount() : 0;
  }

  /** Pijltjes, Home en End wisselen van tab, zoals in Instellingen. */
  protected onTabKey(event: KeyboardEvent): void {

    const index = TABS.findIndex((item) => item.id === this.store.tab());
    const target = { ArrowRight: index + 1, ArrowLeft: index - 1, Home: 0, End: TABS.length - 1 }[event.key];

    if (target === undefined) {
      return;
    }

    event.preventDefault();

    const next = TABS[(target + TABS.length) % TABS.length];

    this.store.tab.set(next.id);
    (event.currentTarget as HTMLElement).parentElement?.querySelector<HTMLElement>(`#lost-found-tab-${next.id}`)?.focus();
  }

  protected onRef(event: Event): void {

    this.store.setRef((event.target as HTMLSelectElement).value);
  }

  protected toggleOnlyLost(): void {

    this.store.setOnlyLost(!this.store.onlyLost());
  }

  /** Kiest een regel, maar niet opnieuw: dat zou de commit opnieuw laden. */
  protected choose(entry: ReflogEntry): void {

    if (reflogKey(entry) !== this.selectedKey()) {
      this.store.select(entry);
    }
  }

  /** De regel waar HEAD nu staat: daarheen resetten verandert niets. */
  protected isHead(entry: ReflogEntry): boolean {

    return entry.hash === this.head()?.commit;
  }

  protected refLabel(entry: ReflogEntry): string {

    if (entry.ref === 'HEAD') {

      return 'HEAD';
    }

    // De HEAD van een andere worktree heet "worktree agent-1": daar staan de commits van een agent
    // waarvan de branch weg is.
    return entry.ref.startsWith('worktree ') ? `HEAD of the ${entry.ref}` : `branch ${entry.ref}`;
  }

  /** Een nieuwe branch op de commit van deze regel, met een naam die de gebruiker kiest. */
  protected async restore(entry: ReflogEntry): Promise<void> {

    const short = entry.hash.slice(0, 7);
    const answer = await prompt(this.dialog, {
      title: `Restore ${short} as a branch`,
      label: 'Branch name',
      value: `restored-${short}`,
      confirm: 'Create branch',
      checkbox: { label: 'Switch to the new branch', value: false },
      hint: entry.lost ? 'The commit is then on a branch again, and git no longer cleans it up.' : undefined,
    });

    if (answer !== null) {
      await this.branches.create(answer.value.trim(), entry.hash, answer.checked);
    }
  }

  /** Zet de huidige branch op de commit van deze regel, met de uitleg en Ongedaan maken uit Historie. */
  protected async resetTo(entry: ReflogEntry): Promise<void> {

    const mode = await askReset(this.dialog, { branch: this.branchLabel(), commit: `${entry.hash.slice(0, 7)} "${entry.subject}"` });

    if (mode !== null) {
      await this.branches.resetTo(entry.hash, mode);
    }
  }

  protected copyHash(entry: ReflogEntry): void {

    this.copier.copy(entry.hash, 'the commit hash');
  }

  protected dismissActionError(): void {

    this.branches.dismissActionError();
  }
}
