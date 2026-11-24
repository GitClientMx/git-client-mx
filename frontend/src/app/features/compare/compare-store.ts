import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, CommitFile, CompareMode, Comparison, FileDiff, ImagePair, LogEntry } from '../../core/wails/backend';
import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { Latest } from '../../core/state/latest';

/** Hoeveel commits er per keer bij komen als een lijst naar het einde scrolt. */
export const COMPARE_PAGE_SIZE = 200;

/** Een kant van de commits: alleen in B (A..B), of alleen in A (B..A). */
export type CompareSideKey = 'onlyB' | 'onlyA';

/** De commits van één richting, met of er meer zijn. */
interface CommitsState {
  entries: LogEntry[];
  hasMore: boolean;
  loading: boolean;
}

const NO_COMMITS: CommitsState = { entries: [], hasMore: false, loading: false };

/** Eén commit uit de lijst, waarvan Compare even alleen de bestanden en de diff toont. */
export interface FocusedCommit {
  hash: string;
  subject: string;
  /** De eerste ouder; `null` bij de eerste commit van de repository. */
  parent: string | null;
  files: CommitFile[];
}

/** Wat er vergeleken wordt: de repository, A en B zoals de gebruiker ze koos, en de soort diff. */
export interface CompareRequest {
  root: string;
  a: string;
  b: string;
  mode: CompareMode;
  /** Het bestand om eerst te tonen (`file` in de URL); zonder: het eerste. */
  file?: string;
}

/**
 * De toestand van de weergave Compare: de vergelijking van A en B (ROADMAP 28), de commits van
 * beide richtingen in pagina's, het gekozen bestand en zijn diff.
 *
 * Hoort bij de weergave (providers van ComparePage), niet bij de app: wie Compare verlaat, laat de
 * vergelijking los. Een nieuwe vergelijking breekt de vorige af, en `cancel()` breekt hem zo af;
 * dat stopt ook git.
 */
@Injectable()
export class CompareStore {

  private readonly backend = inject(Backend);
  private readonly preferences = inject(DiffPreferences);

  private readonly requestState = signal<CompareRequest | null>(null);
  private readonly comparisonState = signal<Comparison | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly cancelledState = signal(false);
  private readonly commitsState = signal<Record<CompareSideKey, CommitsState>>({ onlyB: NO_COMMITS, onlyA: NO_COMMITS });
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly commitState = signal<FocusedCommit | null>(null);
  private readonly commitLoadingState = signal(false);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  /** De vergelijking die nu laadt, om hem af te breken; `null` als er niets laadt. */
  private inflight: AbortController | null = null;
  /** De tips waarvoor `refreshIfMoved` al ververst heeft; dezelfde tips nog eens geeft geen tweede verversing. */
  private movedKey: string | null = null;
  private readonly compareRequest = new Latest();
  private readonly diffRequest = new Latest();
  private readonly commitRequest = new Latest();

  readonly request = this.requestState.asReadonly();
  readonly comparison = this.comparisonState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** Of de vergelijking met `cancel()` is afgebroken; Refresh begint opnieuw. */
  readonly cancelled = this.cancelledState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  /** De commit waarvan alleen de bestanden getoond worden, of `null` voor de hele vergelijking. */
  readonly commit = this.commitState.asReadonly();
  readonly commitLoading = this.commitLoadingState.asReadonly();
  /** De bestanden die nu in de lijst staan: van de gekozen commit, of van de hele vergelijking. */
  readonly files = computed(() => this.commitState()?.files ?? this.comparisonState()?.files ?? []);
  readonly diff = this.diffState.asReadonly();
  readonly images = this.imagesState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();

  /** De commits in B die niet in A zitten, en andersom; zoveel als er geladen zijn. */
  readonly onlyB = computed(() => this.commitsState().onlyB.entries);
  readonly onlyA = computed(() => this.commitsState().onlyA.entries);

  constructor() {

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => void this.loadDiff());
    });
  }

  /**
   * Vergelijkt A en B. Hetzelfde verzoek nog eens doet niets, tenzij `force`: dan opnieuw, en blijft
   * het gekozen bestand staan als het er nog is (na Refresh).
   */
  async load(request: CompareRequest, force = false): Promise<void> {

    const current = this.requestState();

    if (!force && current !== null && sameRequest(current, request)) {
      // Dezelfde vergelijking met een ander bestand in de URL: alleen dat bestand kiezen.
      const wanted = request.file === undefined ? undefined : this.files().find((file) => file.path === request.file);

      if (wanted !== undefined && wanted.path !== this.selectedFileState()?.path) {
        this.selectFile(wanted);
      }

      return;
    }

    this.inflight?.abort();

    const controller = new AbortController();
    const isCurrent = this.compareRequest.next();
    const keep = force ? this.selectedFileState()?.path : request.file;

    this.inflight = controller;
    this.requestState.set(request);
    this.commitRequest.invalidate();
    this.commitState.set(null);
    this.commitLoadingState.set(false);
    this.loadingState.set(true);
    this.errorState.set(null);
    this.cancelledState.set(false);

    if (!force) {
      this.clear();
      this.movedKey = null;
    }

    try {
      const comparison = await this.backend.compare(request.root, request.a, request.b, request.mode, controller.signal);

      if (!isCurrent()) {
        return;
      }

      this.comparisonState.set(comparison);
      this.commitsState.set({
        onlyB: { entries: comparison.onlyBCommits.entries, hasMore: comparison.onlyBCommits.hasMore, loading: false },
        onlyA: { entries: comparison.onlyACommits.entries, hasMore: comparison.onlyACommits.hasMore, loading: false },
      });
      this.selectFile(comparison.files.find((file) => file.path === keep) ?? comparison.files[0] ?? null);
    } catch (error) {
      if (isCurrent()) {
        this.clear();
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (this.inflight === controller) {
        this.inflight = null;
      }

      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }

  /**
   * Ververst de vergelijking als een kant een branch of tag is die intussen verschoof: `tipOf` geeft
   * van een naam de commit waar hij nu op staat, of `null` als dat niet te zeggen is (een hash, een
   * onbekende of dubbelzinnige naam). Zo hoeft er niet bij elke verandering in de repository, zoals
   * een `git add`, een vergelijking opnieuw te lopen: alleen als de tip van A of B niet meer die is
   * waarmee de vergelijking gemaakt is. Een lopende of afgebroken vergelijking blijft met rust, en
   * dezelfde tips geven maar één keer een verversing (de lijst met branches kan achterlopen op de
   * vergelijking, bijvoorbeeld na Refresh).
   */
  refreshIfMoved(tipOf: (rev: string) => string | null): void {

    const request = this.requestState();
    const comparison = this.comparisonState();

    if (request === null || comparison === null || this.inflight !== null || this.cancelledState()) {
      return;
    }

    const tipA = tipOf(request.a);
    const tipB = tipOf(request.b);

    if ((tipA === null || tipA === comparison.a.hash) && (tipB === null || tipB === comparison.b.hash)) {
      return;
    }

    const key = JSON.stringify([request.root, request.a, tipA, request.b, tipB]);

    if (key !== this.movedKey) {
      this.movedKey = key;
      void this.load(request, true);
    }
  }

  /** Breekt een vergelijking af die nog loopt; de weergave toont dan dat hij afgebroken is. */
  cancel(): void {

    if (this.inflight === null) {
      return;
    }

    this.inflight.abort();
    this.inflight = null;
    // Het antwoord (een afgebroken aanroep) hoort niet meer bij dit verzoek.
    this.compareRequest.invalidate();
    this.loadingState.set(false);
    this.cancelledState.set(true);
  }

  /** Laadt de volgende pagina commits van één richting, als die er is en er niet al een laadt. */
  async loadMore(side: CompareSideKey): Promise<void> {

    const comparison = this.comparisonState();
    const request = this.requestState();
    const state = this.commitsState()[side];

    if (comparison === null || request === null || !state.hasMore || state.loading) {
      return;
    }

    const isCurrent = this.compareRequest.current();
    // A..B voor wat alleen in B zit, B..A voor wat alleen in A zit.
    const [from, to] = side === 'onlyB' ? [comparison.a.hash, comparison.b.hash] : [comparison.b.hash, comparison.a.hash];

    this.patchCommits(side, { loading: true });

    try {
      const page = await this.backend.compareCommits(request.root, from, to, state.entries.length, COMPARE_PAGE_SIZE);

      if (isCurrent()) {
        this.patchCommits(side, { entries: [...state.entries, ...page.entries], hasMore: page.hasMore, loading: false });
      }
    } catch (error) {
      if (isCurrent()) {
        // Niet opnieuw proberen bij elke scroll: de fout staat er, Refresh begint opnieuw.
        this.patchCommits(side, { hasMore: false, loading: false });
        this.errorState.set(toAppError(error));
      }
    }
  }

  /**
   * Toont alleen de bestanden en de diff van één commit uit de lijst, zonder Compare te verlaten.
   * Dezelfde commit nog eens kiezen toont weer de hele vergelijking.
   */
  async showCommit(hash: string): Promise<void> {

    const request = this.requestState();

    if (request === null) {
      return;
    }

    if (this.commitState()?.hash === hash) {
      this.showAll();

      return;
    }

    const isCurrent = this.commitRequest.next();

    this.commitLoadingState.set(true);

    try {
      const details = await this.backend.commitDetails(request.root, hash);

      if (isCurrent()) {
        this.commitState.set({ hash: details.hash, subject: details.subject, parent: details.parents[0] ?? null, files: details.files });
        this.selectFile(details.files[0] ?? null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.diffErrorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.commitLoadingState.set(false);
      }
    }
  }

  /** Weer alle bestanden van de vergelijking. */
  showAll(): void {

    this.commitRequest.invalidate();
    this.commitState.set(null);
    this.commitLoadingState.set(false);
    this.selectFile(this.comparisonState()?.files[0] ?? null);
  }

  /** Kiest een bestand van de vergelijking en laadt de diff ervan. */
  selectFile(file: CommitFile | null): void {

    this.selectedFileState.set(file);
    void this.loadDiff();
  }

  private patchCommits(side: CompareSideKey, change: Partial<CommitsState>): void {

    this.commitsState.update((all) => ({ ...all, [side]: { ...all[side], ...change } }));
  }

  private clear(): void {

    this.comparisonState.set(null);
    this.commitsState.set({ onlyB: NO_COMMITS, onlyA: NO_COMMITS });
    this.selectFile(null);
  }

  private async loadDiff(): Promise<void> {

    const isCurrent = this.diffRequest.next();
    const request = this.requestState();
    const comparison = this.comparisonState();
    const file = this.selectedFileState();

    if (request === null || comparison === null || file === null) {
      this.diffState.set(null);
      this.imagesState.set(null);
      this.diffErrorState.set(null);
      this.diffLoadingState.set(false);

      return;
    }

    const { root } = request;
    const { from } = comparison;
    const to = comparison.b.hash;
    const commit = this.commitState();
    const ignoreWhitespace = this.preferences.ignoreWhitespace();

    this.diffLoadingState.set(true);

    try {
      // Met een gekozen commit de diff van die commit, net als in Historie.
      const diff = commit === null
        ? await this.backend.compareDiff(root, from, to, file.path, file.origPath, ignoreWhitespace)
        : await this.backend.commitDiff(root, commit.hash, file.path, file.origPath, ignoreWhitespace);
      const image = (diff.binary || diff.lfs !== null) && isImagePath(file.path);
      const images = !image
        ? null
        : await (commit === null ? this.backend.compareImages(root, from, to, file.path, file.origPath) : this.backend.commitImages(root, commit.hash, file.path, file.origPath)).catch(() => null);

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

function sameRequest(a: CompareRequest, b: CompareRequest): boolean {

  return a.root === b.root && a.a === b.a && a.b === b.b && a.mode === b.mode;
}
