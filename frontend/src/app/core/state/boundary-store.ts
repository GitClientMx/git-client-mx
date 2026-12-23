import { Injectable, inject } from '@angular/core';

import { AppError } from '../wails/app-error';
import { AgentBoundary, Backend } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';
import { RepositoryResource } from './repository-resource';
import { WorktreeStore } from './worktree-store';

/**
 * De grenzen voor agents van de repository in de tab (`BoundaryService` in Go): paden waar een
 * agent niet zonder akkoord aan komt, met de reden. Ze staan in de instellingen van de app, niet
 * in de repository, en gelden voor alle worktrees.
 *
 * Alleen de gebruiker verandert ze, in deze app; opnieuw kijken op een vaste tijd is dus niet nodig.
 */
@Injectable({ providedIn: 'root' })
export class BoundaryStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);

  private readonly root = this.repositories.root;
  // Zonder grenzen werkt de cockpit gewoon; de knop zegt dan "No boundaries".
  private readonly list = new RepositoryResource<AgentBoundary[]>(this.root, (root) => this.backend.agentBoundaries(root), [], { clearOnError: true });
  /** Bewaren; de fout gaat terug naar de dialoog, die er zelf iets mee doet. */
  private readonly action = new ActionState();

  /** De grenzen, in de volgorde van de gebruiker. */
  readonly boundaries = this.list.value;
  /** Of er net bewaard wordt. */
  readonly busy = this.action.busy;

  load(): Promise<void> {

    return this.list.reload();
  }

  /**
   * Bewaart de grenzen in deze volgorde, en laadt daarna de worktrees opnieuw, zodat de markering
   * in de cockpit klopt. Daar wacht het niet op: met een paar agents duurt dat seconden, en de
   * dialoog die bewaart, hoort meteen dicht te gaan.
   *
   * @returns `null` als het lukte, anders de fout, zodat de dialoog open kan blijven met de invoer.
   */
  async save(boundaries: AgentBoundary[]): Promise<AppError | null> {

    const root = this.root();

    if (root === null || this.busy()) {
      return null;
    }

    this.list.invalidate();

    const result = await this.action.run(() => this.backend.saveAgentBoundaries(root, boundaries), { report: () => false });

    if (!result.ok) {
      return result.error;
    }

    this.list.set(result.value);

    void this.worktrees.load(true);

    return null;
  }
}
