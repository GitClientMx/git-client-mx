import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, RepositoryActivity, RunInfo } from '../wails/backend';
import { sameFolder } from './command-log-store';
import { RepositoryStore } from './repository-store';

/** Zo vaak vraagt de store opnieuw zolang er een run loopt: een push wil je zien afronden. */
export const ACTIVITY_FAST_POLL = 15_000;

/** Zo vaak vraagt hij opnieuw als er niets loopt: issues en pull requests veranderen traag, en anoniem is de limiet krap. */
export const ACTIVITY_SLOW_POLL = 90_000;

/** Zo vaak vraagt hij opnieuw terwijl hij op de run van een push wacht, tot die er is. */
export const ACTIVITY_WAIT_POLL = 5_000;

/** Zo lang wacht hij op een run bij een push voor hij opgeeft: veel repositories hebben geen CI. */
export const FOLLOW_WAIT_LIMIT = 3 * 60_000;

/** Zo lang volgt hij een run in totaal; daarna is de push te oud om nog te hervatten. */
export const FOLLOW_LIMIT = 30 * 60_000;

/** Zo lang blijft de uitkomst van een gevolgde run in beeld. */
export const FOLLOW_RESULT_DURATION = 30_000;

const FOLLOW_KEY = 'git-client-mx.followed-push';

/** Een push waarvan de run gevolgd wordt. */
export interface FollowedPush {
  root: string;
  sha: string;
  /** Tijdstip van de push, in ms. */
  at: number;
}

/** Waar de run van een gevolgde push staat. */
export type FollowState = 'waiting' | 'running' | 'passed' | 'failed' | 'none';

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
 * Na een push volgt hij de run van die commit (`follow`), ook als de tab dicht is, tot die klaar is. De
 * forge zegt zelf hoe ver de run is; de store onthoudt alleen welke push hij volgt, in localStorage, zodat
 * een herstart van de app (Wails herstart bij het ontwikkelen) het volgen niet onderbreekt.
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
  private readonly followedState = signal<FollowedPush | null>(null);
  private readonly finishedState = signal(false);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  readonly activity = this.activityState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  /** Of er al een antwoord was voor deze repository: voor het onderscheid tussen "laden" en "leeg". */
  readonly loaded = this.loadedState.asReadonly();
  readonly error = this.errorState.asReadonly();

  readonly runs = computed(() => this.activityState().runs);
  readonly issues = computed(() => this.activityState().issues);
  readonly requests = computed(() => this.activityState().requests);
  /** Minstens één run loopt nog. */
  readonly running = computed(() => this.activityState().running);

  /** De push die gevolgd wordt, of null. */
  readonly followed = this.followedState.asReadonly();
  /** De run bij de gevolgde push, als de forge hem al kent. */
  readonly followedRun = computed<RunInfo | null>(() => {
    const followed = this.followedState();

    return followed === null ? null : (this.runs().find((run) => sameCommit(run.sha, followed.sha)) ?? null);
  });
  /** Hoe het ervoor staat met de run van de gevolgde push; null als er geen push gevolgd wordt. */
  readonly followState = computed<FollowState | null>(() => {
    if (this.followedState() === null) {
      return null;
    }

    const run = this.followedRun();

    if (run === null) {
      return 'waiting';
    }

    return run.state === 'passed' || run.state === 'failed' || run.state === 'running' ? run.state : 'none';
  });

  private watchers = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private resultTimer: ReturnType<typeof setTimeout> | undefined;
  private asking = false;
  /** Verhoogd bij een andere repository; een antwoord voor een eerdere telt dan niet. */
  private generation = 0;

  constructor() {

    let lastRoot = untracked(this.root);

    if (lastRoot !== null) {
      this.resume(lastRoot);
    }

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.reset();

          if (root !== null) {
            this.resume(root);
          }
        });
      }
    });

    inject(DestroyRef).onDestroy(() => {
      clearTimeout(this.timer);
      clearTimeout(this.resultTimer);
    });
  }

  /** De tab is open: haal op en blijf verversen tot `unwatch`. Elke `watch` hoort bij één `unwatch`. */
  watch(): void {

    this.watchers++;

    if (this.watchers === 1) {
      void this.refresh();
    }
  }

  /** De tab is dicht: stop met verversen (behalve voor een gevolgde push). */
  unwatch(): void {

    this.watchers = Math.max(0, this.watchers - 1);

    if (this.watchers === 0 && !this.polling()) {
      clearTimeout(this.timer);
    }
  }

  /** Volgt de run van een push van `sha` in `root`, ook als de tab dicht is, tot die klaar is. */
  follow(root: string, sha: string): void {

    if (sha === '' || root !== this.root()) {
      return;
    }

    this.startFollowing({ root, sha, at: Date.now() });
    void this.refresh();
  }

  /** Stopt met volgen en verbergt de uitkomst. */
  dismissFollow(): void {

    this.stopFollowing();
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

    if (generation !== this.generation) {
      return;
    }

    this.checkFollowed();

    if (this.watchers > 0 || this.polling()) {
      this.timer = setTimeout(() => void this.refresh(), this.delay());
    }
  }

  /** Of de store pollt voor een gevolgde push, ook zonder open tab. */
  private polling(): boolean {

    return this.followedState() !== null && !this.finishedState();
  }

  private delay(): number {

    const activity = this.activityState();

    if (activity.reason === 'rate-limited') {
      return ACTIVITY_SLOW_POLL;
    }

    if (this.polling() && this.followedRun() === null) {
      return ACTIVITY_WAIT_POLL;
    }

    return activity.running || this.polling() ? ACTIVITY_FAST_POLL : ACTIVITY_SLOW_POLL;
  }

  /** Kijkt of de gevolgde run klaar is, of dat het volgen moet stoppen omdat er geen komt. */
  private checkFollowed(): void {

    const followed = this.followedState();

    if (followed === null || this.finishedState()) {
      return;
    }

    const age = Date.now() - followed.at;
    const run = this.followedRun();

    if (run === null) {
      // Geen run voor deze commit: of er is geen CI, of de forge is nog niet zover.
      if (age > FOLLOW_WAIT_LIMIT || (this.loadedState() && !this.activityState().supported)) {
        this.stopFollowing();
      }

      return;
    }

    if (run.state !== 'running') {
      this.finishedState.set(true);
      this.forget();
      this.resultTimer = setTimeout(() => this.stopFollowing(), FOLLOW_RESULT_DURATION);
    } else if (age > FOLLOW_LIMIT) {
      this.stopFollowing();
    }
  }

  private startFollowing(followed: FollowedPush): void {

    clearTimeout(this.resultTimer);
    this.finishedState.set(false);
    this.followedState.set(followed);

    try {
      localStorage.setItem(FOLLOW_KEY, JSON.stringify(followed));
    } catch {
      // Zonder opslag werkt het volgen nog, alleen overleeft het een herstart niet.
    }
  }

  private stopFollowing(): void {

    clearTimeout(this.resultTimer);
    this.finishedState.set(false);
    this.followedState.set(null);
    this.forget();
  }

  private forget(): void {

    try {
      localStorage.removeItem(FOLLOW_KEY);
    } catch {
      // Zie startFollowing.
    }
  }

  /** Pakt een push op die voor de herstart gevolgd werd, als hij bij deze repository hoort en nog jong is. */
  private resume(root: string): void {

    try {
      const stored = JSON.parse(localStorage.getItem(FOLLOW_KEY) ?? 'null') as FollowedPush | null;

      if (stored !== null && sameFolder(stored.root, root) && Date.now() - stored.at < FOLLOW_LIMIT) {
        this.startFollowing(stored);
        void this.refresh();
      }
    } catch {
      // Een kapotte waarde is niets om te hervatten.
    }
  }

  private reset(): void {

    this.generation++;
    clearTimeout(this.timer);
    clearTimeout(this.resultTimer);
    this.followedState.set(null);
    this.finishedState.set(false);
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

/** Of twee commit-hashes dezelfde commit zijn, ook als de een afgekort is. */
export function sameCommit(a: string, b: string): boolean {

  return a !== '' && b !== '' && (a.startsWith(b) || b.startsWith(a));
}
