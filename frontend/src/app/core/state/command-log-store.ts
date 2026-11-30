import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommandEntry } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/** Wat het log laat zien: alles, alleen wat iets veranderde (geen reads), of alleen wat mislukte. */
export type CommandShow = 'all' | 'changes' | 'failed';

/**
 * Het commandolog: elke aanroep van git door de app, de nieuwste eerst. De backend houdt de laatste
 * duizend in het geheugen bij; deze store haalt ze op als de weergave open is en filtert ze.
 */
@Injectable({ providedIn: 'root' })
export class CommandLogStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);

  private readonly entriesState = signal<CommandEntry[]>([]);
  private readonly errorState = signal<AppError | null>(null);

  /** Alles, alleen wat iets veranderde, of alleen wat mislukte. */
  readonly show = signal<CommandShow>('all');
  /** Alleen de aanroepen in de repository van het actieve tabblad (en die zonder map). */
  readonly onlyThisRepository = signal(true);
  /** Tekst die in het commando of de uitvoer moet staan. */
  readonly query = signal('');

  /** Waarom het log niet te lezen was. */
  readonly error = this.errorState.asReadonly();
  readonly total = computed(() => this.entriesState().length);

  /** Of de keuze "deze repository" iets betekent: er is een repository open. */
  readonly hasRepository = computed(() => this.repositories.repository() !== null);

  /** De aanroepen in de gekozen repositories, nog zonder de keuze Show en de zoektekst. */
  readonly scoped = computed(() => {
    const root = this.repositories.repository()?.root ?? null;

    if (!this.onlyThisRepository() || root === null) {
      return this.entriesState();
    }

    return this.entriesState().filter((entry) => entry.dir === '' || sameFolder(entry.dir, root));
  });

  /** Hoeveel aanroepen in de gekozen repositories mislukten. */
  readonly failedCount = computed(() => this.scoped().filter((entry) => entry.exitCode !== 0).length);

  readonly entries = computed(() => {
    const query = this.query().trim().toLowerCase();
    const show = this.show();

    return this.scoped().filter((entry) => {
      if (show === 'failed' && entry.exitCode === 0) {
        return false;
      }

      if (show === 'changes' && entry.readOnly && entry.exitCode === 0) {
        return false;
      }

      return query === '' || `${entry.command}\n${entry.output}\n${entry.sent ?? ''}`.toLowerCase().includes(query);
    });
  });

  /** Haalt het log opnieuw op. */
  async load(): Promise<void> {

    try {
      this.entriesState.set(await this.backend.commandLog());
      this.errorState.set(null);
    } catch (error) {
      this.errorState.set(toAppError(error));
    }
  }

  /** Maakt het log leeg; lukt dat niet, dan zegt een toast het en blijft de lijst staan. */
  async clear(): Promise<void> {

    try {
      await this.backend.clearCommandLog();
      this.entriesState.set([]);
    } catch (error) {
      this.toasts.failure(error);
    }
  }
}

/** Of twee paden dezelfde map zijn, ongeacht de richting van de schuine strepen en hoofdletters (Windows). */
export function sameFolder(a: string, b: string): boolean {

  const normalise = (path: string): string => path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

  return normalise(a) === normalise(b);
}
