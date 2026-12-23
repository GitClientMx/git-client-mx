import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { OperationStore } from '../../core/state/operation-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Comparison, MergeOutlookKind } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { confirmMerge } from '../branches/merge-dialog';
import { showConflicts } from '../operation/show-conflicts';
import { Decision, shortRev } from './compare-text';

/**
 * De balk onderaan Compare: wat er met To kan. Mergen in From (de dialoog van Branches, met de vooruitblik uit de
 * vergelijking), To weggooien als die helemaal in From zit, To openen in Historie, en naar het review-dossier als To
 * de branch van een agent is.
 */
@Component({
  selector: 'app-compare-decision',
  imports: [Icon, RouterLink],
  template: `
    <span class="decision__text">{{ decision().text }}</span>
    <span class="decision__spacer"></span>
    @if (reviewAgent(); as agent) {
      <a class="button" routerLink="/dossiers/review" [queryParams]="{ worktree: agent.path }" title="Read the files in order, comment on lines and send the comments to the agent">
        <app-icon name="check" [size]="14" />
        Review {{ agent.name }}
      </a>
    }
    <button type="button" class="button" title="Show the commits of To in History" (click)="navigation.showCommit(comparison().b.hash)">Open in History</button>
    @if (decision().remove) {
      <button type="button" class="button decision__delete" (click)="deleteTo()">Delete {{ names().b }}…</button>
    }
    @if (decision().merge) {
      <button type="button" class="button button--primary" [disabled]="merging()" (click)="merge()">
        {{ merging() ? 'Merging…' : 'Merge into ' + names().a + '…' }}
      </button>
    }
  `,
  styleUrl: './compare-decision.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'decision' },
})
export class CompareDecision {

  private readonly branches = inject(BranchStore);
  protected readonly navigation = inject(FileNavigation);
  private readonly worktrees = inject(WorktreeStore);
  private readonly operations = inject(OperationStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  readonly comparison = input.required<Comparison>();
  readonly decision = input.required<Decision>();
  /** From en To zoals de teksten ze noemen. */
  readonly names = input.required<{ a: string; b: string }>();
  /** To is weggegooid: de pagina vergelijkt dan alleen nog From. */
  readonly deleted = output();

  protected readonly merging = signal(false);
  private asking = false;

  /**
   * De worktree van een agent als To diens branch is, met eigen commits: dan is er een review-dossier met leesvolgorde,
   * commentaar en Send to agent, en wijst de balk ernaar.
   */
  protected readonly reviewAgent = computed(() => {
    const rev = this.comparison().b.rev;

    return this.worktrees.worktrees().find((worktree) => !worktree.current && worktree.branch === rev && worktree.ahead > 0 && !worktree.contained) ?? null;
  });

  /** Merge To into From…: niets in From wat To mist is een fast-forward. Pas na Merge naar From wisselen, als dat nog moet. */
  protected async merge(): Promise<void> {

    const comparison = this.comparison();

    if (this.asking || this.merging()) {
      return;
    }

    const into = comparison.a.rev;
    const from = comparison.b.rev;
    const outlook = comparison.onlyA === 0 ? { kind: MergeOutlookKind.MergeFastForward, files: [] } : null;

    this.asking = true;

    let choice: Awaited<ReturnType<typeof confirmMerge>>;

    try {
      choice = await confirmMerge(this.dialog, shortRev(from), into, outlook);
    } finally {
      this.asking = false;
    }

    if (choice === null) {
      return;
    }

    this.merging.set(true);

    try {
      if (this.branches.local().some((b) => b.name === into && b.current) || (await this.branches.switchTo(into))) {
        await showConflicts(this.router, await this.operations.mergeAs(from, choice));
      }
    } finally {
      this.merging.set(false);
    }
  }

  /** Delete To…: alles erop zit al in From, dus er gaat niets verloren. */
  protected async deleteTo(): Promise<void> {

    const comparison = this.comparison();
    const name = comparison.b.rev;
    const branch = this.branches.local().find((b) => b.name === name);
    const remote = branch !== undefined && branch.upstream !== '' && !branch.upstreamGone ? ` ${branch.upstream} stays on the remote.` : '';
    const ok = await confirm(this.dialog, {
      title: `Delete ${name}?`,
      message: `Everything on ${name} is in ${comparison.a.rev}, so no commits are lost.${remote}`,
      confirm: 'Delete',
      danger: true,
    });

    // Geforceerd: git kijkt of de branch in de huidige branch zit, en dat hoeft From niet te zijn.
    if (ok && (await this.branches.delete(name, true)) === 'ok') {
      this.deleted.emit();
    }
  }
}
