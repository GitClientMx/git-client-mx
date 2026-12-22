import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input } from '@angular/core';

import { AgentRoundStore } from '../../core/state/agent-round-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { AgentRound, Snapshot, SnapshotReason, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { roundAfter, roundResult, roundTone } from './build-strip-text';

/** Zoveel punten toont de tijdlijn; de oudere staan nog in Lost & found. */
const SHOWN = 8;

/**
 * De tijdlijn van een agent (ROADMAP 41): bij elke opdracht die hij in een terminal van de app kreeg,
 * maakte de app eerst een snapshot van zijn worktree. Rewind to here zet de bestanden terug op dat
 * punt, voor als de agent na een opdracht de verkeerde kant op ging. Commits draait het niet terug:
 * dat blijft Reset.
 */
@Component({
  selector: 'app-prompt-timeline',
  imports: [DatePipe],
  template: `
    @if (points().length > 0) {
      <section class="timeline" aria-label="Prompt timeline">
        <h3 class="timeline__title">Before each prompt</h3>
        <ol class="timeline__list">
          @for (point of points(); track point.hash) {
            <li class="timeline__point">
              <span class="timeline__time">{{ point.time | date: 'HH:mm' }}</span>
              <span class="timeline__prompt selectable" [title]="point.prompt">{{ point.prompt || '(no text)' }}</span>
              <span class="timeline__files">{{ point.fileCount === 0 ? 'clean' : plural(point.fileCount, 'file') }}</span>
              @if (after(point); as round) {
                <span class="timeline__result" [class]="'timeline__result timeline__result--' + tone(round)" title="How the tests went after this prompt">
                  {{ result(round) }}
                </span>
              } @else {
                <span class="timeline__result"></span>
              }
              <button
                type="button"
                class="button button--small"
                [disabled]="store.busy()"
                title="Put the files of this worktree back as they were before this prompt. Commits stay."
                (click)="rewind(point)"
              >
                Rewind to here…
              </button>
            </li>
          }
        </ol>
      </section>
    }
  `,
  styles: `
    .timeline {
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
    }

    .timeline__title {
      margin: 0 0 var(--space-1);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .timeline__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .timeline__point {
      display: grid;
      grid-template-columns: auto 1fr auto auto auto;
      align-items: center;
      gap: var(--space-2);
    }

    .timeline__time,
    .timeline__files {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      white-space: nowrap;
    }

    .timeline__result {
      font-size: var(--font-size-sm);
      white-space: nowrap;
    }

    .timeline__result--ok {
      color: var(--color-success);
    }

    .timeline__result--bad {
      color: var(--color-danger);
    }

    .timeline__result--muted,
    .timeline__result--busy {
      color: var(--color-text-muted);
    }

    .timeline__prompt {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PromptTimeline implements OnInit {

  protected readonly store = inject(SnapshotStore);
  private readonly rounds = inject(AgentRoundStore);
  private readonly dialog = inject(Dialog);

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly plural = plural;
  protected readonly result = roundResult;
  protected readonly tone = roundTone;

  /** De snapshots van vóór een opdracht aan deze agent, de nieuwste eerst. */
  protected readonly points = computed(() =>
    this.store
      .snapshots()
      .filter((snapshot) => snapshot.reason === SnapshotReason.SnapshotPrompt && sameFolder(snapshot.worktree, this.worktree().path))
      .slice(0, SHOWN),
  );

  ngOnInit(): void {

    this.store.activate();
    void this.rounds.load(this.worktree().path);
  }

  /** De ronde na de opdracht van `point` (115): hoe de tests daarna afliepen. */
  protected after(point: Snapshot): AgentRound | null {

    return roundAfter(this.rounds.rounds(this.worktree().path), point.hash);
  }

  protected async rewind(point: Snapshot): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Rewind to before this prompt?',
      message:
        `"${point.prompt || 'this prompt'}"\n\n` +
        'The files of this worktree go back to how they were just before it: what the agent changed since then is undone, and what it added is removed. ' +
        'Commits stay as they are. Your current state is saved as a snapshot first, and Undo brings it back.\n\n' +
        'Interrupt the agent first (Esc in its terminal): it may still be writing files.',
      confirm: 'Rewind',
      danger: true,
    });

    if (ok) {
      await this.store.rewind(point);
    }
  }
}

/** Of twee paden dezelfde map zijn, ongeacht de richting van de schuine strepen en hoofdletters (Windows). */
function sameFolder(a: string, b: string): boolean {

  const normalise = (path: string): string => path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

  return normalise(a) === normalise(b);
}
