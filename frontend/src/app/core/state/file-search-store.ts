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
  private readonly patternState = signal<RegExp | null>(null);
  private readonly runningState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private current: Operation<FileSearch> | null = null;

  /** De laatste uitslag, of `null` zolang er niet gezocht is. */
  readonly result = this.resultState.asReadonly();
  /** Waar de uitslag over gaat, voor de kop ("naald" in 3 repositories). */
  readonly searched = this.searchedState.asReadonly();
  /** Hoe de treffers in de tekst oplichten: zoals er gezocht is, niet zoals het formulier nu staat. `null` als dat niet kan. */
  readonly pattern = this.patternState.asReadonly();
  readonly running = this.runningState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De treffers per repository en daarbinnen per bestand, in de volgorde van de uitslag. */
  readonly groups = computed(() => {
    const groups = new Map<string, FileGroup>();

    for (const match of this.resultState()?.matches ?? []) {
      const group = groups.get(match.repository) ?? { repository: match.repository, name: match.name, files: [], count: 0 };
      let file = group.files.at(-1)?.path === match.path ? group.files.at(-1) : group.files.find((candidate) => candidate.path === match.path);

      if (file === undefined) {
        file = { path: match.path, matches: [] };
        group.files.push(file);
      }

      file.matches.push(match);
      group.count++;
      groups.set(match.repository, group);
    }

    return [...groups.values()];
  });

  /** Het aantal bestanden met een treffer, over alle repositories. */
  readonly fileCount = computed(() => this.groups().reduce((total, group) => total + group.files.length, 0));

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
        this.patternState.set(highlightPattern(query, this.regex(), this.caseSensitive()));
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

/** De treffers van één repository, per bestand. */
export interface FileGroup {
  repository: string;
  name: string;
  files: { path: string; matches: FileSearch['matches'] }[];
  count: number;
}

/**
 * De uitdrukking waarmee de treffers in de tekst oplichten. git grep leest extended POSIX; dat komt voor gewone
 * zoekopdrachten overeen met JavaScript. Past een uitdrukking daar niet, dan lichten we niets op (de treffers blijven).
 */
function highlightPattern(query: string, regex: boolean, caseSensitive: boolean): RegExp | null {

  try {
    return new RegExp(regex ? query : query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), caseSensitive ? 'g' : 'gi');
  } catch {
    return null;
  }
}
