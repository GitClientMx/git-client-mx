import { Injectable, effect, inject } from '@angular/core';

import { Poller } from '../../core/state/poller';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { RoutineStore } from '../../core/state/routine-store';
import { WorktreeActions } from './worktree-actions';

/** Hoe vaak de planner kijkt of een routine aan de beurt is. */
const CHECK_EVERY_MS = 60_000;
/** Hoe lang de planner een routine met rust laat nadat hij hem probeerde te starten; een mislukte poging komt zo niet elke minuut terug. */
const RETRY_AFTER_MS = 10 * 60_000;

/**
 * De planner van de routines (docs/nice/agents-slimmer.md, 80): start een routine die volgens zijn ritme aan de beurt is.
 * De backend zegt per routine of hij `due` is (dagelijks, of na een merge) en of hij mag starten (niet gepauzeerd, geen open
 * branch, binnen het maximum); deze planner doet alleen het starten, zoals Run now. Hij werkt alleen terwijl de app open
 * staat en voor de repository die open is: bij het openen loopt een gemiste beurt in. Er start er één tegelijk.
 */
@Injectable({ providedIn: 'root' })
export class RoutinePlanner {

  private readonly store = inject(RoutineStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly actions = inject(WorktreeActions);
  private readonly poller = new Poller();
  private readonly tried = new Map<string, number>();
  private running = false;

  constructor() {

    this.poller.every(CHECK_EVERY_MS, () => this.store.load());

    effect(() => {
      const due = this.store.list()?.routines.find((routine) => routine.due);

      if (due !== undefined) {
        void this.start(due.id);
      }
    });
  }

  private async start(id: string): Promise<void> {

    const now = Date.now();
    const key = `${this.repositories.repository()?.root ?? ''}:${id}`;

    if (this.running || now - (this.tried.get(key) ?? 0) < RETRY_AFTER_MS || this.store.busy()) {
      return;
    }

    const routine = this.store.list()?.routines.find((candidate) => candidate.id === id);

    if (routine === undefined) {
      return;
    }

    this.running = true;
    this.tried.set(key, now);

    try {
      if (await this.actions.runRoutine(routine)) {
        this.worktrees.announce(`Started the routine "${routine.title}" (${describeSchedule(routine.schedule)}). Its branch comes to the merge queue if it finds something.`);
      }
    } finally {
      this.running = false;
    }
  }
}

/** Het ritme in een zin voor de melding. */
function describeSchedule(schedule: string): string {

  if (schedule.startsWith('daily@')) {
    return `daily at ${schedule.slice('daily@'.length)}`;
  }

  return schedule === 'after_merge' ? 'after a merge' : 'daily';
}
