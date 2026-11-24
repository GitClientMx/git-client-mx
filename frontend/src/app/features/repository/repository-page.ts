import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ForgeStore } from '../../core/state/forge-store';
import { IssueStore } from '../../core/state/issue-store';
import { LandingStore } from '../../core/state/landing-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { Backend, IssueItem } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { issueAgentName, issueTask } from '../worktrees/issue-task';
import { askPullRequest } from '../worktrees/pull-request-dialog';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { askCloseIssue } from './issue-close-dialog';
import { askIssue } from './issue-dialog';
import { viewIssue } from './issue-view-dialog';

/** Wat de tab zegt als de forge niet te lezen is, per `reason` van de backend. */
const REASONS: Record<string, string> = {
  'no-forge': 'This repository has no remote on a forge the app knows (GitHub, GitLab, Forgejo or Codeberg).',
  'no-access': 'The forge did not let the app in. Add a token under Settings to see more.',
  'rate-limited': 'The forge asked the app to slow down. The lists below may be out of date; it tries again by itself.',
  unreachable: 'The forge did not answer in time, or with an error. The lists below may be incomplete or out of date; it tries again by itself.',
};

/** Wat de tab net op de forge deed, voor de bevestiging met een link. */
interface Done {
  text: string;
  url: string;
}

/**
 * De tab Repository: de laatste runs van CI, en de open issues en pull requests van de forge achter de remote. Een run of
 * request opent op de forge, een issue in een dialoog (met New agent en Close issue…). "New issue…" en "New pull request…"
 * maken er een. De tab ververst zolang hij open is, en sneller zolang er een run loopt. Hij heeft geen eigen stijl:
 * lijsten, kleuren en afstanden komen van de bestaande weergaven (docs/ONTWERPTAAL.md).
 */
@Component({
  selector: 'app-repository-page',
  imports: [DatePipe, ErrorBanner, Icon, PluralPipe],
  templateUrl: './repository-page.html',
  styleUrl: './repository-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepositoryPage {

  protected readonly store = inject(RepositoryActivityStore);
  private readonly backend = inject(Backend);
  private readonly forge = inject(ForgeStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly issues = inject(IssueStore);
  private readonly worktrees = inject(WorktreeActions);
  private readonly branches = inject(BranchStore);
  private readonly landing = inject(LandingStore);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionMessage = errorText(this.forge.actionError);
  protected readonly creating = this.forge.busy;
  /** Wat de tab net maakte of sloot. */
  protected readonly done = signal<Done | null>(null);
  protected readonly reasonText = computed(() => REASONS[this.store.activity().reason] ?? '');
  /** De gebruiker wilde iets op de forge veranderen zonder token. */
  private readonly askedWithoutToken = signal(false);
  /**
   * De uitleg dat er een token nodig is. Hij verdwijnt vanzelf zodra er een is: Instellingen leegt de keuze van de backend,
   * en het volgende antwoord van de poller zegt het.
   */
  protected readonly needsToken = computed(() => this.askedWithoutToken() && this.store.activity().supported && !this.store.activity().hasToken);
  protected readonly forgeHost = computed(() => this.store.activity().host || 'this forge');

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());
  }

  protected refresh(): void {

    void this.store.refresh();
  }

  /**
   * Vraagt titel en beschrijving, maakt de issue en ververst de lijst. Annuleren is geen fout. Zonder token zegt de tab eerst
   * hoe je er een zet: anders typt de gebruiker een issue die de forge daarna niet aanneemt.
   */
  protected async newIssue(): Promise<void> {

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
  protected async newRequest(): Promise<void> {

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
  protected async closeIssue(item: IssueItem): Promise<void> {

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

  protected dismissAction(): void {

    this.forge.dismissError();
  }

  /** Naar Forge tokens in Instellingen, waar de host van deze remote al in de lijst staat. */
  protected addToken(): void {

    void this.router.navigate(['/settings'], { queryParams: { section: 'forges' } });
  }

  /**
   * Toont een issue in een dialoog, met de beschrijving vers van de forge. Daarvandaan opent hij op de forge, gaat hij dicht,
   * of zet de gebruiker er een agent op: de dialoog New agent, met de issue als opdracht die hij nog kan lezen en aanpassen.
   */
  protected async openIssue(item: IssueItem): Promise<void> {

    const choice = await viewIssue(this.dialog, item, this.issues.details(item.number, true));

    switch (choice?.action) {
      case 'forge':
        this.open(item.url);
        break;
      case 'close':
        await this.closeIssue(item);
        break;
      case 'agent':
        await this.worktrees.newAgent(null, { name: issueAgentName(item.number), task: issueTask(choice.issue) });
        break;
      default:
        break;
    }
  }

  /** Opent een rij op de forge. Een adres dat ontbreekt of niet opent is geen reden voor een foutbalk. */
  protected open(url: string): void {

    if (url !== '') {
      void this.backend.openUrl(url).catch(() => undefined);
    }
  }

  protected stateLabel(state: string): string {

    switch (state) {
      case 'passed':
        return 'Passed';
      case 'failed':
        return 'Failed';
      case 'running':
        return 'Running';
      default:
        return 'No verdict';
    }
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
