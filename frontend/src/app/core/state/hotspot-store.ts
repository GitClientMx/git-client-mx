import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, DiffHotspots, HotspotReport, Operation } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** De vensters die de keuzelijst biedt, in maanden. 12 is de standaard van de backend (DefaultHotspotMonths). */
export const HOTSPOT_MONTHS = [3, 6, 12, 24, 60] as const;
/** Het standaardvenster. */
export const DEFAULT_HOTSPOT_MONTHS = 12;

/**
 * De hotspots van de actieve repository: de bestanden die vaak veranderen, door veel mensen en vaak
 * in een fix of revert (een "risk hint", geen voorspelling). Het tabblad laadt pas als het voor het
 * eerst getoond wordt (`load`), en opnieuw bij een ander tijdvenster. Een lopende telling is
 * afbreekbaar; wie wisselt van repository krijgt nooit het rapport van de vorige.
 *
 * Voor de diff (`forPaths`) gaat het om dezelfde telling van de standaardperiode, die de backend
 * per HEAD onthoudt: het label kost dus hoogstens één telling per commit.
 */
@Injectable({ providedIn: 'root' })
export class HotspotStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly reportState = signal<HotspotReport | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly monthsState = signal<number>(DEFAULT_HOTSPOT_MONTHS);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();
  private running: Operation<HotspotReport> | null = null;

  readonly report = this.reportState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly months = this.monthsState.asReadonly();

  constructor() {

    // Een andere repository: het oude rapport en een lopende telling vervallen. De eerste run van het
    // effect telt niet, anders breekt hij een telling af die al gestart is.
    let previous = untracked(() => this.root());

    effect(() => {
      const root = this.root();

      if (root !== previous) {
        previous = root;
        untracked(() => this.reset());
      }
    });

    inject(DestroyRef).onDestroy(() => this.running?.cancel());
  }

  /** Telt de hotspots als er nog geen rapport is voor deze repository en dit venster. */
  load(): void {

    if (this.reportState() === null && !this.loadingState()) {
      void this.refresh();
    }
  }

  /** Telt opnieuw, bijvoorbeeld na nieuwe commits. */
  async refresh(): Promise<void> {

    const root = this.root();

    if (root === null) {

      return;
    }

    const isCurrent = this.request.next();

    this.running?.cancel();
    this.loadingState.set(true);
    this.errorState.set(null);

    const operation = this.backend.hotspots(root, { months: this.monthsState(), maxCommits: 0 });

    this.running = operation;

    try {
      const report = await operation.result;

      if (isCurrent()) {
        this.reportState.set(report);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
        this.running = null;
      }
    }
  }

  /** Kiest een ander tijdvenster, in maanden, en telt opnieuw. */
  setMonths(months: number): void {

    if (months !== this.monthsState()) {
      this.monthsState.set(months);
      void this.refresh();
    }
  }

  /** Stopt een lopende telling; het rapport van eerder blijft staan. */
  cancel(): void {

    this.request.invalidate();
    this.running?.cancel();
    this.running = null;
    this.loadingState.set(false);
  }

  /** Welke van `paths` hoog of middelhoog staan; leeg als dat niet te bepalen is (geen repository, of een fout). */
  async forPaths(paths: string[]): Promise<DiffHotspots | null> {

    const root = this.root();

    if (root === null || paths.length === 0) {

      return null;
    }

    try {

      return await this.backend.diffHotspots(root, paths);
    } catch {
      // Het label is een extra; zonder blijft de diff gewoon werken.
      return null;
    }
  }

  private reset(): void {

    this.cancel();
    this.reportState.set(null);
    this.errorState.set(null);
  }
}
