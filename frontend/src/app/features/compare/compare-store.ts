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

/** Wat er vergeleken wordt: de repository, A en B zoals de gebruiker ze koos, en de soort diff. */
export interface CompareRequest {
  root: string;
  a: string;
  b: string;
  mode: CompareMode;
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
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  /** De vergelijking die nu laadt, om hem af te breken; `null` als er niets laadt. */
  private inflight: AbortController | null = null;
  private readonly compareRequest = new Latest();
  private readonly diffRequest = new Latest();

  readonly request = this.requestState.asReadonly();
  readonly comparison = this.comparisonState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** Of de vergelijking met `cancel()` is afgebroken; Refresh begint opnieuw. */
  readonly cancelled = this.cancelledState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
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
      return;
    }

    this.inflight?.abort();

    const controller = new AbortController();
    const isCurrent = this.compareRequest.next();
    const keep = force ? this.selectedFileState()?.path : undefined;

    this.inflight = controller;
    this.requestState.set(request);
    this.loadingState.set(true);
    this.errorState.set(null);
    this.cancelledState.set(false);

    if (!force) {
      this.clear();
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

    this.diffLoadingState.set(true);

    try {
      const diff = await this.backend.compareDiff(root, from, to, file.path, file.origPath, this.preferences.ignoreWhitespace());
      const images = diff.binary && isImagePath(file.path) ? await this.backend.compareImages(root, from, to, file.path, file.origPath).catch(() => null) : null;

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
