import { DestroyRef, inject } from '@angular/core';

/**
 * Eén timer voor een store: werk dat later (`once`) of steeds opnieuw (`every`) moet gebeuren, tot `stop`. Een nieuwe
 * `once` of `every` vervangt wat er nog gepland was, zodat een store nooit twee rondes tegelijk heeft lopen. De timer
 * stopt vanzelf als de store verdwijnt. Wie meer dan één soort werk heeft, maakt meer dan één Poller.
 *
 * Een `every` rust zolang het venster verborgen is (geminimaliseerd of achter iets anders): niemand ziet dan wat
 * het oplevert. Zodra het venster weer zichtbaar is, loopt het werk meteen één keer en daarna op de oude tijd.
 *
 * Alleen in een injectiecontext te maken (een veldinitialisatie of de constructor van een store).
 */
export class Poller {

  private timeout: ReturnType<typeof setTimeout> | undefined;
  private interval: ReturnType<typeof setInterval> | undefined;
  private repeating: { ms: number; work: () => void | Promise<void> } | undefined;

  private readonly onVisibility = (): void => {

    if (this.repeating === undefined) {
      return;
    }

    if (document.hidden) {
      clearInterval(this.interval);
      this.interval = undefined;

      return;
    }

    if (this.interval === undefined) {
      // Eerst de timer, dan het werk: een fout in `work` mag het herhalen niet beëindigen.
      this.start(this.repeating);
      void this.repeating.work();
    }
  };

  constructor() {

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /** Of er werk gepland staat; ook een `every` dat rust omdat het venster verborgen is. */
  get active(): boolean {

    return this.timeout !== undefined || this.repeating !== undefined;
  }

  /** Roept `work` één keer aan na `ms`. Wat eerder gepland was, vervalt. */
  once(ms: number, work: () => void | Promise<void>): void {

    this.stop();
    this.timeout = setTimeout(() => {
      this.timeout = undefined;
      void work();
    }, ms);
  }

  /** Roept `work` aan elke `ms`, tot `stop`; rust bij een verborgen venster. Wat eerder gepland was, vervalt. */
  every(ms: number, work: () => void | Promise<void>): void {

    this.stop();
    this.repeating = { ms, work };
    document.addEventListener('visibilitychange', this.onVisibility);

    if (!document.hidden) {
      this.start(this.repeating);
    }
  }

  /** Haalt het geplande werk weg. */
  stop(): void {

    clearTimeout(this.timeout);
    clearInterval(this.interval);
    document.removeEventListener('visibilitychange', this.onVisibility);
    this.timeout = undefined;
    this.interval = undefined;
    this.repeating = undefined;
  }

  private start(repeating: { ms: number; work: () => void | Promise<void> }): void {

    // Nooit twee timers: een aanroep die er al een heeft lopen, vervangt die.
    clearInterval(this.interval);
    this.interval = setInterval(() => void repeating.work(), repeating.ms);
  }
}

/**
 * Een weergave die een store laat meekijken: elke `start` telt een kijker erbij en geeft een functie terug die hem
 * weer weghaalt. Zolang er minstens één kijker is, loopt `work` meteen en dan elke `ms` (met de rust van `Poller`
 * bij een verborgen venster); bij de laatste kijker stopt de timer.
 *
 * Alleen in een injectiecontext te maken, net als `Poller`.
 */
export class Watch {

  private watchers = 0;
  private readonly poller = new Poller();

  constructor(private readonly ms: number, private readonly work: () => void | Promise<void>) {}

  /** Of er nu iemand meekijkt. */
  get active(): boolean {

    return this.watchers > 0;
  }

  /**
   * Begint mee te kijken; de teruggegeven functie stopt dat, en doet niets bij een tweede aanroep. Het werk loopt
   * meteen, behalve bij een verborgen venster: dan loopt het zodra het venster weer zichtbaar is.
   */
  start(): () => void {

    this.watchers++;

    if (this.watchers === 1) {
      this.poller.every(this.ms, this.work);
    }

    if (!document.hidden) {
      void this.work();
    }

    let stopped = false;

    return () => {
      if (stopped) {
        return;
      }

      stopped = true;
      this.watchers--;

      if (this.watchers === 0) {
        this.poller.stop();
      }
    };
  }
}
