import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, RiskyConfig, SyncOperation } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { Poller } from './poller';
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
 * zegt de statusbalk dat, maar komt er geen dialoog. Een remote waarvan de server uit staat, is geen
 * mislukking: de statusbalk zegt rustig dat hij offline is, en de andere remotes worden gewoon opgehaald.
 */
@Injectable({ providedIn: 'root' })
export class AutoFetchStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly sync = inject(SyncStore);
  private readonly changes = inject(ChangesStore);

  private readonly first = new Poller();
  private readonly repeat = new Poller();
  private running = false;

  /** Om de hoeveel minuten; 0 is uit. Onthouden per machine. */
  readonly minutes = signal(readMinutes());
  /** Wanneer er voor het laatst opgehaald is, vanzelf of met de hand. */
  readonly lastFetch = signal<Date | null>(null);
  /** Waarom de laatste keer vanzelf ophalen mislukte. */
  readonly error = signal<AppError | null>(null);
  /** De remotes waarvan de server de laatste keer niet antwoordde (uit, of geen netwerk). */
  readonly offline = signal<readonly string[]>([]);
  /**
   * De instellingen in de eigen config van de repository waarmee git een programma start (core.sshCommand,
   * credential.helper, ...) en die de gebruiker nog niet vertrouwt. Zolang er iets staat, haalt de app niet vanzelf op.
   */
  readonly untrusted = signal<readonly RiskyConfig[]>([]);

  /** Een korte regel voor de statusbalk; leeg als er niets te melden is. */
  readonly status = computed(() => {
    if (this.untrusted().length > 0) {
      return 'Automatic fetch is off: untrusted repository settings';
    }

    if (this.error() !== null) {
      return 'Automatic fetch failed';
    }

    const parts: string[] = [];
    const last = this.lastFetch();
    const offline = this.offline();

    if (last !== null) {
      parts.push(`Fetched at ${last.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`);
    }

    if (offline.length > 0) {
      parts.push(`${offline.join(', ')} offline`);
    }

    return parts.join(' · ');
  });

  /** De tooltip bij de regel in de statusbalk: de melding van git, of welke server niet antwoordde. */
  readonly detail = computed(() => {
    const untrusted = this.untrusted();

    if (untrusted.length > 0) {
      const list = untrusted.map((item) => `${item.key} = ${item.value}`).join('\n');

      return `This repository brings its own settings that make git start a program:\n${list}\nAutomatic fetch stays off until you trust them.`;
    }

    const error = this.error();

    if (error !== null) {
      return error.detail;
    }

    const offline = this.offline();

    if (offline.length > 0) {
      return `No answer from ${offline.join(', ')}: the server may be switched off, or the network is down. The next automatic fetch tries again.`;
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

    // Wat de repository bij het openen meebracht; een fetch kan het later bijwerken.
    effect(() => {
      const risks = this.repositories.repository()?.untrustedConfig ?? [];

      untracked(() => this.untrusted.set(risks));
    });

    // Met de hand ophalen of pullen telt ook.
    effect(() => {
      const result = this.sync.result();

      if (result?.operation === SyncOperation.SyncFetch || result?.operation === SyncOperation.SyncPull) {
        untracked(() => {
          this.lastFetch.set(new Date());
          this.error.set(null);

          // Een fetch haalt alle remotes op; lukte die, dan antwoordden ze allemaal. Een pull alleen de upstream.
          if (result.operation === SyncOperation.SyncFetch) {
            this.offline.set([]);
          }
        });
      }
    });
  }

  /** Haalt nu op de achtergrond op; niet als er al iets loopt. */
  async fetchNow(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.running || this.sync.busy()) {
      return;
    }

    this.running = true;

    try {
      const result = await this.backend.fetchInBackground(root);

      // Intussen een andere tab actief: dit antwoord hoort bij de vorige repository.
      if (root !== this.repositories.repository()?.root) {
        return;
      }

      // Niet vertrouwde config: niets opgehaald, en de statusbalk laat de knop Trust zien.
      if (result.untrusted) {
        this.untrusted.set(await this.backend.configRisks(root));

        return;
      }

      // Een server die uit staat is geen fout: de volgende ronde probeert het weer.
      this.offline.set(result.offline);
      this.error.set(null);

      // Zonder remotes, of als er geen antwoordde, is er niets opgehaald.
      if (result.fetched) {
        this.lastFetch.set(new Date());
        await this.changes.refresh();
      }
    } catch (error) {
      const appError = toAppError(error);

      // Bezig met iets anders is geen mislukking: de volgende keer weer.
      if (appError.code !== 'busy' && appError.code !== 'cancelled' && root === this.repositories.repository()?.root) {
        this.error.set(appError);
      }
    } finally {
      this.running = false;
    }
  }

  /** Vertrouwt de instellingen van de repository en haalt meteen op. */
  async trust(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.trustConfig(root);
      this.untrusted.set([]);
      await this.fetchNow();
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  private schedule(root: string | null, minutes: number): void {

    this.stop();

    if (root === null) {
      this.lastFetch.set(null);
      this.error.set(null);
      this.offline.set([]);

      return;
    }

    if (minutes <= 0) {
      return;
    }

    this.first.once(FIRST_DELAY_MS, () => this.fetchNow());
    this.repeat.every(minutes * 60_000, () => this.fetchNow());
  }

  private stop(): void {

    this.first.stop();
    this.repeat.stop();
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
