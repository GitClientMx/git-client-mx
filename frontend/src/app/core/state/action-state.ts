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
 * Er zijn twee manieren om de fout te tonen, en je kiest er bewust een:
 *
 * - `new ActionState()` bewaart hem in `error`, voor een fout die op de pagina blijft staan tot hij
 *   opgelost is, soms met een knop erbij (zie ErrorBanner).
 * - `ActionState.toasting(toasts)` zet hem in een toast rechtsonder, voor acties waarvan de fout een
 *   gebeurtenis is, zonder knop die hem oplost (zie ToastStore). `error` blijft dan `null`.
 *
 * ```ts
 * private readonly action = ActionState.toasting(inject(ToastStore));
 * ```
 */
export class ActionState {

  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  /** Telt de `reset()`-aanroepen: een run van daarvoor raakt de stand niet meer. */
  private generation = 0;

  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste actie mislukte; `null` zolang het goed ging of na `clear()`. */
  readonly error = this.errorState.asReadonly();

  /** @param onError wat er met een fout gebeurt in plaats van die in `error` te bewaren; zie `toasting`. */
  constructor(private readonly onError: ((error: AppError) => void) | null = null) {}

  /** Een actie waarvan de fout een toast wordt in plaats van in `error` te blijven staan. */
  static toasting(toasts: ToastStore): ActionState {

    return new ActionState((error) => toasts.failure(error));
  }

  async run<T>(task: () => Promise<T>, options: ActionOptions = {}): Promise<ActionResult<T>> {

    const generation = this.generation;

    this.busyState.set(true);
    this.errorState.set(null);

    try {
      return { ok: true, value: await task() };
    } catch (error) {
      const appError = toAppError(error);

      if (options.report === undefined || options.report(appError)) {
        this.show(appError, generation);
      }

      return { ok: false, error: appError };
    } finally {
      if (generation === this.generation) {
        this.busyState.set(false);
      }

      // Een fout in `after` mag het resultaat van de actie zelf niet vervangen.
      try {
        await options.after?.();
      } catch {
        // `after` ververst alleen; de actie is al gelukt of mislukt.
      }
    }
  }

  private show(error: AppError, generation: number): void {

    if (this.onError !== null) {
      // Een toast is een melding van wat er gebeurde; die klopt ook als de pagina intussen iets anders toont.
      this.onError(error);
    } else if (generation === this.generation) {
      this.errorState.set(error);
    }
  }

  /** Verbergt de fout van de laatste actie. */
  clear(): void {

    this.errorState.set(null);
  }

  /**
   * Begint opnieuw, bijvoorbeeld bij een andere repository: geen fout, niet bezig, en een actie die nog loopt zet
   * haar fout niet meer neer.
   */
  reset(): void {

    this.generation++;
    this.busyState.set(false);
    this.errorState.set(null);
  }
}
