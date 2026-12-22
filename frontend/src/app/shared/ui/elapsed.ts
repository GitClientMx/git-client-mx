import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';

import { elapsedText } from '../format';

/**
 * Hoe lang iets al loopt, zoals "42 s" of "1:12", elke seconde bijgewerkt. Alleen dit element tikt: een lijst die de tijd zelf
 * uit een klok-signal las, rekende elke seconde al zijn kaarten opnieuw uit. Bestaat alleen zolang het in beeld is.
 */
@Component({
  selector: 'app-elapsed',
  template: '{{ text() }}',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Elapsed {

  /** Sinds wanneer: een datum, of wat `new Date` ervan maakt. */
  readonly since = input.required<Date | string | number>();

  private readonly now = signal(Date.now());

  protected readonly text = computed(() => elapsedText(this.now() - new Date(this.since()).getTime()));

  constructor() {

    const timer = setInterval(() => this.now.set(Date.now()), 1000);

    inject(DestroyRef).onDestroy(() => clearInterval(timer));
  }
}
