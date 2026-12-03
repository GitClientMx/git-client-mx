import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, QueueItem, RoundDiffResult, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { RoundOutput } from '../review/round-diff';
import { attemptDuration, attemptReview, attemptSmells, attemptTests, statText } from './attempt-text';
import { queueState, smellLabel, smellLocation } from './merge-queue-text';
import { StateDot } from './state-dot';
import { WorktreeActions } from './worktree-actions';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText } from './worktree-text';
import { ChangedText } from '../../shared/ui/field-events';
import { CopyText } from '../../shared/ui/copy-text';

/**
 * De pogingen van één opdracht (Best-of-N) naast elkaar: per poging de commits en de diffstat,
 * hoe lang hij liep, zijn staat in de merge-wachtrij met de tests, het aantal testrondes, de
 * review en de agent-smells uit de proef-merge. De wachtrij test zonder te mergen; **Test all in
 * the merge queue** zet ze er allemaal in. **Pick this one** houdt er één en ruimt de andere op. **Compare** zet er twee naast elkaar
 * met `git range-diff` (nice 66): welke commits gelijk zijn, welke veranderden en wat daarin zat.
 */
@Component({
  selector: 'app-attempt-group',
  imports: [Icon, RoundOutput, StateDot, WorktreeStateLabel, ChangedText],
  templateUrl: './attempt-group.html',
  styleUrl: './attempt-group.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AttemptGroup {

  protected readonly store = inject(WorktreeStore);
  protected readonly queue = inject(MergeQueueStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly copyText = inject(CopyText);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  readonly group = input.required<WorktreeGroup>();

  protected readonly attempts = computed(() => this.store.attemptsOf(this.group()));
  /** Hoeveel pogingen er niet meer zijn, omdat iemand ze weghaalde. */
  protected readonly missing = computed(() => this.group().attempts - this.attempts().length);

  protected readonly plural = plural;
  protected readonly divergence = divergenceText;
  protected readonly stat = statText;
  protected readonly tests = attemptTests;
  protected readonly review = attemptReview;
  protected readonly smells = attemptSmells;
  protected readonly queueState = queueState;

  /** De twee pogingen die vergeleken worden (het pad van hun worktree), en de uitkomst. */
  protected readonly left = signal('');
  protected readonly right = signal('');
  protected readonly comparison = signal<RoundDiffResult | null>(null);
  protected readonly comparing = signal(false);
  /** De namen van de poging links en rechts zoals ze vergeleken zijn; de keuze kan daarna al veranderd zijn. */
  protected readonly compared = signal<[string, string]>(['', '']);
  protected readonly compareError = signal<string | null>(null);
  protected readonly canCompare = computed(() => {
    const [one, two] = [this.pick(this.left()), this.pick(this.right())];

    return one !== null && two !== null && one.path !== two.path && one.head !== '' && two.head !== '' && !this.comparing();
  });

  /** Vergelijkt de twee gekozen pogingen met `git range-diff`. */
  protected async compare(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const [one, two] = [this.pick(this.left()), this.pick(this.right())];

    if (root === undefined || one === null || two === null) {
      return;
    }

    this.comparing.set(true);
    this.compareError.set(null);

    try {
      this.comparison.set(await this.backend.compareTips(root, one.head, two.head));
      this.compared.set([one.name, two.name]);
    } catch (error) {
      this.comparison.set(null);
      this.compareError.set(describeCaught(error));
    } finally {
      this.comparing.set(false);
    }
  }

  /** Wat de vergelijking tegenover stond, in een zin. */
  protected compareNote(): string {

    const [one, two] = this.compared();

    return `${one} against ${two}.`;
  }

  private pick(path: string): WorktreeInfo | null {

    return this.attempts().find((attempt) => attempt.path === path) ?? null;
  }

  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }

  protected duration(worktree: WorktreeInfo): string {

    return attemptDuration(this.group().created, worktree, this.store.loadedAt());
  }

  /** Waar de smells staan, voor de tooltip: een regel per smell. */
  protected smellPlaces(item: QueueItem | null): string {

    return (item?.smells ?? []).map((smell) => `${smellLabel(smell)}: ${smellLocation(smell)}`).join('\n');
  }
}
