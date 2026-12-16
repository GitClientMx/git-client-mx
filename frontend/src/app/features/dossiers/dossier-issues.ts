import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, IssueItem } from '../../core/wails/backend';
import { timeAgo } from '../../shared/format';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from '../worktrees/agent-launch-actions';
import { DossierOverview, DossierTarget } from './dossier-list';
import { assignedTo, assigneeText, IssueAgent, issueAgent, matchesIssue, sortIssues, turnText } from './dossier-issues-text';
import { IssueLaunch } from './issue-launch';

/** Welke issues de lijst toont. */
export type IssueView = 'mine' | 'all';

/**
 * De open issues van de forge op Dossiers (canvas D48), onder het vak voor een agent: per issue wie hem heeft, hoeveel er over
 * gepraat is, en wat een agent ermee doet. Start agent opent het vak in de rij zelf (`IssueLaunch`). De lijst is die van de tab
 * Repository (`RepositoryActivityStore`): zolang Dossiers open is, laat hij de backend de forge pollen. Geeft de forge geen
 * antwoord, dan blijft de laatste lijst staan met een regel waarom.
 */
@Component({
  selector: 'app-dossier-issues',
  imports: [Icon, InputText, IssueLaunch],
  templateUrl: './dossier-issues.html',
  styleUrl: './dossier-issues.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierIssues {

  protected readonly store = inject(RepositoryActivityStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly router = inject(Router);
  private readonly launch = inject(AgentLaunchActions);

  /** De werkbak, om per issue te zien of een agent ermee bezig is of op je wacht. */
  readonly overview = input.required<DossierOverview>();
  /** Een agent van een issue openen: zijn dossier of de cockpit; de werkbak weet hoe. */
  readonly opened = output<DossierTarget>();

  /** De gebruiker van het token op de forge, voor "Assigned to me"; leeg als die niet bekend is. */
  protected readonly user = signal('');
  protected readonly view = signal<IssueView>('all');
  protected readonly filter = signal('');
  /** De issue waarvan het vak open staat. */
  protected readonly launching = signal<number | null>(null);

  protected readonly activity = this.store.activity;
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  /** Of de forge kan zeggen wie de gebruiker is: alleen met een token. */
  private readonly knowsUser = computed(() => this.activity().supported && this.activity().hasToken);
  /** De laatste poging om de gebruiker op te halen mislukte: de volgende verversing probeert het opnieuw. */
  private retryUser = false;
  protected readonly host = computed(() => this.activity().host || 'the forge');
  /** De sectie staat er alleen bij een forge met issues, of als de forge de app niet binnenlaat (dan met hoe het wel kan). */
  protected readonly shown = computed(() => this.store.loaded() && !this.activity().noIssues && (this.activity().supported || this.activity().reason === 'no-access'));
  protected readonly locked = computed(() => this.activity().reason === 'no-access');
  /** De forge gaf geen (vers) antwoord: de lijst kan van eerder zijn. */
  protected readonly stale = computed(() => {
    const reason = this.activity().reason;

    return reason === 'unreachable' ? `${this.host()} did not answer.` : reason === 'rate-limited' ? `${this.host()} asked the app to slow down.` : '';
  });

  protected readonly all = computed(() => sortIssues(this.store.issues()));
  protected readonly mineCount = computed(() => this.all().filter((issue) => assignedTo(issue, this.user())).length);
  protected readonly issues = computed(() => {
    const user = this.user();
    const mine = this.view() === 'mine' && user !== '';

    return this.all().filter((issue) => (!mine || assignedTo(issue, user)) && matchesIssue(issue, this.filter()));
  });
  private readonly agents = computed(() => {
    const worktrees = this.worktrees.worktrees();
    const overview = this.overview();

    return new Map(this.all().map((issue) => [issue.number, issueAgent(issue.number, worktrees, overview)]));
  });

  /** Waarom de lijst leeg is. */
  protected readonly emptyText = computed(() => {
    if (this.all().length === 0) {
      return 'Nothing open.';
    }

    if (this.filter().trim() !== '') {
      return `No open issue matches "${this.filter().trim()}".`;
    }

    return `Nothing assigned to you. ${this.all().length === 1 ? '1 issue is' : `${this.all().length} issues are`} open for others.`;
  });

  protected readonly turnText = turnText;

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());

    // Wie "me" is, weet de backend bij Across repositories; alleen met een token valt er iets te weten. Het hangt aan de
    // repository en aan het token, niet aan elke verversing van de lijst: anders viel "Assigned to me" bij elke poll even weg.
    effect(() => {
      const root = this.root();
      const known = this.knowsUser();

      untracked(() => {
        this.user.set('');
        this.retryUser = false;

        if (root !== null && known) {
          void this.loadUser(root);
        }
      });
    });

    // Lukte het ophalen niet, dan opnieuw bij het volgende antwoord van de forge: één fout zet het filter niet voorgoed uit.
    // Aan het eind van een verversing, niet aan het antwoord zelf: dat kan precies hetzelfde zijn als het vorige.
    effect(() => {
      const refreshed = !this.store.loading();

      untracked(() => {
        const root = this.root();

        if (refreshed && this.retryUser && root !== null && this.knowsUser()) {
          void this.loadUser(root);
        }
      });
    });

    // Het vak van een issue hoort bij de repository waar het geopend is: hetzelfde nummer is daarbuiten een ander issue.
    effect(() => {
      this.root();

      untracked(() => this.launching.set(null));
    });
  }

  private async loadUser(root: string): Promise<void> {

    this.retryUser = false;

    try {
      const answer = await this.backend.acrossRepository('', root, false);

      if (this.root() === root) {
        this.user.set(answer.forge.user);
      }
    } catch {
      // Zonder gebruiker blijft alleen All over, tot een volgende poging slaagt.
      this.retryUser = this.root() === root;
    }
  }

  protected agentOf(issue: IssueItem): IssueAgent {

    return this.agents().get(issue.number) ?? { kind: 'none' };
  }

  protected assignees(issue: IssueItem): string {

    return assigneeText(issue, this.user());
  }

  protected updated(issue: IssueItem): string {

    const time = Date.parse(issue.updated);

    return Number.isNaN(time) ? '' : `updated ${timeAgo(new Date(time))}`;
  }

  protected toggle(issue: IssueItem): void {

    this.launching.update((open) => (open === issue.number ? null : issue.number));
  }

  protected openWorktree(path: string): void {

    this.opened.emit({ route: '/worktrees', worktree: path });
  }

  protected refresh(): void {

    void this.store.refreshNow();
  }

  protected openInRepository(): void {

    void this.router.navigate(['/repository'], { queryParams: { view: 'issues' } });
  }

  protected addToken(): void {

    void this.router.navigate(['/settings'], { queryParams: { section: 'forges' } });
  }

  /** New agent from issue: een nummer of een sleutel als PROJ-45, ook van Jira of Linear. */
  protected fromKey(): void {

    void this.launch.newAgentFromIssue();
  }
}
