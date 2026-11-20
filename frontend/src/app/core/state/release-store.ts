import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, CIState, ReleasePageInfo, ReleasePlan, ReleaseRequest, ReleaseResult } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';

/** Zo vaak vraagt de store de CI-status van de commit van een release. */
export const RELEASE_POLL_MS = 20_000;

/** Zo lang volgt de store CI na een release; daarna laat hij het aan Historie. */
export const RELEASE_WATCH_MS = 30 * 60_000;

/** Hoe CI op de commit van een release ervoor staat. */
export type ReleaseCi = 'waiting' | 'running' | 'passed' | 'failed' | 'unknown';

/** Een release die de app maakte, met wat CI daarna zegt. */
export interface ReleaseWatch {
  tag: string;
  commit: string;
  ci: ReleaseCi;
  /** Wat bij het maken niet gelukt is zonder dat de release mislukte, zoals notes die de remote weigerde. */
  warnings: string[];
  /** De release bij de tag op de forge zodra die er is; `null` zolang de forge er geen heeft. */
  page: ReleasePageInfo | null;
}

/**
 * Release… (`ReleaseService` in Go): de volgende versie, de notes, en de tag maken en pushen. Na
 * een release volgt de store de CI-status van de commit, zoals de forge die geeft, en de release die
 * de workflow bij de forge maakt (de pagina en hoeveel bestanden erbij staan). Hij stopt als beide
 * klaar zijn of er een half uur voorbij is. Een forge zonder CI of release, of die de app niet kent,
 * geeft nooit een antwoord: dan blijft het bij "waiting" en stopt het volgen na dat half uur.
 */
@Injectable({ providedIn: 'root' })
export class ReleaseStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly action = new ActionState();
  private readonly watchState = signal<ReleaseWatch | null>(null);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** Verhoogd bij elke nieuwe release en bij een andere repository: een oud antwoord telt dan niet. */
  private generation = 0;

  /** De release die gevolgd wordt; `null` zonder. */
  readonly watch = this.watchState.asReadonly();
  /** Of er een release gemaakt wordt of een plan geladen. */
  readonly busy = this.action.busy;
  /** Waarom het plan of de release mislukte. */
  readonly actionError = this.action.error;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.stop());
      }
    });

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** Het plan voor de branch van de tab; `null` als het niet lukte (de fout staat in `actionError`). */
  async plan(): Promise<ReleasePlan | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.releasePlan(root));

    return result.ok ? result.value : null;
  }

  /** Maakt de tag en pusht hem; daarna volgt de store CI. `null` als het niet lukte. */
  async create(request: ReleaseRequest): Promise<ReleaseResult | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.createRelease(root, request));

    if (!result.ok) {
      return null;
    }

    this.follow(root, result.value);

    return result.value;
  }

  /** Opent de release op de forge in de browser, als die er is. */
  async openPage(): Promise<void> {

    const url = this.watchState()?.page?.url ?? '';

    if (url !== '') {
      await this.backend.openUrl(url).catch(() => undefined);
    }
  }

  dismissError(): void {

    this.action.clear();
  }

  /** Houdt op met volgen. */
  stop(): void {

    this.generation++;
    clearTimeout(this.timer);
    this.watchState.set(null);
    this.action.clear();
  }

  private follow(root: string, release: ReleaseResult): void {

    const generation = ++this.generation;
    const deadline = Date.now() + RELEASE_WATCH_MS;

    clearTimeout(this.timer);
    const warnings = release.warnings;

    this.watchState.set({ tag: release.tag, commit: release.commit, ci: 'waiting', warnings, page: null });

    // Het aantal bestanden bij de release verandert nog even nadat de release er is (de workflow
    // uploadt ze); de pagina is klaar als twee vragen na elkaar hetzelfde zeggen.
    let steady = false;

    const poll = async (): Promise<void> => {

      let ci: ReleaseCi = this.watchState()?.ci ?? 'waiting';
      let page = this.watchState()?.page ?? null;
      const ciFinished = ci === 'passed' || ci === 'failed';

      const [state, found] = await Promise.all([
        ciFinished ? Promise.resolve(undefined) : this.backend.ciStatuses(root, [release.commit]).then((all) => all[release.commit]).catch(() => undefined),
        steady ? Promise.resolve(null) : this.backend.releasePage(root, release.tag).catch(() => null),
      ]);

      // Geen antwoord is geen fout in de release; de volgende ronde probeert het opnieuw.
      if (!ciFinished && state !== undefined) {
        ci = ciOf(state);
      }

      if (found?.found === true) {
        steady = page?.assets === found.assets;
        page = found;
      }

      if (generation !== this.generation) {
        return;
      }

      const finished = ci === 'passed' || ci === 'failed';
      const gaveUp = Date.now() >= deadline;

      this.watchState.set({ tag: release.tag, commit: release.commit, ci: gaveUp && !finished && ci !== 'running' ? 'unknown' : ci, warnings, page });

      if (!(finished && steady) && !gaveUp) {
        // Zonder release na afloop van CI maakt de repository er misschien nooit een: dan wat zeldzamer vragen.
        this.timer = setTimeout(() => void poll(), finished && page === null ? RELEASE_POLL_MS * 3 : RELEASE_POLL_MS);
      }
    };

    this.timer = setTimeout(() => void poll(), RELEASE_POLL_MS);
  }
}

function ciOf(state: CIState | undefined): ReleaseCi {

  switch (state) {
    case CIState.CIPassed:
      return 'passed';
    case CIState.CIFailed:
      return 'failed';
    case CIState.CIRunning:
      return 'running';
    default:
      return 'waiting';
  }
}
