import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { QueueFinding, QueueItem, QueueState } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { findingsText, queueState, testText } from './merge-queue-text';
import { StateDot } from './state-dot';
import { WorktreeActions } from './worktree-actions';

/**
 * De merge-wachtrij boven de lijst met worktrees: per branch een kaart met de proef-merge, de
 * tests en de review, en Merge zodra hij klaar is. Alleen als er iets in de rij staat.
 */
@Component({
  selector: 'app-merge-queue',
  imports: [Icon, StateDot],
  templateUrl: './merge-queue.html',
  styleUrl: './merge-queue.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeQueue {

  protected readonly queue = inject(MergeQueueStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly states = QueueState;
  protected readonly stateOf = queueState;
  protected readonly testText = testText;
  protected readonly findingsText = findingsText;
  /** De branch waarvan de uitvoer van de tests open staat. */
  protected readonly open = signal<string | null>(null);

  protected toggleOutput(item: QueueItem): void {

    this.open.update((path) => (path === item.path ? null : item.path));
  }

  /** De zwaarste bevindingen van Claude, hoogstens drie; de rest staat in het getal. */
  protected topFindings(item: QueueItem): QueueFinding[] {

    return (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info').slice(0, 3);
  }
}
