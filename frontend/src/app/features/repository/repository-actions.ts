import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ForgeStore } from '../../core/state/forge-store';
import { IssueStore } from '../../core/state/issue-store';
import { LandingStore } from '../../core/state/landing-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { Backend, IssueDetails, IssueItem } from '../../core/wails/backend';
import { issueAgentName, issueTask } from '../worktrees/issue-task';
import { askPullRequest } from '../worktrees/pull-request-dialog';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { askCloseIssue } from './issue-close-dialog';
import { askIssue } from './issue-dialog';

/** Wat de tab net op de forge deed, voor de bevestiging met een link. */
export interface Done {
  text: string;
  url: string;
}

/**
 * Wat de tab Repository op de forge doet: een issue of pull request maken, een issue sluiten, een agent op een issue zetten,
 * iets op de forge openen. Gedeeld door de pagina en het dossier rechts; één per pagina (`providers` van de pagina).
 * Zonder token opent geen dialoog: de tab zegt dan eerst hoe je er een zet.
 */
@Injectable()
export class RepositoryActions {

  private readonly store = inject(RepositoryActivityStore);
  private readonly backend = inject(Backend);
  private readonly forge = inject(ForgeStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly issues = inject(IssueStore);
  private readonly worktrees = inject(WorktreeActions);
  private readonly branches = inject(BranchStore);
  private readonly landing = inject(LandingStore);

  /** Wat de tab net maakte of sloot. */
  readonly done = signal<Done | null>(null);
  readonly busy = this.forge.busy;
  /** De gebruiker wilde iets op de forge veranderen zonder token. */
  private readonly askedWithoutToken = signal(false);
  /**
   * De uitleg dat er een token nodig is. Hij verdwijnt vanzelf zodra er een is: Instellingen leegt de keuze van de backend,
   * en het volgende antwoord van de poller zegt het.
   */
  readonly needsToken = computed(() => this.askedWithoutToken() && this.store.activity().supported && !this.store.activity().hasToken);

  /**
   * Vraagt titel en beschrijving, maakt de issue en ververst de lijst. Annuleren is geen fout. Zonder token zegt de tab eerst
   * hoe je er een zet: anders typt de gebruiker een issue die de forge daarna niet aanneemt.
   */
  async newIssue(): Promise<void> {

    if (!this.canChange()) {
      return;
    }

    const choice = await askIssue(this.dialog);

    if (choice === null) {
      return;
    }

    const result = await this.forge.createIssue(choice);

    if (result !== null) {
      this.finish({ text: `Created issue #${result.number}.`, url: result.url });
    }
  }

  /**
   * Een pull of merge request van een lokale branch, zoals bij een worktree: de app pusht de branch en de forge maakt de
   * request. De branch die in de tab staat, staat eerst gekozen; de titel volgt zijn laatste commit.
   */
  async newRequest(): Promise<void> {

    if (!this.canChange()) {
      return;
    }

    // Vers: de lijst van Branches kan van een tijd terug zijn, of nog nooit geladen.
    await this.branches.load();

    const base = this.landing.base();
    const choices = this.branches.local().filter((branch) => branch.name !== base);
    const current = choices.find((branch) => branch.current);
    const activity = this.store.activity();
    const choice = await askPullRequest(this.dialog, {
      name: activity.name,
      host: activity.host,
      branch: current?.name ?? '',
      base,
      title: current?.subject ?? '',
      body: '',
      branches: choices.map((branch) => ({ name: branch.name, subject: branch.subject })),
    });

    if (choice === null) {
      return;
    }

    const result = await this.forge.createRequest({
      branch: choice.branch,
      base: choice.base,
      title: choice.title,
      body: choice.body,
      draft: choice.draft,
      labels: choice.labels,
      reviewers: choice.reviewers,
    });

    if (result !== null) {
      const verb = result.existing ? 'There already was' : 'Created';

      this.finish({ text: [`${verb} ${result.name} #${result.number} for ${choice.branch}.`, ...result.warnings].join(' '), url: result.url });
    }
  }

  /** Vraagt of de issue dicht mag, met een reactie erbij als de gebruiker wil, en sluit hem. */
  async closeIssue(item: IssueItem): Promise<void> {

    if (!this.canChange()) {
      return;
    }

    const choice = await askCloseIssue(this.dialog, { number: item.number, title: item.title, host: this.store.activity().host });

    if (choice === null) {
      return;
    }

    const result = await this.forge.closeIssue(item.number, choice.comment);

    if (result !== null) {
      // De tooltip bij #nummer elders in de app hoort niet meer "open" te zeggen.
      this.issues.forget(item.number);
      this.finish({ text: `Closed issue #${item.number}.`, url: result.url });
    }
  }

  /** De dialoog New agent, met de issue als opdracht die de gebruiker nog kan lezen en aanpassen. */
  async newAgent(issue: IssueDetails): Promise<void> {

    await this.worktrees.newAgent(null, { name: issueAgentName(issue.number), task: issueTask(issue) });
  }

  /** Opent iets op de forge. Een adres dat ontbreekt of niet opent is geen reden voor een foutbalk. */
  open(url: string): void {

    if (url !== '') {
      void this.backend.openUrl(url).catch(() => undefined);
    }
  }

  /** Naar Forge tokens in Instellingen, waar de host van deze remote al in de lijst staat. */
  addToken(): void {

    void this.router.navigate(['/settings'], { queryParams: { section: 'forges' } });
  }

  /**
   * Of de app iets op de forge mag veranderen. Zonder token zegt de tab hoe je er een zet, in plaats van een dialoog te
   * openen waarvan het resultaat daarna niet aankomt. Ruimt ook de vorige bevestiging op.
   */
  private canChange(): boolean {

    this.done.set(null);
    this.askedWithoutToken.set(!this.store.activity().hasToken);

    return this.store.activity().hasToken;
  }

  /** Toont wat er gebeurde, met een link, en vraagt de lijsten opnieuw. */
  private finish(done: Done): void {

    this.done.set(done);
    void this.store.refresh();
  }
}
