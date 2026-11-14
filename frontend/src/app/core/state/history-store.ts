import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitDetails, CommitFile, FileDiff, ImagePair, HistoryQuery, LogEntry, LogPage } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';

/** Hoeveel commits er per keer geladen worden. */
export const PAGE_SIZE = 300;

const ALL_KEY = 'history-all';

/**
 * De historie van de geopende repository: de commits (in pagina's, met graph), de gekozen commit
 * met zijn bestanden, en de diff van het gekozen bestand.
 *
 * De historie laadt pas als de weergave voor het eerst getoond wordt, en ververst daarna bij
 * `repo:changed`. Is het begin van de log dan nog hetzelfde, dan blijft alles staan.
 */
@Injectable({ providedIn: 'root' })
export class HistoryStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly queryState = signal<HistoryQuery>({ all: readAll(), text: '', author: '', path: '' });
  private readonly entriesState = signal<LogEntry[]>([]);
  private readonly hasMoreState = signal(false);
  private readonly graphState = signal(true);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedState = signal<string | null>(null);
  private readonly detailsState = signal<CommitDetails | null>(null);
  private readonly detailsErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly preferences = inject(DiffPreferences);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** Verhoogd bij elke nieuwe start; antwoorden van een eerdere start worden genegeerd. */
  private generation = 0;
  private detailsRequest = 0;
  private diffRequest = 0;
  private activated = false;

  readonly query = this.queryState.asReadonly();
  readonly entries = this.entriesState.asReadonly();
  readonly hasMore = this.hasMoreState.asReadonly();
  /** Onwaar bij een gefilterde historie: dan is er geen graph. */
  readonly graph = this.graphState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly selected = this.selectedState.asReadonly();
  readonly details = this.detailsState.asReadonly();
  readonly detailsError = this.detailsErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  /** Bij een gewijzigde afbeelding: voor en na. */
  readonly images = this.imagesState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();

  /** De breedste rij van de graph tot nu toe, in banen. */
  readonly graphWidth = computed(() => this.entriesState().reduce((widest, entry) => Math.max(widest, entry.graph.width), 1));
  /** Of er gefilterd wordt. */
  readonly filtered = computed(() => {
    const query = this.queryState();

    return query.text !== '' || query.author !== '' || query.path !== '';
  });

  constructor() {

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => void this.loadDiff());
    });

    // Alleen bij een andere repository opnieuw beginnen. De eerste keer dat dit effect draait,
    // is de root nog dezelfde als bij het maken van de store; een reset zou dan het laden afbreken
    // dat activate() net gestart heeft.
    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.reset(root));
      }
    });

    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.root() && this.activated) {
        void this.refresh();
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  /** Laadt de historie als dat nog niet gebeurd is; de weergave roept dit aan bij het tonen. */
  activate(): void {

    if (!this.activated) {
      this.activated = true;
      void this.reload();
    }
  }

  /** Past de zoekopdracht aan en laadt opnieuw. */
  setQuery(change: Partial<HistoryQuery>): void {

    const next = { ...this.queryState(), ...change };
    const current = this.queryState();

    if (next.all === current.all && next.text === current.text && next.author === current.author && next.path === current.path) {
      return;
    }

    this.queryState.set(next);
    writeAll(next.all);
    void this.reload();
  }

  /** Begint opnieuw vanaf de nieuwste commit. */
  async reload(): Promise<void> {

    const root = this.root();
    const generation = ++this.generation;

    this.entriesState.set([]);
    this.hasMoreState.set(false);
    this.errorState.set(null);

    if (root === null) {
      return;
    }

    const page = await this.fetch(root, 0, generation);

    if (page !== null) {
      this.apply(page, []);
    }
  }

  /** Laadt de volgende pagina, als die er is en er niet al een geladen wordt. */
  async loadMore(): Promise<void> {

    const root = this.root();

    if (root === null || !this.hasMoreState() || this.loadingState()) {
      return;
    }

    const page = await this.fetch(root, this.entriesState().length, this.generation);

    if (page !== null) {
      this.apply(page, this.entriesState());
    }
  }

  /** Kiest een commit en laadt zijn details. */
  async select(hash: string | null): Promise<void> {

    const root = this.root();
    const request = ++this.detailsRequest;

    this.selectedState.set(hash);
    this.detailsErrorState.set(null);
    this.selectFile(null);

    if (hash === null || root === null) {
      this.detailsState.set(null);

      return;
    }

    try {
      const details = await this.backend.commitDetails(root, hash);

      if (request === this.detailsRequest) {
        this.detailsState.set(details);
        this.selectFile(details.files[0] ?? null);
      }
    } catch (error) {
      if (request === this.detailsRequest) {
        this.detailsState.set(null);
        this.detailsErrorState.set(toAppError(error));
      }
    }
  }

  /** Kiest een bestand in de gekozen commit en laadt de diff ervan. */
  selectFile(file: CommitFile | null): void {

    this.selectedFileState.set(file);
    void this.loadDiff();
  }

  /**
   * Haalt het begin van de log opnieuw op. Is dat gelijk aan wat er staat, dan blijft alles staan
   * (ook verder geladen pagina's en de scrollpositie); anders begint de lijst opnieuw.
   */
  private async refresh(): Promise<void> {

    const root = this.root();

    if (root === null || this.loadingState()) {
      return;
    }

    const generation = ++this.generation;
    const page = await this.fetch(root, 0, generation);

    if (page === null) {
      return;
    }

    const current = this.entriesState();

    // Alles laten staan. De backend weet nu alleen de eerste pagina; vraagt loadMore straks een
    // verdere offset, dan rekent hij de graph zelf tot daar opnieuw uit.
    if (page.entries.every((entry, i) => current[i] !== undefined && sameEntry(entry, current[i]))) {
      return;
    }

    this.apply(page, []);

    const selected = this.selectedState();

    if (selected !== null && !page.entries.some((entry) => entry.hash === selected)) {
      void this.select(null);
    }
  }

  private async fetch(root: string, offset: number, generation: number): Promise<LogPage | null> {

    this.loadingState.set(true);

    try {
      const page = await this.backend.log(root, this.queryState(), offset, PAGE_SIZE);

      return generation === this.generation && root === this.root() ? page : null;
    } catch (error) {
      if (generation === this.generation) {
        this.errorState.set(toAppError(error));
      }

      return null;
    } finally {
      if (generation === this.generation) {
        this.loadingState.set(false);
      }
    }
  }

  private apply(page: LogPage, before: LogEntry[]): void {

    this.entriesState.set([...before, ...page.entries]);
    this.hasMoreState.set(page.hasMore);
    this.graphState.set(page.graph);
    this.errorState.set(null);
  }

  private reset(root: string | null): void {

    this.generation++;
    this.activated = false;
    this.entriesState.set([]);
    this.hasMoreState.set(false);
    this.errorState.set(null);
    this.loadingState.set(false);
    void this.select(null);

    if (root === null) {
      this.queryState.update((query) => ({ ...query, text: '', author: '', path: '' }));
    }
  }

  private async loadDiff(): Promise<void> {

    const request = ++this.diffRequest;
    const root = this.root();
    const hash = this.selectedState();
    const file = this.selectedFileState();

    if (root === null || hash === null || file === null) {
      this.diffState.set(null);
      this.diffErrorState.set(null);
      this.diffLoadingState.set(false);

      return;
    }

    this.diffLoadingState.set(true);

    try {
      const diff = await this.backend.commitDiff(root, hash, file.path, file.origPath, this.preferences.ignoreWhitespace());
      const images = diff.binary && isImagePath(file.path) ? await this.backend.commitImages(root, hash, file.path, file.origPath).catch(() => null) : null;

      if (request === this.diffRequest) {
        this.diffState.set(diff);
        this.imagesState.set(images);
        this.diffErrorState.set(null);
      }
    } catch (error) {
      if (request === this.diffRequest) {
        this.diffState.set(null);
        this.imagesState.set(null);
        this.diffErrorState.set(toAppError(error));
      }
    } finally {
      if (request === this.diffRequest) {
        this.diffLoadingState.set(false);
      }
    }
  }
}

/** Gelijk genoeg om te laten staan: dezelfde commit met dezelfde refs. */
function sameEntry(a: LogEntry, b: LogEntry): boolean {

  return a.hash === b.hash && a.refs.length === b.refs.length && a.refs.every((ref, i) => ref.name === b.refs[i].name && ref.current === b.refs[i].current);
}

function readAll(): boolean {

  try {
    return localStorage.getItem(ALL_KEY) !== 'false';
  } catch {
    return true;
  }
}

function writeAll(all: boolean): void {

  try {
    localStorage.setItem(ALL_KEY, String(all));
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
