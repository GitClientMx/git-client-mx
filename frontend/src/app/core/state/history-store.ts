import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitDetails, CommitFile, FileDiff, ImagePair, HistoryQuery, LogEntry, LogPage, SearchProgress } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { Latest } from './latest';

/** Hoeveel commits er per keer geladen worden. */
export const PAGE_SIZE = 300;

/** Hoe vaak (ms) tijdens het zoeken in de wijzigingen gevraagd wordt hoe ver de backend is. */
export const PROGRESS_INTERVAL = 500;

const ALL_KEY = 'history-all';

/**
 * De historie van de geopende repository: de commits (in pagina's, met graph), de gekozen commit
 * met zijn bestanden, en de diff van het gekozen bestand.
 *
 * De historie laadt pas als de weergave voor het eerst getoond wordt, en ververst daarna bij
 * `repo:changed`. Is het begin van de log dan nog hetzelfde, dan blijft alles staan.
 *
 * Zoeken in de wijzigingen zelf (`content`, git log -S of -G) kan op een grote repository lang
 * duren. Een nieuwe zoekopdracht breekt de vorige daarom af, en `cancel()` breekt hem zo af.
 */
@Injectable({ providedIn: 'root' })
export class HistoryStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly queryState = signal<HistoryQuery>({ all: readAll(), text: '', author: '', path: '', content: '', contentRegex: false, hiddenRefs: [], pinnedRefs: [], onlyRefs: [] });
  private readonly entriesState = signal<LogEntry[]>([]);
  private readonly hasMoreState = signal(false);
  private readonly graphState = signal(true);
  private readonly loadingState = signal(false);
  private readonly loadingSinceState = signal<number | null>(null);
  private readonly cancelledState = signal(false);
  private readonly progressState = signal<SearchProgress | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedState = signal<string | null>(null);
  private readonly detailsState = signal<CommitDetails | null>(null);
  private readonly matchesState = signal<readonly string[]>([]);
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
  private readonly detailsRequest = new Latest();
  private readonly matchesRequest = new Latest();
  private readonly diffRequest = new Latest();
  /** De pagina die nu laadt, om hem af te breken; `null` als er niets laadt. */
  private inflight: AbortController | null = null;
  /** Een verversing die tijdens het laden binnenkwam; die doen we na afloop alsnog. */
  private refreshPending = false;
  private activated = false;
  /** De repository waarvan de bewaarde verborgen en vastgepinde branches al in de query staan; `null`: nog niet geladen. */
  private viewRoot: string | null = null;
  /** De klok die de voortgang van het zoeken ophaalt; `null` als er niet gezocht wordt. */
  private progressTimer: ReturnType<typeof setInterval> | null = null;

  readonly query = this.queryState.asReadonly();
  readonly entries = this.entriesState.asReadonly();
  readonly hasMore = this.hasMoreState.asReadonly();
  /** Onwaar bij een gefilterde historie: dan is er geen graph. */
  readonly graph = this.graphState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  /** Sinds wanneer (Date.now()) de pagina laadt die nu laadt; `null` als er niets laadt. */
  readonly loadingSince = this.loadingSinceState.asReadonly();
  /** Of het laden met `cancel()` is afgebroken; wat er al was, staat er nog. */
  readonly cancelled = this.cancelledState.asReadonly();
  /** Hoeveel commits de zoekopdracht in de wijzigingen al doorzocht heeft; `null` zolang dat niet bekend is. */
  readonly progress = this.progressState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly selected = this.selectedState.asReadonly();
  readonly details = this.detailsState.asReadonly();
  /** De paden van de bestanden in de gekozen commit met een treffer voor de zoekopdracht in de inhoud. */
  readonly matches = this.matchesState.asReadonly();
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

    return query.text !== '' || query.author !== '' || query.path !== '' || query.content !== '';
  });
  /** Of er nu in de wijzigingen zelf gezocht wordt; dat kan lang duren. */
  readonly searching = computed(() => this.loadingState() && this.queryState().content !== '');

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

    const current = this.queryState();
    const next = { ...current, ...change };

    if (sameQuery(next, current)) {
      return;
    }

    this.queryState.set(next);
    writeAll(next.all);

    // Een keuze van de gebruiker geldt, ook als de bewaarde nog niet geladen was.
    if (change.hiddenRefs !== undefined || change.pinnedRefs !== undefined || change.onlyRefs !== undefined) {
      this.viewRoot = this.root();
    }

    // Alleen tekst of regex gekozen, zonder zoekterm: de lijst blijft dezelfde.
    if (next.content === '' && sameQuery({ ...next, contentRegex: current.contentRegex }, current)) {
      return;
    }

    if (next.content !== current.content || next.contentRegex !== current.contentRegex) {
      void this.refreshMatches();
    }

    void this.reload();
  }

  /** Breekt het laden af, zoals een trage zoekopdracht in de wijzigingen; wat er al stond, blijft staan. */
  cancel(): void {

    if (this.inflight === null) {
      return;
    }

    this.inflight.abort();
    this.inflight = null;
    // Het antwoord (een afgebroken aanroep) hoort bij een achterhaalde start: geen foutmelding.
    this.generation++;
    this.loadingState.set(false);
    this.loadingSinceState.set(null);
    // Anders laadt het scrollen naar het einde de volgende pagina, en zoekt git meteen weer verder.
    this.stopProgress();
    this.hasMoreState.set(false);
    this.cancelledState.set(true);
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

    // Eerst weten welke branches verborgen zijn, anders laadt de lijst eerst alles en dan pas de rest.
    if (this.viewRoot !== root) {
      this.loadingState.set(true);
      await this.loadView(root);

      if (generation !== this.generation) {
        return;
      }
    }

    const page = await this.fetch(root, 0, generation);

    if (page !== null) {
      this.apply(page, []);
    }

    this.flushRefresh();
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

    this.flushRefresh();
  }

  /** Haalt de bewaarde verborgen en vastgepinde branches van de repository op en zet ze in de query, zonder te laden. */
  private async loadView(root: string): Promise<void> {

    try {
      const view = await this.backend.graphView(root);

      // Intussen al gekozen: die keuze gaat voor.
      if (this.viewRoot === root) {
        return;
      }

      this.queryState.update((query) => ({ ...query, hiddenRefs: view.hidden, pinnedRefs: view.pinned, onlyRefs: view.only }));
    } catch {
      // Zonder bewaarde keuze toont de graph alles.
    }

    this.viewRoot = root;
  }

  /** Kiest een commit en laadt zijn details. */
  async select(hash: string | null): Promise<void> {

    const root = this.root();
    const isCurrent = this.detailsRequest.next();
    const matchesCurrent = this.matchesRequest.next();

    this.selectedState.set(hash);
    this.detailsErrorState.set(null);
    this.selectFile(null);

    if (hash === null || root === null) {
      this.detailsState.set(null);
      this.matchesState.set([]);

      return;
    }

    try {
      const [details, matches] = await Promise.all([this.backend.commitDetails(root, hash), this.findMatches(root, hash)]);

      if (isCurrent()) {
        this.detailsState.set(details);

        if (matchesCurrent()) {
          this.matchesState.set(matches);
        }

        // Bij een zoekopdracht in de wijzigingen: meteen het bestand met de treffer.
        this.selectFile(details.files.find((file) => matches.includes(file.path)) ?? details.files[0] ?? null);
      }
    } catch (error) {
      if (isCurrent()) {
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

    // Een zoekopdracht in de wijzigingen niet: git zou dan bij elke stage, commit of fetch opnieuw
    // door de hele historie zoeken, en een afgebroken zoekopdracht begon vanzelf weer.
    if (root === null || this.queryState().content !== '') {
      return;
    }

    // Tijdens het laden: onthouden en na afloop alsnog doen, anders blijft de lijst achter.
    if (this.loadingState()) {
      this.refreshPending = true;

      return;
    }

    const generation = ++this.generation;
    const page = await this.fetch(root, 0, generation);

    if (page === null) {
      return;
    }

    const current = this.entriesState();

    // Alles laten staan. De backend weet nu alleen de eerste pagina; vraagt loadMore straks een
    // verdere offset, dan rekent hij de graph zelf tot daar opnieuw uit. Is dit de hele historie,
    // dan moet de lijst even lang zijn: anders blijven verdwenen commits als spookcommits staan.
    const sameLength = page.hasMore || current.length === page.entries.length;

    if (sameLength && page.entries.every((entry, i) => current[i] !== undefined && sameEntry(entry, current[i]))) {
      this.flushRefresh();

      return;
    }

    this.apply(page, []);

    const selected = this.selectedState();

    if (selected !== null && !page.entries.some((entry) => entry.hash === selected)) {
      void this.select(null);
    }

    this.flushRefresh();
  }

  private flushRefresh(): void {

    if (this.refreshPending && !this.loadingState()) {
      this.refreshPending = false;
      void this.refresh();
    }
  }

  private async fetch(root: string, offset: number, generation: number): Promise<LogPage | null> {

    // Een nieuwe start breekt de vorige af: anders zoekt git daar nog minuten door, voor niets.
    this.inflight?.abort();

    const controller = new AbortController();

    this.inflight = controller;
    this.loadingState.set(true);
    this.loadingSinceState.set(Date.now());
    this.cancelledState.set(false);
    this.startProgress(root);

    try {
      const page = await this.backend.log(root, this.queryState(), offset, PAGE_SIZE, controller.signal);

      return generation === this.generation && root === this.root() ? page : null;
    } catch (error) {
      if (generation === this.generation) {
        this.errorState.set(toAppError(error));
      }

      return null;
    } finally {
      if (this.inflight === controller) {
        this.inflight = null;
      }

      if (generation === this.generation) {
        this.loadingState.set(false);
        this.loadingSinceState.set(null);
        this.stopProgress();
      }
    }
  }

  /**
   * Vraagt tijdens een zoekopdracht in de wijzigingen elke halve seconde hoe ver de backend is. Git
   * zelf geeft geen voortgang; de backend zoekt in stappen en telt de commits die klaar zijn.
   */
  private startProgress(root: string): void {

    this.stopProgress();

    if (this.queryState().content === '') {
      return;
    }

    this.progressTimer = setInterval(() => {
      void this.backend
        .searchProgress(root)
        .then((progress) => {
          // Pas tonen als de lijst van commits er is; en niet meer na afloop.
          if (this.progressTimer !== null && progress.total > 0) {
            this.progressState.set(progress);
          }
        })
        .catch(() => undefined);
    }, PROGRESS_INTERVAL);
  }

  private stopProgress(): void {

    if (this.progressTimer !== null) {
      clearInterval(this.progressTimer);
      this.progressTimer = null;
    }

    this.progressState.set(null);
  }

  /** De bestanden in een commit met een treffer voor de zoekopdracht in de inhoud; leeg zonder zoekopdracht of bij een fout. */
  private async findMatches(root: string, hash: string): Promise<string[]> {

    const { content, contentRegex } = this.queryState();

    if (content === '') {
      return [];
    }

    return this.backend.contentMatches(root, hash, content, contentRegex).catch(() => []);
  }

  /** Na een andere zoekopdracht in de inhoud: de treffers van de gekozen commit opnieuw. */
  private async refreshMatches(): Promise<void> {

    const isCurrent = this.matchesRequest.next();
    const root = this.root();
    const hash = this.selectedState();

    if (root === null || hash === null) {
      return;
    }

    const matches = await this.findMatches(root, hash);

    if (isCurrent()) {
      this.matchesState.set(matches);
    }
  }

  private apply(page: LogPage, before: LogEntry[]): void {

    this.entriesState.set([...before, ...page.entries]);
    this.hasMoreState.set(page.hasMore);
    this.graphState.set(page.graph);
    this.errorState.set(null);
  }

  private reset(root: string | null): void {

    this.inflight?.abort();
    this.inflight = null;
    this.refreshPending = false;
    this.generation++;
    this.activated = false;
    this.entriesState.set([]);
    this.hasMoreState.set(false);
    this.errorState.set(null);
    this.loadingState.set(false);
    this.loadingSinceState.set(null);
    this.stopProgress();
    this.cancelledState.set(false);
    void this.select(null);

    // De verborgen en vastgepinde branches horen bij een repository (zie GraphViewStore).
    this.queryState.update((query) => ({ ...query, hiddenRefs: [], pinnedRefs: [], onlyRefs: [] }));
    this.viewRoot = null;

    if (root === null) {
      this.queryState.update((query) => ({ ...query, text: '', author: '', path: '', content: '' }));
    }
  }

  private async loadDiff(): Promise<void> {

    const isCurrent = this.diffRequest.next();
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
      const images = (diff.binary || diff.lfs !== null) && isImagePath(file.path) ? await this.backend.commitImages(root, hash, file.path, file.origPath).catch(() => null) : null;

      if (isCurrent()) {
        this.diffState.set(diff);
        this.imagesState.set(images);
        this.diffErrorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.diffState.set(null);
        this.imagesState.set(null);
        this.diffErrorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.diffLoadingState.set(false);
      }
    }
  }
}

function sameQuery(a: HistoryQuery, b: HistoryQuery): boolean {

  return a.all === b.all && a.text === b.text && a.author === b.author && a.path === b.path && a.content === b.content && a.contentRegex === b.contentRegex &&
    sameList(a.hiddenRefs, b.hiddenRefs) && sameList(a.pinnedRefs, b.pinnedRefs) && sameList(a.onlyRefs, b.onlyRefs);
}

function sameList(a: string[], b: string[]): boolean {

  return a.length === b.length && a.every((value, i) => value === b[i]);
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
