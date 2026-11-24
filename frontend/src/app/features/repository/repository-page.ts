import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ForgeStore } from '../../core/state/forge-store';
import { IssueStore } from '../../core/state/issue-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { Backend, IssueItem } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { issueAgentName, issueTask } from '../worktrees/issue-task';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { askIssue } from './issue-dialog';
import { viewIssue } from './issue-view-dialog';

/** Wat de tab zegt als de forge niet te lezen is, per `reason` van de backend. */
const REASONS: Record<string, string> = {
  'no-forge': 'This repository has no remote on a forge the app knows (GitHub, GitLab, Forgejo or Codeberg).',
  'no-access': 'The forge did not let the app in. Add a token under Settings to see more.',
  'rate-limited': 'The forge asked the app to slow down. The lists below may be out of date; it tries again by itself.',
  unreachable: 'The forge did not answer in time, or with an error. The lists below may be incomplete or out of date; it tries again by itself.',
};

/**
 * De tab Repository: de laatste runs van CI, en de open issues en pull requests van de forge achter de
 * remote. Een run of request opent op de forge, een issue in een dialoog (met New agent); "New issue…" maakt er een. Verder alleen lezen. De tab ververst zolang hij open is, en sneller zolang
 * er een run loopt. Hij heeft geen eigen stijl: lijsten, kleuren en afstanden komen van de bestaande
 * weergaven (docs/ONTWERPTAAL.md).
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

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionMessage = errorText(this.forge.actionError);
  protected readonly creating = this.forge.busy;
  /** De issue die de gebruiker net maakte, voor de bevestiging met een link. */
  protected readonly created = signal<{ number: number; url: string } | null>(null);
  protected readonly reasonText = computed(() => REASONS[this.store.activity().reason] ?? '');
  /** De gebruiker wilde een issue maken zonder token. */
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

    if (!this.store.activity().hasToken) {
      this.created.set(null);
      this.askedWithoutToken.set(true);

      return;
    }

    this.askedWithoutToken.set(false);

    const choice = await askIssue(this.dialog);

    if (choice === null) {
      return;
    }

    this.created.set(null);

    const result = await this.forge.createIssue(choice);

    if (result !== null) {
      this.created.set({ number: result.number, url: result.url });
      void this.store.refresh();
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
   * Toont een issue in een dialoog, met de beschrijving vers van de forge. Daarvandaan opent hij op de forge, of zet de
   * gebruiker er een agent op: de dialoog New agent, met de issue als opdracht die hij nog kan lezen en aanpassen.
   */
  protected async openIssue(item: IssueItem): Promise<void> {

    const choice = await viewIssue(this.dialog, item, this.issues.details(item.number, true));

    if (choice === null) {
      return;
    }

    if (choice.action === 'forge') {
      this.open(item.url);

      return;
    }

    await this.worktrees.newAgent(null, { name: issueAgentName(item.number), task: issueTask(choice.issue) });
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
}
