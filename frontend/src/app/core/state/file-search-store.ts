import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, FileSearch, Operation } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/**
 * Zoeken in bestanden (ROADMAP 52): git grep in de werkmap van de repository van de tab, of van alle repositories
 * die open of recent zijn. Alleen lezen en afbreekbaar. De uitslag blijft staan als je naar een resultaat gaat en
 * terugkomt, zodat je door de lijst kunt werken.
 */
@Injectable({ providedIn: 'root' })
export class FileSearchStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** Wat er gezocht wordt, en hoe: de velden van het formulier. */
  readonly query = signal('');
  readonly regex = signal(false);
  readonly caseSensitive = signal(false);
  readonly allRepositories = signal(false);

  private readonly resultState = signal<FileSearch | null>(null);
  private readonly searchedState = signal('');
  private readonly runningState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private current: Operation<FileSearch> | null = null;

  /** De laatste uitslag, of `null` zolang er niet gezocht is. */
  readonly result = this.resultState.asReadonly();
  /** Waar de uitslag over gaat, voor de kop ("naald" in 3 repositories). */
  readonly searched = this.searchedState.asReadonly();
  readonly running = this.runningState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De treffers per repository, in de volgorde van de uitslag. */
  readonly groups = computed(() => {
    const groups = new Map<string, { repository: string; name: string; matches: FileSearch['matches'] }>();

    for (const match of this.resultState()?.matches ?? []) {
      const group = groups.get(match.repository) ?? { repository: match.repository, name: match.name, matches: [] };

      group.matches.push(match);
      groups.set(match.repository, group);
    }

    return [...groups.values()];
  });

  /** Zoekt wat er in het formulier staat. Een lopende zoekopdracht stopt eerst. */
  async run(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const query = this.query();

    if (root === undefined || query.trim() === '') {
      return;
    }

    this.current?.cancel();

    const running = this.backend.searchFiles(root, {
      query,
      regex: this.regex(),
      caseSensitive: this.caseSensitive(),
      all: this.allRepositories(),
    });

    this.current = running;
    this.runningState.set(true);
    this.errorState.set(null);

    try {
      const result = await running.result;

      if (this.current === running) {
        this.resultState.set(result);
        this.searchedState.set(query);
      }
    } catch (error) {
      const appError = toAppError(error);

      // Annuleren (ook door een nieuwe zoekopdracht) is geen fout om te tonen.
      if (this.current === running && appError.code !== 'cancelled') {
        this.errorState.set(appError);
      }
    } finally {
      if (this.current === running) {
        this.current = null;
        this.runningState.set(false);
      }
    }
  }

  /** Stopt de lopende zoekopdracht; wat al binnen was, komt niet meer. */
  cancel(): void {

    this.current?.cancel();
  }
}
