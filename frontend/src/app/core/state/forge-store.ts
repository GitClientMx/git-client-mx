import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, IssueInput, IssueResult, PostedComment, PullRequestInput, PullRequestResult, PullRequestSupport } from '../wails/backend';
import { ActionState } from './action-state';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/**
 * De forge achter de remote van de geopende repository (`ForgeService` in Go), voor zover de app er
 * iets mee kan: of er een pull of merge request te maken is, en hoe de forge het noemt. De app
 * kiest geen forge: bij een remote die hij niet kent, is er niets te kiezen en verschijnt de actie
 * niet. De CI-status in Historie loopt apart (`ciStatuses`).
 */
@Injectable({ providedIn: 'root' })
export class ForgeStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly supportState = signal<PullRequestSupport | null>(null);
  private readonly action = ActionState.toasting(inject(ToastStore));
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** Wat de forge kan; `null` zolang het niet bekend is. */
  readonly support = this.supportState.asReadonly();
  /** Een pull of merge request maken kan: de forge is er een die de app kent. */
  readonly canRequest = computed(() => this.supportState()?.supported ?? false);
  /** "pull request" of "merge request", naar wat de forge zelf zegt. */
  readonly name = computed(() => this.supportState()?.name || 'pull request');
  /** Of er een request gemaakt wordt. */
  readonly busy = this.action.busy;

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.supportState.set(null);
        this.action.clear();
        void this.load(root);
      });
    });
  }

  /** Pusht de branch en maakt de request; `null` als het niet lukte (de fout staat in een toast). */
  async createRequest(input: PullRequestInput): Promise<PullRequestResult | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.createPullRequest(root, input));

    return result.ok ? result.value : null;
  }

  /** Maakt de issue; `null` als het niet lukte (de fout staat in een toast). */
  async createIssue(input: IssueInput): Promise<IssueResult | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.createIssue(root, input));

    return result.ok ? result.value : null;
  }

  /** Sluit de issue, met de reactie erbij als die er is; `null` als het niet lukte (de fout staat in een toast). */
  async closeIssue(number: number, comment: string): Promise<IssueResult | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.closeIssue(root, number, comment));

    return result.ok ? result.value : null;
  }

  /** Zet de reactie onder de issue; `null` als het niet lukte (de fout staat in een toast). */
  async commentOnIssue(number: number, body: string): Promise<PostedComment | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.commentOnIssue(root, number, body));

    return result.ok ? result.value : null;
  }

  private async load(root: string | null): Promise<void> {

    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const support = await this.backend.pullRequestSupport(root);

      if (isCurrent()) {
        this.supportState.set(support);
      }
    } catch {
      // Zonder antwoord is er geen forge om iets mee te doen: de actie verschijnt niet.
    }
  }
}
