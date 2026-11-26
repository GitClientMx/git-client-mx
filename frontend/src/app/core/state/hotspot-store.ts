import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, DiffHotspots, HotspotReport, HotspotThresholds, Operation } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** De vensters die de keuzelijst biedt, in maanden. 12 is de standaard van de backend (DefaultHotspotMonths). */
export const HOTSPOT_MONTHS = [3, 6, 12, 24, 60] as const;
/** Het standaardvenster. */
export const DEFAULT_HOTSPOT_MONTHS = 12;
/** De sleutel waaronder de keuzes van het tabblad bewaard blijven. */
export const HOTSPOT_OPTIONS_KEY = 'hotspot-options';

/** De drempels van de backend (HotspotThresholds.resolved), voor de voorbeeldwaarden in de velden. 0 in de query is: de standaard. */
export const DEFAULT_HOTSPOT_THRESHOLDS: Readonly<HotspotThresholds> = {
  commitsMedium: 8, commitsHigh: 20,
  authorsMedium: 3, authorsHigh: 5,
  fixesMedium: 2, fixesHigh: 5,
  largeKb: 100,
};

/** Geen eigen drempels: alles op de standaard. */
export const NO_HOTSPOT_THRESHOLDS: Readonly<HotspotThresholds> = {
  commitsMedium: 0, commitsHigh: 0, authorsMedium: 0, authorsHigh: 0, fixesMedium: 0, fixesHigh: 0, largeKb: 0,
};

/** De keuzes die het tabblad bewaart. */
interface StoredOptions {
  followRenames: boolean;
  allBranches: boolean;
  thresholds: HotspotThresholds;
}

/** Leest de bewaarde keuzes; wat ontbreekt of niet klopt is de standaard. */
function readOptions(): StoredOptions {

  const options: StoredOptions = { followRenames: false, allBranches: false, thresholds: { ...NO_HOTSPOT_THRESHOLDS } };

  try {
    const stored: unknown = JSON.parse(localStorage.getItem(HOTSPOT_OPTIONS_KEY) ?? 'null');

    if (typeof stored !== 'object' || stored === null) {

      return options;
    }

    const record = stored as Record<string, unknown>;

    options.followRenames = record['followRenames'] === true;
    options.allBranches = record['allBranches'] === true;

    const thresholds = record['thresholds'];

    if (typeof thresholds === 'object' && thresholds !== null) {
      for (const key of Object.keys(NO_HOTSPOT_THRESHOLDS) as (keyof HotspotThresholds)[]) {
        const value = (thresholds as Record<string, unknown>)[key];

        if (typeof value === 'number' && Number.isInteger(value) && value > 0) {
          options.thresholds[key] = value;
        }
      }
    }
  } catch {
    // Niet te lezen: de standaard.
  }

  return options;
}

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
  private readonly stored = readOptions();
  private readonly followRenamesState = signal(this.stored.followRenames);
  private readonly allBranchesState = signal(this.stored.allBranches);
  private readonly thresholdsState = signal<HotspotThresholds>(this.stored.thresholds);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();
  private running: Operation<HotspotReport> | null = null;

  readonly report = this.reportState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly months = this.monthsState.asReadonly();
  /** Telt de geschiedenis van een hernoemd bestand onder zijn nieuwe naam mee. */
  readonly followRenames = this.followRenamesState.asReadonly();
  /** Telt de commits van alle lokale branches, niet alleen die van HEAD. */
  readonly allBranches = this.allBranchesState.asReadonly();
  /** De eigen drempels van de risico-aanwijzing; 0 is de standaard van de backend. */
  readonly thresholds = this.thresholdsState.asReadonly();
  /** Zijn er eigen drempels ingesteld? */
  readonly customThresholds = computed(() => Object.values(this.thresholdsState()).some((value) => value > 0));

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

    const operation = this.backend.hotspots(root, {
      months: this.monthsState(),
      maxCommits: 0,
      followRenames: this.followRenamesState(),
      allBranches: this.allBranchesState(),
      thresholds: this.thresholdsState(),
    });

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

  /** Volgt hernoemingen of niet, en telt opnieuw. */
  setFollowRenames(follow: boolean): void {

    if (follow !== this.followRenamesState()) {
      this.followRenamesState.set(follow);
      this.save();
      void this.refresh();
    }
  }

  /** Telt alle branches of alleen HEAD, en telt opnieuw. */
  setAllBranches(all: boolean): void {

    if (all !== this.allBranchesState()) {
      this.allBranchesState.set(all);
      this.save();
      void this.refresh();
    }
  }

  /**
   * Zet één drempel; 0, leeg of een ongeldig getal is de standaard. De telling zelf blijft gelden, de
   * backend rekent het label opnieuw uit, dus dit is snel.
   */
  setThreshold(key: keyof HotspotThresholds, value: number): void {

    const clean = Number.isInteger(value) && value > 0 ? value : 0;

    if (clean !== this.thresholdsState()[key]) {
      this.thresholdsState.update((thresholds) => ({ ...thresholds, [key]: clean }));
      this.save();
      void this.refresh();
    }
  }

  /** Zet alle drempels terug op de standaard. */
  resetThresholds(): void {

    if (this.customThresholds()) {
      this.thresholdsState.set({ ...NO_HOTSPOT_THRESHOLDS });
      this.save();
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

  private save(): void {

    const options: StoredOptions = {
      followRenames: this.followRenamesState(),
      allBranches: this.allBranchesState(),
      thresholds: this.thresholdsState(),
    };

    try {
      localStorage.setItem(HOTSPOT_OPTIONS_KEY, JSON.stringify(options));
    } catch {
      // Niet te bewaren: de keuze geldt dan tot het einde van de sessie.
    }
  }

  private reset(): void {

    this.cancel();
    this.reportState.set(null);
    this.errorState.set(null);
  }
}
