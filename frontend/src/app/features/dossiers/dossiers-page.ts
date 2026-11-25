import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { LandingStore } from '../../core/state/landing-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { StashStore } from '../../core/state/stash-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { DossierStepper } from '../../shared/dossier/dossier-stepper';
import { KIND_LOOK } from '../../shared/dossier/dossier-kind';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { Lookup } from '../lookup/lookup';
import { LOOKUPS } from '../lookup/lookups';
import { timeAgo } from '../worktrees/worktree-text';
import { buildDossiers, DossierTarget } from './dossier-list';

/**
 * De werkbak (docs/ONTWERP-DOSSIERS.md, De werkbak): alle dossiers van deze repository. Bovenaan
 * wat op de gebruiker wacht, daaronder de agents die bezig zijn, rechts wat geen taak is en alleen
 * opgezocht wordt; dat opent als pagina, met een tab naast Dossiers.
 *
 * Elke rij opent zijn dossier: review, Your work, conflict of question. Een agent die alleen bezig
 * is, opent de cockpit. Zolang de werkbak open is, kijken de cockpit en de
 * wachtrij elke paar seconden opnieuw, zoals in de cockpit zelf.
 */
@Component({
  selector: 'app-dossiers-page',
  imports: [DossierStepper, Icon, RouterLink],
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
    }),
  );
  /** Wat er wel loopt als niets op de gebruiker wacht. */
  protected readonly quiet = computed(() => {
    const working = this.overview().working.length;

    return working === 0 ? 'Your work is committed and no agent is running.' : `${plural(working, 'agent')} working.`;
  });

  constructor() {

    const destroyRef = inject(DestroyRef);

    destroyRef.onDestroy(this.worktrees.watch());
    destroyRef.onDestroy(this.queue.watch());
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
