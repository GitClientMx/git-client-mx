import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { LandingStore } from '../../core/state/landing-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend } from '../../core/wails/backend';
import { DossierStepper } from '../../shared/dossier/dossier-stepper';
import { KIND_LOOK } from '../../shared/dossier/dossier-kind';
import { plural, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { checkHealth } from '../health/health-dialog';
import { Lookup } from '../lookup/lookup';
import { LOOKUPS } from '../lookup/lookups';
import { ReviewComments } from '../review/review-comments';
import { ReviewRound, reviewRound } from '../review/review-round';
import { buildDossiers, DossierTarget, WorkingAgent } from './dossier-list';
import { DossierIssues } from './dossier-issues';
import { DossierRequests } from './dossier-requests';
import { DossierStart } from './dossier-start';
import { allClearText, planProgress } from './dossier-start-text';

/**
 * De werkbak (docs/ONTWIKKELEN.md, De werkbak): alle dossiers van deze repository. Bovenaan
 * wat op de gebruiker wacht, daaronder de agents die bezig zijn, rechts wat geen taak is en alleen
 * opgezocht wordt; dat opent als pagina, met een tab naast Dossiers.
 *
 * Elke rij opent zijn dossier: review, Your work, conflict of question. Een agent die alleen bezig
 * is, opent de cockpit. Zolang de werkbak open is, kijken de cockpit en de
 * wachtrij elke paar seconden opnieuw, zoals in de cockpit zelf.
 */
@Component({
  selector: 'app-dossiers-page',
  imports: [DossierIssues, DossierRequests, DossierStart, DossierStepper, Icon, RouterLink],
  templateUrl: './dossiers-page.html',
  styleUrl: './dossiers-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossiersPage {

  private readonly worktrees = inject(WorktreeStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly landing = inject(LandingStore);
  private readonly changes = inject(ChangesStore);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly backend = inject(Backend);
  private readonly reviews = inject(ReviewComments);
  protected readonly stashes = inject(StashStore);
  protected readonly lookup = inject(Lookup);
  /** De rustige lijst rechts: wat je vaak opzoekt, zonder Worktrees, Changes, History en Repository (die zijn tabs); alles staat in het menu van Look up. */
  protected readonly lookups = LOOKUPS.filter((entry) => entry.everyday && !entry.pinned);

  protected readonly look = KIND_LOOK;
  protected readonly overview = computed(() =>
    buildDossiers({
      worktrees: this.worktrees.worktrees(),
      queue: this.queue.items(),
      status: this.changes.status(),
      base: this.worktrees.base() || this.queue.base() || 'main',
      landing: this.landing.landing(),
      rounds: this.rounds(),
    }),
  );

  /** De review-ronde per agent-branch met eigen commits, voor "Review … again" en "Comments sent". */
  private readonly rounds = signal<ReadonlyMap<string, ReviewRound>>(new Map());
  /** Telt de lees-acties voor de rondes; alleen de laatste mag de uitkomst zetten. */
  private roundRun = 0;

  /** Welke branches een ronde kunnen hebben, met hun laatste commit: alleen bij een andere sleutel wordt er opnieuw gelezen. */
  private readonly roundKey = computed(() =>
    this.worktrees
      .worktrees()
      .filter((worktree) => !worktree.current && worktree.ahead > 0 && !worktree.contained)
      .map((worktree) => `${worktree.branch}\n${worktree.head}`)
      .join('\n'),
  );
  /** Wat er wel loopt als niets op de gebruiker wacht: de agents, en hoe de branch tegenover zijn upstream staat (canvas D33). */
  protected readonly quiet = computed(() => allClearText(this.overview().working.length, this.changes.status()));
  protected readonly planOf = (agent: WorkingAgent): ReturnType<typeof planProgress> => planProgress(agent.plan, agent.step);

  constructor() {

    const destroyRef = inject(DestroyRef);

    destroyRef.onDestroy(this.worktrees.watch());
    destroyRef.onDestroy(this.queue.watch());

    // Na een nieuwe commit van een agent, of een opmerking die verandert of verstuurd wordt: de rondes opnieuw.
    effect(() => {
      this.roundKey();
      this.reviews.saved();

      const root = this.repositories.repository()?.root;

      untracked(() => void this.loadRounds(root));
    });
  }

  /**
   * Leest de opmerkingen en hun stand per agent-branch. Een branch waarvan het lezen mislukt, telt als zonder
   * opmerkingen: de rij blijft dan een gewone review, het dossier zelf meldt de fout.
   */
  private async loadRounds(root: string | undefined): Promise<void> {

    const run = ++this.roundRun;

    if (root === undefined) {
      this.rounds.set(new Map());

      return;
    }

    const agents = this.worktrees.worktrees().filter((worktree) => !worktree.current && worktree.ahead > 0 && !worktree.contained);
    const found = await Promise.all(
      agents.map(async (worktree): Promise<[string, ReviewRound] | null> => {
        try {
          const [threads, statuses] = await Promise.all([this.backend.localReviewThreads(root, worktree.branch), this.backend.localReviewStatuses(root, worktree.branch)]);

          return threads.length === 0 ? null : [worktree.branch, reviewRound(threads, statuses, worktree.commitTime)];
        } catch {
          return null;
        }
      }),
    );

    // Een latere lees-actie is al begonnen: die heeft de nieuwere stand.
    if (run === this.roundRun) {
      this.rounds.set(new Map(found.filter((entry) => entry !== null)));
    }
  }

  /** De regel met commits en bestanden van een agent: "3 commits · 14 files". */
  protected readonly hasRepository = computed(() => this.repositories.repository() !== null);

  /** Opent Repository health voor de repository in de tab. */
  protected async health(): Promise<void> {

    const repository = this.repositories.repository();

    if (repository !== null) {
      await checkHealth(this.dialog, { root: repository.root, name: repository.name });
    }
  }

  protected countsOf(agent: WorkingAgent): string {

    return [agent.commits > 0 ? plural(agent.commits, 'commit') : '', agent.changed > 0 ? `${plural(agent.changed, 'file')} changed` : ''].filter((part) => part !== '').join(' · ');
  }

  /** Hoe lang geleden, gerekend vanaf het laatste laden van de cockpit; leeg als het niet bekend is. */
  protected ago(date: Date | null): string {

    return date === null ? '' : timeAgo(date, this.worktrees.loadedAt());
  }

  /** Opent waar een rij over gaat: het review-dossier, de cockpit met die agent gekozen, of Changes. */
  protected async open(target: DossierTarget): Promise<void> {

    // Een dossier van een agent krijgt de worktree in de URL; de cockpit kiest hem zelf.
    if (target.route.startsWith('/dossiers/') && target.worktree !== null) {
      await this.router.navigate([target.route], { queryParams: { worktree: target.worktree } });

      return;
    }

    if (target.worktree !== null) {
      this.worktrees.select(target.worktree);
    }

    await this.router.navigateByUrl(target.route);
  }

  /** Opent een agent die bezig is in de cockpit. */
  protected openAgent(path: string): Promise<void> {

    return this.open({ route: '/worktrees', worktree: path });
  }
}
