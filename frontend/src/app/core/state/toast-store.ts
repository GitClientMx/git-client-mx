import { Injectable, signal } from '@angular/core';

import { toAppError } from '../wails/app-error';
import { describeError } from '../wails/error-messages';

/** Wat voor melding het is. */
export type ToastKind = 'success' | 'error';

/** Een melding rechtsonder in het venster. */
export interface Toast {
  readonly id: number;
  readonly kind: ToastKind;
  readonly title: string | null;
  readonly message: string;
  /** Wat git of de forge erbij zei, klein en selecteerbaar onder de melding; leeg voor niets. */
  readonly detail: string;
  /** Hoe lang hij blijft staan, in ms; 0 is tot je hem sluit. */
  readonly timeout: number;
  /** Aan het wegfaden; na de animatie gaat hij uit de lijst. */
  readonly closing: boolean;
}

/** Wat er naast de melding nog in een toast kan. */
export interface ToastExtra {
  /** Een kop boven de melding, bijvoorbeeld wat er misging ("Dictation failed"). */
  readonly title?: string;
  /** Wat git of de forge erbij zei. */
  readonly detail?: string;
}

/** Een geslaagde actie lees je in een paar tellen; een fout blijft staan tot je hem gezien hebt. */
const TIMEOUT: Record<ToastKind, number> = { success: 5000, error: 0 };

/** Meer dan dit tegelijk is geen melding meer maar ruis: de oudste gaat dan weg. */
export const MAX_TOASTS = 4;

/** Zo lang duurt het wegfaden; gelijk aan de transitie in ToastViewport. */
export const TOAST_CLOSE_MS = 200;

/**
 * Meldingen over iets wat net gebeurde: een klik of actie die slaagde of misging. Ze verschijnen
 * rechtsonder, boven de statusbalk (zie ToastViewport), zoals in docker-desktop-mx.
 *
 * Wat een toestand is en geen gebeurtenis, zoals een lijst die niet laadt of een fout met een knop
 * om het op te lossen (Stash and retry, Ask Claude), hoort hier niet: dat blijft in de pagina staan
 * tot het opgelost is (zie ErrorBanner).
 */
@Injectable({ providedIn: 'root' })
export class ToastStore {

  private readonly items = signal<readonly Toast[]>([]);
  private counter = 0;

  /** De meldingen, de oudste eerst. */
  readonly toasts = this.items.asReadonly();

  /** Een fout; blijft staan tot je hem sluit. */
  error(message: string, extra: ToastExtra = {}): number {

    return this.add('error', message, extra);
  }

  /**
   * Een fout van de backend: de melding die bij de code hoort (zie `describeError`), met wat git of
   * de forge erbij zei als detail.
   */
  failure(error: unknown, title?: string): number {

    const appError = toAppError(error);

    return this.add('error', describeError(appError), { title, detail: appError.detail });
  }

  /**
   * Voert `task` uit; bij een fout wordt dat een toast (zie `failure`) en is het resultaat `null`. Voor
   * een stap die de rest van een handeling nodig heeft: de aanroeper stopt bij `null`.
   *
   * Een taak die zelf `null` oplevert, zoals een gekozen map die geannuleerd is, is dus ook `null`.
   */
  async attempt<T>(task: () => Promise<T>, title?: string): Promise<T | null> {

    try {
      return await task();
    } catch (error) {
      this.failure(error, title);

      return null;
    }
  }

  /** Een uitkomst die zelf zegt of ze mislukte, zoals die van een actie op de forge: als fout of als succes. */
  outcome(outcome: { readonly message: string; readonly failed: boolean }): number {

    return outcome.failed ? this.error(outcome.message) : this.success(outcome.message);
  }

  /** Iets wat gelukt is; verdwijnt na een paar tellen. */
  success(message: string, extra: ToastExtra = {}): number {

    return this.add('success', message, extra);
  }

  /** Laat hem wegfaden en haalt hem daarna weg. */
  close(id: number): void {

    this.items.update((items) => items.map((item) => (item.id === id ? { ...item, closing: true } : item)));
    setTimeout(() => this.items.update((items) => items.filter((item) => item.id !== id)), TOAST_CLOSE_MS);
  }

  private add(kind: ToastKind, message: string, extra: ToastExtra): number {

    this.counter += 1;

    const toast: Toast = {
      id: this.counter,
      kind,
      title: extra.title ?? null,
      message,
      detail: extra.detail ?? '',
      timeout: TIMEOUT[kind],
      closing: false,
    };
    // Dezelfde melding twee keer is één melding: de oude gaat weg, de nieuwe komt onderaan.
    const others = this.items().filter((item) => !sameText(item, toast));

    this.items.set([...others, toast].slice(-MAX_TOASTS));

    return toast.id;
  }
}

/** Of twee meldingen hetzelfde zeggen. */
function sameText(a: Toast, b: Toast): boolean {

  return a.kind === b.kind && a.title === b.title && a.message === b.message && a.detail === b.detail;
}
