import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, SyncOperation } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { SyncStore } from './sync-store';

/** De keuzes voor vanzelf ophalen, in minuten; 0 is uit. */
export const AUTO_FETCH_CHOICES = [0, 5, 10, 15, 30] as const;

const MINUTES_KEY = 'auto-fetch-minutes';
const DEFAULT_MINUTES = 10;
/** Zo lang na het openen van een repository komt de eerste keer ophalen. */
const FIRST_DELAY_MS = 15_000;

/**
 * Vanzelf ophalen: elke paar minuten een fetch op de achtergrond, zodat ↓n in de top bar klopt
 * zonder op Ophalen te drukken. Zonder vragen: wil een remote een wachtwoord, dan mislukt het en
 * zegt de statusbalk dat, maar komt er geen dialoog.
 */
@Injectable({ providedIn: 'root' })
export class AutoFetchStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly sync = inject(SyncStore);
  private readonly changes = inject(ChangesStore);

  private first: ReturnType<typeof setTimeout> | undefined;
  private repeat: ReturnType<typeof setInterval> | undefined;
  private running = false;

  /** Om de hoeveel minuten; 0 is uit. Onthouden per machine. */
  readonly minutes = signal(readMinutes());
  /** Wanneer er voor het laatst opgehaald is, vanzelf of met de hand. */
  readonly lastFetch = signal<Date | null>(null);
  /** Waarom de laatste keer vanzelf ophalen mislukte. */
  readonly error = signal<AppError | null>(null);

  /** Een korte regel voor de statusbalk; leeg als er niets te melden is. */
  readonly status = computed(() => {
    if (this.error() !== null) {
      return 'Vanzelf ophalen mislukt';
    }

    const last = this.lastFetch();

    if (last !== null) {
      return `Opgehaald om ${last.toLocaleTimeString('nl-NL', { hour: '2-digit', minute: '2-digit' })}`;
    }

    return '';
  });

  constructor() {

    effect(() => write(MINUTES_KEY, String(this.minutes())));

    effect(() => {
      const root = this.repositories.repository()?.root ?? null;
      const minutes = this.minutes();

      untracked(() => this.schedule(root, minutes));
    });

    // Met de hand ophalen of pullen telt ook.
    effect(() => {
      const result = this.sync.result();

      if (result?.operation === SyncOperation.SyncFetch || result?.operation === SyncOperation.SyncPull) {
        untracked(() => {
          this.lastFetch.set(new Date());
          this.error.set(null);
        });
      }
    });

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /** Haalt nu op de achtergrond op; niet als er al iets loopt. */
  async fetchNow(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.running || this.sync.busy()) {
      return;
    }

    this.running = true;

    try {
      // Zonder remotes is er niets opgehaald, en valt er niets te melden.
      if (await this.backend.fetchInBackground(root)) {
        this.lastFetch.set(new Date());
        this.error.set(null);
        await this.changes.refresh();
      }
    } catch (error) {
      const appError = toAppError(error);

      // Bezig met iets anders is geen mislukking: de volgende keer weer.
      if (appError.code !== 'busy' && appError.code !== 'cancelled') {
        this.error.set(appError);
      }
    } finally {
      this.running = false;
    }
  }

  private schedule(root: string | null, minutes: number): void {

    this.stop();

    if (root === null) {
      this.lastFetch.set(null);
      this.error.set(null);

      return;
    }

    if (minutes <= 0) {
      return;
    }

    this.first = setTimeout(() => void this.fetchNow(), FIRST_DELAY_MS);
    this.repeat = setInterval(() => void this.fetchNow(), minutes * 60_000);
  }

  private stop(): void {

    clearTimeout(this.first);
    clearInterval(this.repeat);
  }
}

function readMinutes(): number {

  try {
    const stored = localStorage.getItem(MINUTES_KEY);
    const minutes = stored === null ? DEFAULT_MINUTES : Number(stored);

    return (AUTO_FETCH_CHOICES as readonly number[]).includes(minutes) ? minutes : DEFAULT_MINUTES;
  } catch {
    return DEFAULT_MINUTES;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
