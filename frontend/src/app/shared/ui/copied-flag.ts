import { Signal, signal } from '@angular/core';

import { Poller } from '../../core/state/poller';

/**
 * Het korte "Copied" op een knop die net kopieerde. Roep `show` pas aan als het kopiëren lukte; nog eens kopiëren laat
 * de tijd opnieuw beginnen, en de timer stopt met de component. `key` zegt welke knop het was als er meer zijn.
 *
 * Alleen in een injectiecontext te maken (een veldinitialisatie).
 */
export class CopiedFlag<K = true> {

  private readonly state = signal<K | null>(null);
  private readonly poller = new Poller();

  /** Waarvoor er nu "Copied" staat, of `null`. */
  readonly key: Signal<K | null> = this.state.asReadonly();

  constructor(private readonly ms = 1500) {}

  show(key: K): void {

    this.state.set(key);
    this.poller.once(this.ms, () => this.state.set(null));
  }

  clear(): void {

    this.poller.stop();
    this.state.set(null);
  }
}
