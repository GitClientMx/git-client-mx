import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, Contributions } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { contributionGrid, dayTitle } from './contribution-grid';

/**
 * Hoeveel je committe, per dag over het laatste jaar, als raster van vakjes zoals op een forge: hoe donkerder, hoe meer. Alleen
 * deze repository en alleen wat lokaal op een branch, remote branch of tag staat; de forge wordt er niet voor gevraagd. Telt
 * opnieuw als HEAD verschuift.
 */
@Component({
  selector: 'app-contribution-graph',
  templateUrl: './contribution-graph.html',
  styleUrl: './contribution-graph.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ContributionGraph {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);

  protected readonly data = signal<Contributions | null>(null);
  protected readonly grid = computed(() => contributionGrid(this.data()?.days ?? {}, new Date()));
  protected readonly title = dayTitle;
  protected readonly levels = [0, 1, 2, 3, 4];
  protected readonly summary = computed(() => {
    const data = this.data();

    if (data === null) {
      return 'Counting…';
    }

    return `${plural(data.total, 'commit')}${data.email === '' ? '' : ' by you'} in the last 12 months`;
  });

  /** De repository en de commit waar HEAD staat: verandert een van beide, dan telt hij opnieuw. */
  private readonly key = computed(() => `${this.repositories.repository()?.root ?? ''}|${this.changes.status()?.head.commit ?? ''}`);

  constructor() {

    effect(() => {
      this.key();
      untracked(() => void this.load());
    });
  }

  private async load(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      this.data.set(await this.backend.contributions(root));
    } catch {
      // De grafiek is bijzaak: zonder telling blijft hij leeg.
      this.data.set({ days: {}, total: 0, email: '' });
    }
  }
}
