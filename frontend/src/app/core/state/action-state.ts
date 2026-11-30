import { signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { ToastStore } from './toast-store';

/** Hoe een actie afliep: met wat ze opleverde, of met de fout. */
export type ActionResult<T> = { ok: true; value: T } | { ok: false; error: AppError };

/** Wat een actie nog meer doet naast uitvoeren en de fout bewaren. */
export interface ActionOptions {
  /**
   * Bepaalt of de fout getoond wordt. Geef `false` terug voor een fout die de aanroeper zelf
   * afhandelt, zoals een conflict of een geannuleerde actie.
   */
  report?: (error: AppError) => boolean;
  /** Loopt als de actie klaar is, goed of fout, nadat `busy` weer uit staat; voor het opnieuw laden. */
  after?: () => Promise<unknown> | void;
}

/**
 * Het "bezig" en "laatste fout" van een actie die de gebruiker start: opslaan, wisselen, weggooien.
 * Het zet `busy` aan, wist de vorige fout, vangt een nieuwe op en zet `busy` weer uit.
 *
 * ```ts
 * readonly busy = this.action.busy;
 * readonly actionError = this.action.error;
 *
 * const result = await this.action.run(() => this.backend.save(root), { after: () => this.load() });
 * ```
 *
 * Wie een tweede actie wil weigeren zolang de eerste loopt, kijkt zelf naar `busy()`.
 *
 * Met een ToastStore gaat de fout naar een toast rechtsonder in plaats van naar `error`: voor acties
 * waarvan de fout een gebeurtenis is, zonder knop die hem oplost (zie ToastStore). `error` blijft dan
 * `null`.
 *
 * ```ts
 * private readonly action = new ActionState(inject(ToastStore));
 * ```
 */
export class ActionState {

  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);

  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste actie mislukte; `null` zolang het goed ging of na `clear()`. */
  readonly error = this.errorState.asReadonly();

  constructor(private readonly toasts: ToastStore | null = null) {}

  async run<T>(task: () => Promise<T>, options: ActionOptions = {}): Promise<ActionResult<T>> {

    this.busyState.set(true);
    this.errorState.set(null);

    try {
      return { ok: true, value: await task() };
    } catch (error) {
      const appError = toAppError(error);

      if (options.report === undefined || options.report(appError)) {
        this.show(appError);
      }

      return { ok: false, error: appError };
    } finally {
      this.busyState.set(false);

      // Een fout in `after` mag het resultaat van de actie zelf niet vervangen.
      try {
        await options.after?.();
      } catch {
        // `after` ververst alleen; de actie is al gelukt of mislukt.
      }
    }
  }

  private show(error: AppError): void {

    if (this.toasts === null) {
      this.errorState.set(error);
    } else {
      this.toasts.failure(error);
    }
  }

  /** Verbergt de fout van de laatste actie. */
  clear(): void {

    this.errorState.set(null);
  }
}
