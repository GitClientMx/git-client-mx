import { Injectable, computed, inject, signal } from '@angular/core';

import { CommitStore } from '../../core/state/commit-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { CoAuthorEntry, mergeCoAuthors } from '../../shared/co-authors';
import { readStoredJson, writeStoredJson } from '../../shared/storage';

const RECENT_CO_AUTHORS_KEY = 'commit.recentCoAuthors';
const RECENT_CO_AUTHORS_LIMIT = 20;

/** Eerder gekozen mede-auteurs, nieuwste eerst; leeg als de browseropslag niet werkt. */
function loadRecentCoAuthors(): CoAuthorEntry[] {

  try {
    const parsed = readStoredJson(RECENT_CO_AUTHORS_KEY) as Partial<CoAuthorEntry>[] | null;

    if (!Array.isArray(parsed)) {
      return [];
    }

    return parsed
      .filter((item): item is CoAuthorEntry => typeof item?.name === 'string' && typeof item?.email === 'string')
      .map((item) => ({ name: item.name, email: item.email, commits: 0 }));
  } catch {
    return [];
  }
}

/** Bewaart de gekozen mede-auteurs, hoogstens RECENT_CO_AUTHORS_LIMIT. */
function saveRecentCoAuthors(authors: readonly CoAuthorEntry[]): void {

  writeStoredJson(RECENT_CO_AUTHORS_KEY, authors.slice(0, RECENT_CO_AUTHORS_LIMIT));
}

/**
 * Wie er als mede-auteur te kiezen is: eerder gekozen (bewaard in de browseropslag) en wie recent committe in de open
 * repository. Die laatste lijst haalt `load` één keer per repository op; een fout laat alleen de eerder gekozen over.
 */
@Injectable({ providedIn: 'root' })
export class CoAuthorSuggestions {

  private readonly commits = inject(CommitStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly recent = signal<CoAuthorEntry[]>(loadRecentCoAuthors());
  private readonly history = signal<{ root: string | null; authors: CoAuthorEntry[] }>({ root: null, authors: [] });

  /** Eerder gekozen eerst, dan wie recent committe in de open repository. */
  readonly all = computed(() => {
    const history = this.history();

    return mergeCoAuthors(this.recent(), history.root === this.repositories.root() ? history.authors : []);
  });

  /** Haalt de auteurs van de recente commits op, als dat voor de open repository nog niet gebeurd is. */
  async load(): Promise<void> {

    const root = this.repositories.root();

    if (root === null || this.history().root === root) {
      return;
    }

    this.history.set({ root, authors: [] });

    const authors = await this.commits.coAuthorSuggestions();

    if (this.history().root === root) {
      this.history.set({ root, authors });
    }
  }

  /** Onthoudt de mede-auteurs van een geslaagde commit, nieuwste eerst, voor de keuzelijst van de volgende. */
  remember(used: readonly CoAuthorEntry[]): void {

    if (used.length > 0) {
      this.recent.set(mergeCoAuthors(used, this.recent()).slice(0, RECENT_CO_AUTHORS_LIMIT));
      saveRecentCoAuthors(this.recent());
    }
  }
}
