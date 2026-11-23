import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, RepositoryActivity } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** Zo vaak vraagt de store opnieuw zolang er een run loopt: een push wil je zien afronden. */
export const ACTIVITY_FAST_POLL = 15_000;

/** Zo vaak vraagt hij opnieuw als er niets loopt: issues en pull requests veranderen traag, en anoniem is de limiet krap. */
export const ACTIVITY_SLOW_POLL = 90_000;

/** Wat de tab laat zien als er nog niets is opgehaald. */
const EMPTY: RepositoryActivity = {
  supported: false,
  name: 'pull request',
  runs: [],
  issues: [],
  requests: [],
  reason: '',
  running: false,
};

/**
 * Wat de forge achter de remote van de geopende repository laat zien: de laatste runs, de open issues en
 * de open pull requests. De store pollt alleen zolang de tab open is (`watch` en `unwatch`), en sneller
 * zolang er een run loopt. Bij een andere repository begint hij opnieuw; een antwoord voor de vorige telt
 * dan niet meer.
 *
 * Een forge die niet bereikbaar is geeft geen fout maar een `reason`: de lijsten blijven dan staan, en de
 * tab zegt waarom ze niet verversen.
 */
@Injectable({ providedIn: 'root' })
export class RepositoryActivityStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly activityState = signal<RepositoryActivity>(EMPTY);
  private readonly loadingState = signal(false);
  private readonly loadedState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  readonly activity = this.activityState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  /** Of er al een antwoord was voor deze repository: voor het onderscheid tussen "laden" en "leeg". */
  readonly loaded = this.loadedState.asReadonly();
  readonly error = this.errorState.asReadonly();

  readonly runs = computed(() => this.activityState().runs);
  readonly issues = computed(() => this.activityState().issues);
  readonly requests = computed(() => this.activityState().requests);
  /** Minstens één run loopt nog; de bar en de tab gebruiken dit voor "CI running". */
  readonly running = computed(() => this.activityState().running);

  private watchers = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private asking = false;
  /** Verhoogd bij een andere repository; een antwoord voor een eerdere telt dan niet. */
  private generation = 0;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.reset());
      }
    });

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** De tab is open: haal op en blijf verversen tot `unwatch`. Elke `watch` hoort bij één `unwatch`. */
  watch(): void {

    this.watchers++;

    if (this.watchers === 1) {
      void this.refresh();
    }
  }

  /** De tab is dicht: stop met verversen. */
  unwatch(): void {

    this.watchers = Math.max(0, this.watchers - 1);

    if (this.watchers === 0) {
      clearTimeout(this.timer);
    }
  }

  /** Vraagt de forge nu opnieuw, en plant daarna de volgende ronde. */
  async refresh(): Promise<void> {

    clearTimeout(this.timer);

    const root = this.root();

    if (root === null || this.asking) {
      return;
    }

    const generation = this.generation;

    this.asking = true;
    this.loadingState.set(true);

    try {
      const answer = await this.backend.repositoryActivity(root);

      if (generation === this.generation) {
        this.activityState.set(answer);
        this.loadedState.set(true);
        this.errorState.set(null);
      }
    } catch (error) {
      if (generation === this.generation) {
        this.errorState.set(toAppError(error));
        this.loadedState.set(true);
      }
    } finally {
      if (generation === this.generation) {
        this.asking = false;
        this.loadingState.set(false);
      }
    }

    if (generation === this.generation && this.watchers > 0) {
      this.timer = setTimeout(() => void this.refresh(), this.activityState().running ? ACTIVITY_FAST_POLL : ACTIVITY_SLOW_POLL);
    }
  }

  private reset(): void {

    this.generation++;
    clearTimeout(this.timer);
    this.asking = false;
    this.loadingState.set(false);
    this.loadedState.set(false);
    this.errorState.set(null);
    this.activityState.set(EMPTY);

    if (this.watchers > 0) {
      void this.refresh();
    }
  }
}
