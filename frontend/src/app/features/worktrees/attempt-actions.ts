import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { WorktreeActions } from './worktree-actions';

/**
 * Wat er kan met de pogingen van een taak (meerdere agents op dezelfde vraag): er een kiezen (die gaat in de merge-wachtrij,
 * de andere gaan weg) of ze allemaal laten testen om ze te vergelijken.
 */
@Injectable({ providedIn: 'root' })
export class AttemptActions {

  private readonly worktrees = inject(WorktreeActions);
  private readonly dialog = inject(Dialog);
  private readonly queue = inject(MergeQueueStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly store = inject(WorktreeStore);

  /**
   * Waarom deze poging niet te kiezen is, voor de tooltip; leeg als het wel kan. Kiezen zet hem in
   * de merge-wachtrij en haalt de andere pogingen weg: daarvoor heeft hij eigen commits nodig, moet
   * de tab een branch hebben, en mag er in geen andere poging nog een agent draaien of een tab open
   * zijn.
   */
  pickHint(worktree: WorktreeInfo): string {

    const group = this.store.groupOf(worktree);
    const head = this.repositories.repository()?.head;

    if (group === null) {
      return 'Not an attempt of a task';
    }

    if (worktree.ahead === 0) {
      return 'This attempt has no commits yet';
    }

    if (head === undefined || head.detached || head.unborn) {
      return 'The tab has no branch to merge into';
    }

    const others = this.otherAttempts(group, worktree);
    const running = others.find((other) => other.locked);

    if (running !== undefined) {
      return `An agent is still running in ${running.name}`;
    }

    const open = others.find((other) => this.worktrees.isOpen(other));

    return open === undefined ? '' : `Close the tab of ${open.name} first`;
  }

  canPick(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !this.queue.busy() && this.pickHint(worktree) === '';
  }

  /**
   * Kiest een poging, na een bevestiging: hij gaat in de merge-wachtrij (als hij er nog niet in
   * staat), en de andere pogingen gaan weg zoals bij Remove, met Undo voor hun branches. Lukt de
   * wachtrij niet, dan blijft alles staan.
   */
  async pick(worktree: WorktreeInfo): Promise<void> {

    const group = this.store.groupOf(worktree);

    if (group === null || !this.canPick(worktree)) {
      return;
    }

    const others = this.otherAttempts(group, worktree);
    const queued = this.queue.itemOf(worktree) !== null;
    const lines = [
      queued
        ? `${worktree.branch} stays in the merge queue. You merge it into ${this.worktrees.base()} from there.`
        : `${worktree.branch} goes into the merge queue: a trial merge with the test command and a review. You merge it into ${this.worktrees.base()} from there.`,
    ];

    if (others.length > 0) {
      lines.push(`The other attempts are removed: ${listText(others.map((other) => other.name))}. Their branches are deleted; Undo brings them back.`);
    }

    for (const other of others.filter((item) => item.changed > 0)) {
      lines.push(`${other.name} has ${plural(other.changed, 'uncommitted file')}: its folder goes to the Recycle Bin.`);
    }

    const ok = await confirm(this.dialog, { title: `Pick ${worktree.name}?`, message: lines.join('\n\n'), confirm: 'Pick this one', danger: others.length > 0 });

    if (!ok || (!queued && !(await this.queue.enqueue(worktree)))) {
      return;
    }

    await this.store.pickAttempt(worktree);
  }

  /** Of er in de groep een poging is die nog in de wachtrij kan, om de pogingen te vergelijken. */
  canQueueAll(group: WorktreeGroup): boolean {

    return this.store.attemptsOf(group).some((worktree) => this.worktrees.canQueue(worktree));
  }

  /**
   * Zet elke poging met eigen commits in de merge-wachtrij: die test en reviewt ze één voor één,
   * zonder te mergen. Zo staan de uitslagen naast elkaar.
   */
  async queueAll(group: WorktreeGroup): Promise<void> {

    for (const worktree of this.store.attemptsOf(group).filter((item) => this.worktrees.canQueue(item))) {
      if (!(await this.queue.enqueue(worktree))) {
        return;
      }
    }
  }

  /** De andere pogingen van `group` dan `worktree`. */
  private otherAttempts(group: WorktreeGroup, worktree: WorktreeInfo): WorktreeInfo[] {

    return this.store.attemptsOf(group).filter((other) => other.path !== worktree.path);
  }
}
