import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { ForgeStore } from '../../core/state/forge-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, WorktreeInfo } from '../../core/wails/backend';
import { openStack } from './stack-dialog';
import { askPullRequest } from './pull-request-dialog';
import { requestText, withTemplate } from './pull-request-text';

/**
 * Pull of merge requests van een agent-branch op de forge, los of als stapel.
 */
@Injectable({ providedIn: 'root' })
export class PullRequestActions {

  private readonly dialog = inject(Dialog);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly forge = inject(ForgeStore);
  private readonly backend = inject(Backend);

  /**
   * Een pull of merge request kan als de forge achter de remote er een kent, voor een eigen branch
   * met eigen commits. Wat de forge beslist, doet de gebruiker daar; de app pusht alleen.
   */
  canPullRequest(worktree: WorktreeInfo): boolean {

    return this.forge.canRequest() && !this.forge.busy() && !worktree.main && !worktree.current && !worktree.prunable
      && worktree.branch !== '' && worktree.ahead > 0;
  }

  /** Of de keten van deze agent als stapel pull requests te openen is: hij bouwt op een andere agent voort, en de forge kan requests. */
  canStack(worktree: WorktreeInfo): boolean {

    return worktree.parent !== '' && this.canPullRequest(worktree);
  }

  /** "pull request" of "merge request", zoals de forge het noemt. */
  readonly requestName = this.forge.name;

  /**
   * Pusht de branch van de worktree en maakt er een pull of merge request van, met het merge-dossier
   * als beschrijving om aan te passen. Daarna opent de pagina op de forge.
   */
  async createPullRequest(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;
    const support = this.forge.support();

    if (root === undefined || support === null) {
      return;
    }

    let text = requestText('', worktree.branch);

    try {
      text = requestText((await this.backend.mergeDossier(root, worktree.path)).message, worktree.branch);
    } catch {
      // Zonder dossier is de titel de branch en de beschrijving leeg: de gebruiker vult ze in.
    }

    try {
      text.body = withTemplate(await this.backend.pullRequestTemplate(root, this.store.base()), text.body);
    } catch {
      // Een sjabloon dat niet te lezen is, is geen reden om de request te weigeren.
    }

    const choice = await askPullRequest(this.dialog, {
      name: support.name,
      host: support.host,
      branch: worktree.branch,
      base: this.store.base(),
      title: text.title,
      body: text.body,
    });

    if (choice === null) {
      return;
    }

    const result = await this.forge.createRequest({
      branch: worktree.branch,
      base: choice.base,
      title: choice.title,
      body: choice.body,
      draft: choice.draft,
      labels: choice.labels,
      reviewers: choice.reviewers,
    });

    if (result === null) {
      return;
    }

    const verb = result.existing ? 'Opened the existing' : 'Created';

    this.toasts.success([`${verb} ${result.name} #${result.number} for ${worktree.branch}.`, ...result.warnings].join(' '));
    await this.backend.openUrl(result.url).catch(() => undefined);
  }

  /**
   * Open stacked pull requests: een request per branch van de keten, elk met de ouder-branch als basis, en na het landen van
   * een ouder de basis van het volgende omzetten naar de basis. Toont eerst het plan en wat er waar gebeurt; de dialoog
   * voert het uit en laat de voortgang en de uitkomst zien.
   */
  async openStack(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const plan = await this.toasts.attempt(() => this.backend.stackPlan(root, worktree.path));

    if (plan === null) {
      return;
    }

    const outcome = await openStack(this.dialog, { plan, run: () => this.backend.applyStack(root, worktree.path, plan.key) });

    if (outcome === null) {
      return;
    }

    if (outcome.failed) {
      this.toasts.error(outcome.message);
    } else {
      this.toasts.success(`Opened the stack of ${worktree.branch} on ${outcome.where}.`);
    }
  }
}
