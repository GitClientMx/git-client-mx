import { DestroyRef, Injectable, inject, signal } from '@angular/core';

import { AgentRound, Backend, BackendEvent } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** De sleutel van een map: zonder richting van de schuine strepen, hoofdletters of slash aan het eind (Windows). */
export function folderKey(path: string): string {

  return path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();
}

/**
 * De rondes van de agents (ROADMAP 115 en 116): per worktree de opdracht, de commits en de testuitslag na elke beurt. De
 * build strip en de tijdlijn per prompt lezen hier allebei uit; een ronde die begint of klaar is, laadt de worktree opnieuw.
 */
@Injectable({ providedIn: 'root' })
export class AgentRoundStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly byFolder = signal<ReadonlyMap<string, readonly AgentRound[]>>(new Map());

  constructor() {

    // Alleen voor worktrees waarvan de rondes al eens geladen zijn: die worden bijgehouden.
    const stopListening = this.backend.on(BackendEvent.AgentRoundChanged, (path) => {
      if (this.byFolder().has(folderKey(path))) {
        void this.load(path);
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  /** De rondes van de worktree op `path`, de nieuwste eerst; leeg tot ze geladen zijn. */
  rounds(path: string): readonly AgentRound[] {

    return this.byFolder().get(folderKey(path)) ?? [];
  }

  /** Laadt de rondes van de worktree op `path`, en houdt ze voortaan bij. */
  async load(path: string): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const rounds = await this.backend.agentRounds(root, path);

      this.byFolder.update((current) => new Map(current).set(folderKey(path), rounds));
    } catch {
      // Zonder rondes blijft de strip leeg; de worktree kan net weg zijn.
    }
  }
}
