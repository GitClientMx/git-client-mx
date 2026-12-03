import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { AgentBoundary, Backend } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';
import { WorktreeStore } from './worktree-store';
import { onRepositoryChange } from './on-repository-change';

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

  private readonly list = new Resource<AgentBoundary[]>([], { clearOnError: true });
  private readonly busyState = signal(false);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De grenzen, in de volgorde van de gebruiker. */
  readonly boundaries = this.list.value;
  /** Of er net bewaard wordt. */
  readonly busy = this.busyState.asReadonly();

  constructor() {

    onRepositoryChange(this.root, () => {
      this.list.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });
  }

  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    // Zonder grenzen werkt de cockpit gewoon; de knop zegt dan "No boundaries".
    await this.list.load(() => this.backend.agentBoundaries(root));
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

    if (root === null || this.busyState()) {
      return null;
    }

    this.busyState.set(true);
    this.list.invalidate();

    try {
      this.list.set(await this.backend.saveAgentBoundaries(root, boundaries));
    } catch (error) {
      return toAppError(error);
    } finally {
      this.busyState.set(false);
    }

    void this.worktrees.load(true);

    return null;
  }
}
