import { DestroyRef, Injectable, computed, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, RepositoryActivity, RunInfo } from '../wails/backend';
import { CiProgress, progressOfRun } from './ci-progress';
import { sameFolder } from './command-log-store';
import { Poller } from './poller';
import { RepositoryStore } from './repository-store';
import { onRepositoryChange } from './on-repository-change';
import { writeStored, writeStoredJson, readStoredJson } from '../../shared/storage';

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
export type FollowState = CiProgress | 'none';

/** Wat de tab laat zien als er nog niets is opgehaald. */
const EMPTY: RepositoryActivity = {
  supported: false,
  name: 'pull request',
  runs: [],
  issues: [],
  requests: [],
  reason: '',
  running: false,
  host: '',
  hasToken: false,
  noIssues: false,
};

/**
 * Wat de forge achter de remote van de geopende repository laat zien: de laatste runs, de open issues en
 * de open pull requests. De store pollt zelf niet: zolang de tab open is (`watch` en `unwatch`) of een push
 * gevolgd wordt, laat hij de backend de forge pollen, en die meldt met `forge:changed` dat er iets
 * veranderde. Dan haalt de store het antwoord op. Bij een andere repository begint hij opnieuw; een
 * antwoord voor de vorige telt dan niet meer.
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
  /** Alle runs bij de gevolgde push, één per workflow, de oudste eerst. */
  readonly followedRuns = computed<RunInfo[]>(() => {
    const followed = this.followedState();

    return followed === null ? [] : this.runs().filter((run) => sameCommit(run.sha, followed.sha)).reverse();
  });
  /** Hoe het ervoor staat met de runs van de gevolgde push; null als er geen push gevolgd wordt. */
  readonly followState = computed<FollowState | null>(() => {
    if (this.followedState() === null) {
      return null;
    }

    const runs = this.followedRuns();

    return runs.length === 0 ? 'waiting' : combinedProgress(runs);
  });

  private watchers = 0;
  /** De repository waarvoor de backend nu pollt, of null. */
  private watchedRoot: string | null = null;
  /** De forge meldt niets als er niets verandert; deze timer laat de store dan zelf een gevolgde push opgeven. */
  private readonly deadlineTimer = new Poller();
  private readonly resultTimer = new Poller();
  private asking = false;
  /** Er kwam een melding terwijl de vorige vraag nog liep. */
  private again = false;
  /** Verhoogd bij een andere repository; een antwoord voor een eerdere telt dan niet. */
  private generation = 0;

  constructor() {

    const opened = untracked(this.root);

    if (opened !== null) {
      this.resume(opened);
    }

    onRepositoryChange(this.root, (root) => {
      this.reset();

      if (root !== null) {
        this.resume(root);
      }
    });

    const stopListening = this.backend.onForgeChanged((changed) => {
      if (changed === this.root()) {
        void this.refresh();
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stopListening();
      this.stopBackend();
    });
  }

  /** De tab is open: haal op en blijf verversen tot `unwatch`. Elke `watch` hoort bij één `unwatch`. */
  watch(): void {

    this.watchers++;
    this.syncBackend();

    if (this.watchers === 1) {
      void this.refresh();
    }
  }

  /** De tab is dicht: stop met verversen (behalve voor een gevolgde push). */
  unwatch(): void {

    this.watchers = Math.max(0, this.watchers - 1);
    this.syncBackend();
  }

  /** Volgt de run van een push van `sha` in `root`, ook als de tab dicht is, tot die klaar is. */
  follow(root: string, sha: string): void {

    if (sha === '' || root !== this.root()) {
      return;
    }

    this.startFollowing({ root, sha, at: Date.now() });
    this.syncBackend();
    // De run begint een paar seconden na de push: de backend vraagt een tijd lang snel, en nu meteen.
    void this.backend.boostActivity(root).catch(() => undefined);
    void this.refresh();
  }

  /** Stopt met volgen en verbergt de uitkomst. */
  dismissFollow(): void {

    this.stopFollowing();
  }

  /**
   * De knop Refresh: de poller van de backend vraagt de forge nu zelf, en dit antwoord volgt. Zonder dat kwam de knop uit
   * de cache van een minuut, en liet hij een net gemaakte issue niet zien. Verandert er door de vraag iets, dan meldt de
   * backend het en vraagt de store het nieuwe antwoord vanzelf.
   */
  async refreshNow(): Promise<void> {

    const root = this.root();

    if (root !== null) {
      void this.backend.boostActivity(root).catch(() => undefined);
    }

    await this.refresh();
  }

  /** Vraagt het antwoord nu op. Een melding die tijdens een vraag komt, laat hem daarna nog een keer vragen. */
  async refresh(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    if (this.asking) {
      this.again = true;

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

    if (this.again) {
      this.again = false;
      void this.refresh();
    }
  }

  /** Of er een push gevolgd wordt die nog niet klaar is. */
  private polling(): boolean {

    return this.followedState() !== null && !this.finishedState();
  }

  /** Zet de poller van de backend aan voor de repository als de tab open is of een push gevolgd wordt, anders uit. */
  private syncBackend(): void {

    const wanted = this.watchers > 0 || this.polling() ? this.root() : null;

    if (wanted === this.watchedRoot) {
      return;
    }

    this.stopBackend();
    this.watchedRoot = wanted;

    if (wanted !== null) {
      void this.backend.watchActivity(wanted).catch(() => undefined);
    }
  }

  private stopBackend(): void {

    if (this.watchedRoot !== null) {
      void this.backend.unwatchActivity(this.watchedRoot).catch(() => undefined);
      this.watchedRoot = null;
    }
  }

  /** Kijkt of de gevolgde run klaar is, of dat het volgen moet stoppen omdat er geen komt. */
  private checkFollowed(): void {

    const followed = this.followedState();

    if (followed === null || this.finishedState()) {
      return;
    }

    const age = Date.now() - followed.at;
    const runs = this.followedRuns();

    if (runs.length === 0) {
      // Geen run voor deze commit: of er is geen CI, of de forge is nog niet zover.
      if (age > FOLLOW_WAIT_LIMIT || (this.loadedState() && !this.activityState().supported)) {
        this.stopFollowing();
      } else {
        this.armDeadline(FOLLOW_WAIT_LIMIT - age);
      }

      return;
    }

    if (combinedProgress(runs) !== 'running') {
      this.finishedState.set(true);
      this.forget();
      this.deadlineTimer.stop();
      this.resultTimer.once(FOLLOW_RESULT_DURATION, () => this.stopFollowing());
      this.syncBackend();
    } else if (age > FOLLOW_LIMIT) {
      this.stopFollowing();
    } else {
      this.armDeadline(FOLLOW_LIMIT - age);
    }
  }

  /** Na `ms` kijkt de store nog een keer, ook als de forge niets meldde: dan geeft hij een push op die nooit een run kreeg. */
  private armDeadline(ms: number): void {

    this.deadlineTimer.once(ms + 50, () => this.refresh());
  }

  private startFollowing(followed: FollowedPush): void {

    this.resultTimer.stop();
    this.finishedState.set(false);
    this.followedState.set(followed);

    // Zonder opslag werkt het volgen nog, alleen overleeft het een herstart niet.
    writeStoredJson(FOLLOW_KEY, followed);
  }

  private stopFollowing(): void {

    this.resultTimer.stop();
    this.deadlineTimer.stop();
    this.finishedState.set(false);
    this.followedState.set(null);
    this.forget();
    this.syncBackend();
  }

  private forget(): void {

    writeStored(FOLLOW_KEY, null);
  }

  /** Pakt een push op die voor de herstart gevolgd werd, als hij bij deze repository hoort en nog jong is. */
  private resume(root: string): void {

    try {
      const stored = readStoredJson(FOLLOW_KEY) as FollowedPush | null;

      if (stored !== null && sameFolder(stored.root, root) && Date.now() - stored.at < FOLLOW_LIMIT) {
        this.startFollowing(stored);
        this.syncBackend();
        void this.refresh();
      }
    } catch {
      // Een kapotte waarde is niets om te hervatten.
    }
  }

  private reset(): void {

    this.generation++;
    this.deadlineTimer.stop();
    this.resultTimer.stop();
    this.stopBackend();
    this.followedState.set(null);
    this.finishedState.set(false);
    this.asking = false;
    this.again = false;
    this.loadingState.set(false);
    this.loadedState.set(false);
    this.errorState.set(null);
    this.activityState.set(EMPTY);

    if (this.watchers > 0) {
      this.syncBackend();
      void this.refresh();
    }
  }
}

/** Of twee commit-hashes dezelfde commit zijn, ook als de een afgekort is. */
export function sameCommit(a: string, b: string): boolean {

  return a !== '' && b !== '' && (a.startsWith(b) || b.startsWith(a));
}

/** De stand van alle runs van één commit samen: zolang er één loopt loopt hij, anders faalt hij als er één faalde. */
function combinedProgress(runs: readonly RunInfo[]): FollowState {

  const states = runs.map((run) => progressOfRun(run.state));

  if (states.includes('running')) {
    return 'running';
  }

  if (states.includes('failed')) {
    return 'failed';
  }

  return states.includes('passed') ? 'passed' : 'none';
}
