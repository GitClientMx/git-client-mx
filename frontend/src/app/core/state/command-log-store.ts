import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommandEntry } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/**
 * Het commandolog: elke aanroep van git door de app, de nieuwste eerst. De backend houdt de laatste
 * duizend in het geheugen bij; deze store haalt ze op als de weergave open is en filtert ze.
 */
@Injectable({ providedIn: 'root' })
export class CommandLogStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly entriesState = signal<CommandEntry[]>([]);
  private readonly errorState = signal<AppError | null>(null);

  /** Alleen de mislukte aanroepen. */
  readonly onlyFailed = signal(false);
  /** Verbergt de aanroepen die alleen lezen (status, log, …): meestal het meeste lawaai. */
  readonly hideReads = signal(false);
  /** Alleen de aanroepen in de repository van het actieve tabblad. */
  readonly onlyThisRepository = signal(false);
  /** Tekst die in het commando of de uitvoer moet staan. */
  readonly query = signal('');

  readonly error = this.errorState.asReadonly();
  readonly total = computed(() => this.entriesState().length);
  readonly entries = computed(() => {
    const query = this.query().trim().toLowerCase();
    const root = this.repositories.repository()?.root ?? null;

    return this.entriesState().filter((entry) => {
      if (this.onlyFailed() && entry.exitCode === 0) {
        return false;
      }

      if (this.hideReads() && entry.readOnly) {
        return false;
      }

      if (this.onlyThisRepository() && root !== null && !sameFolder(entry.dir, root)) {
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

  /** Maakt het log leeg. */
  async clear(): Promise<void> {

    try {
      await this.backend.clearCommandLog();
      this.entriesState.set([]);
      this.errorState.set(null);
    } catch (error) {
      this.errorState.set(toAppError(error));
    }
  }
}

/** Of twee paden dezelfde map zijn, ongeacht de richting van de schuine strepen en hoofdletters (Windows). */
export function sameFolder(a: string, b: string): boolean {

  const normalise = (path: string): string => path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

  return normalise(a) === normalise(b);
}
