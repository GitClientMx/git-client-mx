import { Portal } from '@angular/cdk/portal';
import { Injectable, computed, signal } from '@angular/core';

import { toAppError } from '../wails/app-error';
import { describeError } from '../wails/error-messages';

/** Wat voor melding het is: de toon van de kaart (canvas D51). */
export type ToastKind = 'success' | 'error' | 'warning' | 'info';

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
  /** Waar hij vandaan komt, klein boven de titel ("History"); leeg voor niets. */
  readonly context: string;
  /** Knoppen die bij de melding horen, rechtsonder in de kaart; `null` voor geen. */
  readonly actions: Portal<unknown> | null;
  /**
   * Vastgehouden door een pagina zolang het probleem bestaat (`hold`): sluiten verbergt hem alleen, en hij blijft geteld in
   * de statusbalk tot de pagina hem loslaat.
   */
  readonly held: boolean;
  /** Gesloten maar nog niet opgelost: niet in beeld, wel in de statusbalk. */
  readonly hidden: boolean;
  /** Of er een kruisje is; zonder gaat hij alleen weg als de pagina hem loslaat. */
  readonly closable: boolean;
}

/** Een melding die een pagina vasthoudt zolang het probleem er is (zie `hold`). */
export interface HeldToast {
  readonly kind: ToastKind;
  readonly title: string | null;
  readonly message: string;
  readonly detail?: string;
  readonly context?: string;
  readonly actions?: Portal<unknown> | null;
  readonly closable?: boolean;
  /** Sluiten is hier vergeten (Dismiss), niet wegleggen: voor iets dat alleen ter kennisgeving is. */
  readonly forget?: boolean;
  /**
   * Na zoveel ms gaat hij vanzelf dicht, met dezelfde klok als een gewone melding (die staat stil zolang de muis erop
   * staat); zonder blijft hij tot de pagina hem loslaat. Voor een aanbod dat verloopt, samen met `forget`.
   */
  readonly timeout?: number;
}

/** Wat er naast de melding nog in een toast kan. */
export interface ToastExtra {
  /** Een kop boven de melding, bijvoorbeeld wat er misging ("Dictation failed"). */
  readonly title?: string;
  /** Wat git of de forge erbij zei. */
  readonly detail?: string;
}

/** Een geslaagde actie lees je in een paar tellen; een fout blijft staan tot je hem gezien hebt. */
const TIMEOUT: Record<ToastKind, number> = { success: 5000, info: 8000, warning: 0, error: 0 };

/** Meer dan dit tegelijk is geen melding meer maar ruis: de oudste gaat dan weg. */
export const MAX_TOASTS = 4;

/** Zo lang duurt het wegfaden; gelijk aan de transitie in ToastViewport. */
export const TOAST_CLOSE_MS = 200;

/**
 * Alle meldingen, rechtsonder boven de statusbalk (zie ToastViewport; canvas D51). Een gebeurtenis (een actie die slaagde of
 * misging) komt met `success`, `error` of `failure`. Een toestand, zoals een lijst die niet laadt of een fout met een knop om
 * het op te lossen (Stash and retry, Let Claude fix this), houdt een pagina vast met `hold` (zie `heldToast`): die blijft tot
 * de pagina hem loslaat, en sluiten verbergt hem alleen, zodat de statusbalk hem nog telt.
 */
@Injectable({ providedIn: 'root' })
export class ToastStore {

  private readonly items = signal<readonly Toast[]>([]);
  private readonly hostState = signal(0);
  /** Wat Dismiss in de statusbalk doet met een vastgehouden melding: de pagina laat het probleem los. */
  private readonly dismissers = new Map<number, () => void>();
  /** Vastgehouden meldingen waar sluiten vergeten is (`HeldToast.forget`). */
  private readonly forgetting = new Set<number>();
  private counter = 0;

  /** De meldingen in beeld, de oudste eerst. */
  readonly toasts = computed(() => this.items().filter((item) => !item.hidden));
  /** Gesloten vastgehouden meldingen: het probleem is er nog. De statusbalk telt ze. */
  readonly kept = computed(() => this.items().filter((item) => item.held && item.hidden));
  /**
   * Of er een ToastViewport is die de meldingen toont. Zonder (een test van één pagina) laten pagina's hun melding zelf zien,
   * zoals voor D51.
   */
  readonly hosted = computed(() => this.hostState() > 0);

  /** Een ToastViewport toont de meldingen; de teruggegeven functie zegt dat hij weg is. */
  host(): () => void {

    this.hostState.update((count) => count + 1);

    return () => this.hostState.update((count) => count - 1);
  }

  /** Een toestand van een pagina als melding, tot `release`. `onDismiss` is wat Dismiss in de statusbalk doet. */
  hold(message: HeldToast, onDismiss?: () => void): number {

    this.counter += 1;

    const toast: Toast = { ...this.toToast(this.counter, message), held: true, timeout: message.timeout ?? 0 };

    this.items.update((items) => trim([...items, toast]));

    if (onDismiss !== undefined) {
      this.dismissers.set(toast.id, onDismiss);
    }

    if (message.forget) {
      this.forgetting.add(toast.id);
    }

    return toast.id;
  }

  /** Werkt een vastgehouden melding bij; verborgen blijft verborgen, behalve als hij iets nieuws zegt. */
  update(id: number, message: HeldToast): void {

    this.items.update((items) => items.map((item) => {
      if (item.id !== id) {
        return item;
      }

      const next = { ...this.toToast(id, message), held: true, timeout: message.timeout ?? 0 };

      return { ...next, hidden: item.hidden && sameText(item, next) };
    }));
  }

  /** De pagina laat de melding los: het probleem is weg, of de pagina is dicht. */
  release(id: number): void {

    this.dismissers.delete(id);
    this.forgetting.delete(id);
    this.items.update((items) => items.filter((item) => item.id !== id));
  }

  /** Zet een gesloten vastgehouden melding weer in beeld. */
  reveal(id: number): void {

    this.items.update((items) => trim([...items.filter((item) => item.id !== id), ...items.filter((item) => item.id === id).map((item) => ({ ...item, hidden: false }))]));
  }

  /** Dismiss in de statusbalk: de pagina vergeet het probleem (zoals Close vroeger), en de melding gaat weg. */
  dismiss(id: number): void {

    const dismiss = this.dismissers.get(id);

    this.release(id);
    dismiss?.();
  }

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

  /** Laat hem wegfaden en haalt hem daarna weg; een vastgehouden melding gaat naar de statusbalk. */
  close(id: number): void {

    if (this.forgetting.has(id)) {
      this.dismiss(id);

      return;
    }

    if (this.items().find((item) => item.id === id)?.held) {
      this.items.update((items) => items.map((item) => (item.id === id ? { ...item, hidden: true } : item)));

      return;
    }

    this.items.update((items) => items.map((item) => (item.id === id ? { ...item, closing: true } : item)));
    setTimeout(() => this.items.update((items) => items.filter((item) => item.id !== id)), TOAST_CLOSE_MS);
  }

  private add(kind: ToastKind, message: string, extra: ToastExtra): number {

    this.counter += 1;

    const toast = this.toToast(this.counter, { kind, title: extra.title ?? null, message, detail: extra.detail });
    // Dezelfde melding twee keer is één melding: de oude gaat weg, de nieuwe komt onderaan.
    const others = this.items().filter((item) => item.held || !sameText(item, toast));

    this.items.set(trim([...others, toast]));

    return toast.id;
  }

  private toToast(id: number, message: HeldToast): Toast {

    return {
      id,
      kind: message.kind,
      title: message.title,
      message: message.message,
      detail: message.detail ?? '',
      timeout: TIMEOUT[message.kind],
      closing: false,
      context: message.context ?? '',
      actions: message.actions ?? null,
      held: false,
      hidden: false,
      closable: message.closable ?? true,
    };
  }
}

/**
 * Hoogstens `MAX_TOASTS` in beeld: de oudste gewone melding gaat eerst. Vastgehouden meldingen blijven, ook als het er meer
 * zijn; die gaan pas weg als hun pagina ze loslaat.
 */
function trim(items: readonly Toast[]): Toast[] {

  const result = [...items];
  let shown = result.filter((item) => !item.hidden).length;

  for (let index = 0; index < result.length && shown > MAX_TOASTS; index++) {
    if (!result[index].held && !result[index].hidden) {
      result.splice(index, 1);
      index--;
      shown--;
    }
  }

  return result;
}

/** Of twee meldingen hetzelfde zeggen. */
function sameText(a: Toast, b: Toast): boolean {

  return a.kind === b.kind && a.title === b.title && a.message === b.message && a.detail === b.detail;
}
