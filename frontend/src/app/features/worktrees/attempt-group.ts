import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { QueueItem, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { attemptDuration, attemptReview, attemptSmells, attemptTests, statText } from './attempt-text';
import { queueState, smellLabel, smellLocation } from './merge-queue-text';
import { StateDot } from './state-dot';
import { WorktreeActions } from './worktree-actions';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText, timeAgo } from './worktree-text';

/**
 * De pogingen van één opdracht (Best-of-N) naast elkaar: per poging de commits en de diffstat,
 * hoe lang hij liep, zijn staat in de merge-wachtrij met de tests, het aantal testrondes, de
 * review en de agent-smells uit de proef-merge. De wachtrij test zonder te mergen; **Test all in
 * the merge queue** zet ze er allemaal in. **Pick this one** houdt er één en ruimt de andere op.
 */
@Component({
  selector: 'app-attempt-group',
  imports: [Icon, StateDot, WorktreeStateLabel],
  templateUrl: './attempt-group.html',
  styleUrl: './attempt-group.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AttemptGroup {

  protected readonly store = inject(WorktreeStore);
  protected readonly queue = inject(MergeQueueStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly clipboard = inject(Clipboard);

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
