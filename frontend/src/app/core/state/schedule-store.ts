import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, BackendEvent, ScheduleForecast, ScheduleLimits, ScheduleOverview } from '../wails/backend';
import { ToastStore } from './toast-store';
import { RepositoryStore } from './repository-store';
import { Poller } from './poller';
import { Resource } from './resource';

const DEFAULT_START = 23;
const DEFAULT_END = 6;

/** Een uur als "07:00". */
function hour(value: number): string {

  return `${String(value).padStart(2, '0')}:00`;
}

/** Of twee keer dezelfde grenzen gelezen zijn. */
function sameLimits(a: ScheduleLimits | null, b: ScheduleLimits): boolean {

  return a !== null && a.maxAgents === b.maxAgents && a.dailyCap === b.dailyCap && a.window.start === b.window.start
    && a.window.end === b.window.end && a.nightStarts === b.nightStarts && a.publishByItself === b.publishByItself;
}

/** Hoe vaak het overzicht zichzelf ververst terwijl het nodig is: de scheduler tikt elke minuut. */
const REFRESH_MS = 60_000;

/**
 * De stand van de scheduler van de backend (docs/ONTWIKKELEN.md, 111): wat er loopt, wat er gepland is en wat er gebeurde.
 * De backend start zelf; deze store laat het zien. Het overzicht ververst zich bij elke uitkomst die de scheduler meldt en
 * elke minuut, en wordt alleen geladen zolang er een repository open is.
 */
@Injectable({ providedIn: 'root' })
export class ScheduleStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly overview = new Resource<ScheduleOverview | null>(null);
  private readonly limitsState = signal<ScheduleLimits | null>(null);

  /** De stand; `null` zolang hij niet geladen is. */
  readonly value = this.overview.value;
  /** Waarom laden niet lukte. */
  readonly error = this.overview.error;
  /** De grenzen van de scheduler; `null` zolang ze niet geladen zijn. */
  readonly limits = this.limitsState.asReadonly();
  /** De geplande runs van de open repository, de vroegste eerst; de backend plant voor alle recente repositories. */
  readonly upcoming = computed((): ScheduleForecast[] => {
    const root = this.repositories.root();

    return (this.overview.value()?.upcoming ?? []).filter((forecast) => forecast.root === root);
  });
  /** Het nachtvenster als tekst, zoals "23:00 to 06:00"; de standaard zolang de grenzen niet geladen zijn. */
  readonly windowText = computed(() => {
    const window = this.limitsState()?.window;

    return `${hour(window?.start ?? DEFAULT_START)} to ${hour(window?.end ?? DEFAULT_END)}`;
  });

  private readonly poller = new Poller();

  constructor() {

    const stop = this.backend.on(BackendEvent.ScheduleStarted, () => void this.load());
    // Een agent meldt zijn status: de backend zette dan bij zijn run wat ervan werd (ScheduleRecord.outcome).
    const stopStatus = this.backend.on(BackendEvent.WorktreeStatus, () => void this.load());

    // Rust bij een verborgen venster, zoals elke Poller.
    this.poller.every(REFRESH_MS, () => this.load());
    inject(DestroyRef).onDestroy(() => {
      stop();
      stopStatus();
    });

    // Alleen bij een andere repository, niet na elke commit.
    effect(() => {
      this.repositories.root();
      untracked(() => void this.load());
    });
  }

  /** Haalt de stand opnieuw op. */
  async load(): Promise<void> {

    const root = this.repositories.root();

    if (root !== null) {
      await this.overview.load(() => this.backend.scheduleOverview(root));
    }

    await this.loadLimits();
  }

  /** Haalt de grenzen van de scheduler op; ze horen bij de app, niet bij een repository. */
  async loadLimits(): Promise<void> {

    try {
      const limits = await this.backend.scheduleLimits();

      // Dezelfde waarden blijven hetzelfde object: het overzicht ververst elke minuut, en een formulier dat de grenzen
      // volgt, zou anders terugspringen terwijl de gebruiker erin typt.
      if (!sameLimits(this.limitsState(), limits)) {
        this.limitsState.set(limits);
      }
    } catch {
      // De grenzen zijn een hulpmiddel voor labels; zonder ze blijft de standaard staan.
    }
  }

  /**
   * Laat de publiceerroutine ook vanzelf starten; de aanroeper vroeg de gebruiker al. `false` als het niet lukte.
   * Bewaart de andere grenzen zoals ze zijn.
   */
  async allowPublishByItself(): Promise<boolean> {

    if (this.limitsState() === null) {
      await this.loadLimits();
    }

    const limits = this.limitsState();

    return limits !== null && (limits.publishByItself || (await this.saveLimits({ ...limits, publishByItself: true })));
  }

  /** Bewaart de grenzen. `false` als de backend ze weigerde; de reden staat dan in een toast. */
  async saveLimits(limits: ScheduleLimits): Promise<boolean> {

    try {
      await this.backend.setScheduleLimits(limits);
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }

    await this.load();

    return true;
  }
}
