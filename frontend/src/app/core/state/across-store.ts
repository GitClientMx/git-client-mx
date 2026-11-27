import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { AcrossRepository, Backend } from '../wails/backend';

/** Eén repository op de pagina: wat de backend gaf, of dat het nog komt, of waarom het niet lukte. */
export interface AcrossRow {
  path: string;
  /** De naam van de map, zodat de rij er al staat voordat de backend antwoordt. */
  name: string;
  loading: boolean;
  /** Het antwoord; `null` zolang het nog komt of als de aanroep mislukte. */
  repository: AcrossRepository | null;
  /** Waarom de aanroep zelf mislukte (niet: waarom de forge niets gaf; dat staat in `repository.forge.reason`). */
  error: AppError | null;
}

/**
 * De pagina Across repositories (`AcrossService` in Go): per repository van een groep, of van de open tabs, de lokale stand en
 * wat de forge zegt over jou. Er gaat niets naar buiten voordat de pagina opent of de gebruiker op Refresh klikt: de store pollt
 * niet. De backend laat er een paar tegelijk lopen en gebruikt zijn cache; Refresh slaat die cache over.
 */
@Injectable({ providedIn: 'root' })
export class AcrossStore {

  private readonly backend = inject(Backend);

  private readonly groupState = signal('');
  private readonly rowsState = signal<AcrossRow[]>([]);
  private readonly loadedState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  /** Verhoogd bij elke ronde: een antwoord van een vorige ronde telt dan niet meer. */
  private generation = 0;

  /** De gekozen groep; leeg voor de open tabs. */
  readonly group = this.groupState.asReadonly();
  /** De repositories, in de volgorde van de groep. */
  readonly rows = this.rowsState.asReadonly();
  /** Of de lijst met repositories binnen is. */
  readonly loaded = this.loadedState.asReadonly();
  /** Waarom de lijst met repositories niet binnenkwam, bijvoorbeeld omdat de groep niet meer bestaat. */
  readonly error = this.errorState.asReadonly();
  /** Of er nog een repository gevraagd wordt. */
  readonly loading = computed(() => this.rowsState().some((row) => row.loading));

  /** Kiest de groep (leeg voor de open tabs) en vraagt alles, zoals de pagina dat doet bij het openen. */
  async show(group: string): Promise<void> {

    this.groupState.set(group);
    await this.load(false);
  }

  /** Vraagt alles opnieuw, en slaat de cache van de backend over. */
  async refresh(): Promise<void> {

    await this.load(true);
  }

  private async load(refresh: boolean): Promise<void> {

    const generation = ++this.generation;
    const group = this.groupState();
    let paths: string[];

    this.errorState.set(null);

    try {
      paths = await this.backend.acrossMembers(group);
    } catch (error) {
      if (generation === this.generation) {
        this.rowsState.set([]);
        this.errorState.set(toAppError(error));
        this.loadedState.set(true);
      }

      return;
    }

    if (generation !== this.generation) {
      return;
    }

    this.rowsState.set(paths.map((path) => ({ path, name: baseName(path), loading: true, repository: null, error: null })));
    this.loadedState.set(true);

    await Promise.all(paths.map((path) => this.ask(generation, group, path, refresh)));
  }

  private async ask(generation: number, group: string, path: string, refresh: boolean): Promise<void> {

    let repository: AcrossRepository | null = null;
    let error: AppError | null = null;

    try {
      repository = await this.backend.acrossRepository(group, path, refresh);
    } catch (caught) {
      error = toAppError(caught);
    }

    if (generation === this.generation) {
      this.rowsState.update((rows) => rows.map((row) => (row.path === path ? { ...row, loading: false, repository, error } : row)));
    }
  }
}

/** De naam van de laatste map van `path`. */
export function baseName(path: string): string {

  return path.split(/[\\/]/).filter((part) => part !== '').pop() ?? path;
}
