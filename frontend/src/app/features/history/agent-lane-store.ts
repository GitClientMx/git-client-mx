import { Injectable, computed, inject } from '@angular/core';

import { HistoryStore } from '../../core/state/history-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { MergeDossierContext } from '../worktrees/merge-dossier-dialog';
import { AgentLanePreferences } from './agent-lane-preferences';
import { AgentChain, agentChains, agentTags, buildAgentLanes } from './agent-lanes';

/**
 * Wat de graph in Historie van de agents weet: de labels en kleuren per commit, en de lijst voor het
 * filter Only agents. De gegevens komen uit de worktree-lijst en de wachtrij die er al zijn; er is geen
 * eigen aanroep en geen git per commit. Zonder agent-worktrees is alles leeg en blijft de graph zoals hij was.
 */
@Injectable({ providedIn: 'root' })
export class AgentLaneStore {

  private readonly history = inject(HistoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly preferences = inject(AgentLanePreferences);
  private readonly repositories = inject(RepositoryStore);

  private readonly tags = computed(() => agentTags(this.worktrees.worktrees(), this.queue.items(), this.worktrees.baseCommit()));

  /** Of er agent-branches zijn; alleen dan tonen de knoppen. */
  readonly available = computed(() => this.tags().length > 0);

  /** De ketens van agents in beeld, voor het filter op één keten. */
  readonly chains = computed<AgentChain[]>(() => agentChains(this.tags()));

  /** De gekozen keten, of `null` als er geen is gekozen of hij niet meer bestaat. */
  readonly chain = computed(() => this.chains().find((candidate) => candidate.root === this.preferences.chain()) ?? null);

  /** Of alleen de commits van agents getoond worden. */
  readonly only = computed(() => this.available() && this.preferences.only());

  /** Of de lijst gefilterd is op agents, zodat de graph (met gaten) verborgen blijft. */
  readonly filtered = computed(() => this.only() || this.chain() !== null);

  /** De gelegde lanes; `null` als er niets te tonen is of als de gebruiker ze uitzette. */
  private readonly all = computed(() => {
    if (!this.available() || !(this.preferences.lanes() || this.preferences.only() || this.chain() !== null)) {
      return null;
    }

    return buildAgentLanes(this.history.entries(), this.tags(), this.worktrees.worktrees());
  });

  readonly lanes = computed(() => (this.preferences.lanes() ? this.all() : null));

  /** Wat het dossier van een agent nodig heeft, alleen om te lezen; `null` als de worktree weg is. */
  dossierOf(path: string): MergeDossierContext | null {

    const worktree = this.worktrees.worktrees().find((candidate) => candidate.path === path);
    const root = this.repositories.repository()?.root;

    if (worktree === undefined || root === undefined) {
      return null;
    }

    return { root, path, branch: worktree.branch, base: this.worktrees.base(), lines: [], queued: false, readOnly: true };
  }

  /** De commits om te tonen: alle, of met Only agents alleen die op een agent-lane of aan de kop ervan. */
  readonly entries = computed(() => {
    const entries = this.history.entries();
    const lanes = this.all();

    const chain = this.chain();

    if (lanes === null || (!this.only() && chain === null)) {
      return entries;
    }

    // Een keten laat alleen de commits en koppen van haar eigen agents zien.
    if (chain !== null) {
      const members = new Set(chain.members);

      return entries.filter((entry) => members.has(lanes.ownedBy.get(entry.hash) ?? '') || (lanes.tags.get(entry.hash) ?? []).some((tag) => members.has(tag.name)));
    }

    return entries.filter((entry) => lanes.owned.has(entry.hash) || lanes.tags.has(entry.hash));
  });
}
