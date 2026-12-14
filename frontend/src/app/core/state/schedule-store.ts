import { DestroyRef, Injectable, effect, inject, untracked } from '@angular/core';

import { Backend, ScheduleOverview } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';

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
  private readonly overview = new Resource<ScheduleOverview | null>(null);

  /** De stand; `null` zolang hij niet geladen is. */
  readonly value = this.overview.value;
  /** Waarom laden niet lukte. */
  readonly error = this.overview.error;

  constructor() {

    const stop = this.backend.onScheduleStarted(() => void this.load());
    const timer = setInterval(() => void this.load(), REFRESH_MS);

    inject(DestroyRef).onDestroy(() => {
      stop();
      clearInterval(timer);
    });

    effect(() => {
      this.repositories.repository();
      untracked(() => void this.load());
    });
  }

  /** Haalt de stand opnieuw op. */
  async load(): Promise<void> {

    if (this.repositories.isOpen()) {
      await this.overview.load(() => this.backend.scheduleOverview());
    }
  }
}
