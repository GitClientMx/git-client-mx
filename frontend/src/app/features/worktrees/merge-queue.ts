import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { QueueFinding, QueueItem, QueueSmell, QueueState } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { findingsText, queueState, smellLabel, smellLocation, smellsText, testText, wslLabel } from './merge-queue-text';
import { StateDot } from './state-dot';
import { WorktreeActions } from './worktree-actions';

/**
 * De merge-wachtrij boven de lijst met worktrees: per branch een kaart met de proef-merge, de
 * tekenen dat de agent de lat lager legde, de tests en de review, en Merge zodra hij klaar is.
 * Alleen als er iets in de rij staat.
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
  protected readonly wslLabel = wslLabel;
  protected readonly findingsText = findingsText;
  protected readonly smellsText = smellsText;
  protected readonly smellLabel = smellLabel;
  protected readonly smellLocation = smellLocation;
  /** Zoveel smells toont een kaart; de rest op verzoek. */
  protected readonly shownSmells = 5;
  /** De branch waarvan de uitvoer van de tests open staat. */
  protected readonly open = signal<string | null>(null);
  /** De branches waarvan alle smells open staan. */
  protected readonly allSmells = signal<ReadonlySet<string>>(new Set());

  protected toggleOutput(item: QueueItem): void {

    this.open.update((path) => (path === item.path ? null : item.path));
  }

  protected toggleSmells(item: QueueItem): void {

    this.allSmells.update((paths) => {
      const next = new Set(paths);

      if (!next.delete(item.path)) {
        next.add(item.path);
      }

      return next;
    });
  }

  /** De smells die de kaart toont: de eerste paar, of alle als de gebruiker erom vroeg. */
  protected smellsOf(item: QueueItem): QueueSmell[] {

    return this.allSmells().has(item.path) ? item.smells : item.smells.slice(0, this.shownSmells);
  }

  /** De zwaarste bevindingen van Claude, hoogstens drie; de rest staat in het getal. */
  protected topFindings(item: QueueItem): QueueFinding[] {

    return (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info').slice(0, 3);
  }
}
