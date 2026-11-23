import { DestroyRef, inject } from '@angular/core';

/**
 * Eén timer voor een store: werk dat later (`once`) of steeds opnieuw (`every`) moet gebeuren, tot `stop`. Een nieuwe
 * `once` of `every` vervangt wat er nog gepland was, zodat een store nooit twee rondes tegelijk heeft lopen. De timer
 * stopt vanzelf als de store verdwijnt. Wie meer dan één soort werk heeft, maakt meer dan één Poller.
 *
 * Alleen in een injectiecontext te maken (een veldinitialisatie of de constructor van een store).
 */
export class Poller {

  private timeout: ReturnType<typeof setTimeout> | undefined;
  private interval: ReturnType<typeof setInterval> | undefined;

  constructor() {

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /** Of er werk gepland staat. */
  get active(): boolean {

    return this.timeout !== undefined || this.interval !== undefined;
  }

  /** Roept `work` één keer aan na `ms`. Wat eerder gepland was, vervalt. */
  once(ms: number, work: () => void | Promise<void>): void {

    this.stop();
    this.timeout = setTimeout(() => {
      this.timeout = undefined;
      void work();
    }, ms);
  }

  /** Roept `work` aan elke `ms`, tot `stop`. Wat eerder gepland was, vervalt. */
  every(ms: number, work: () => void | Promise<void>): void {

    this.stop();
    this.interval = setInterval(() => void work(), ms);
  }

  /** Haalt het geplande werk weg. */
  stop(): void {

    clearTimeout(this.timeout);
    clearInterval(this.interval);
    this.timeout = undefined;
    this.interval = undefined;
  }
}
