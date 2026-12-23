import { ChangeDetectionStrategy, Component, booleanAttribute, DestroyRef, computed, inject, input, signal } from '@angular/core';

import { elapsedText, formatSeconds } from '../format';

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
  /** Voluit, zoals "2 min 5 s", in plaats van "2:05". */
  readonly long = input(false, { transform: booleanAttribute });

  private readonly now = signal(Date.now());

  protected readonly text = computed(() => {
    const ms = this.now() - new Date(this.since()).getTime();

    return this.long() ? formatSeconds(Math.max(0, Math.floor(ms / 1000))) : elapsedText(ms);
  });

  constructor() {

    const timer = setInterval(() => this.now.set(Date.now()), 1000);

    inject(DestroyRef).onDestroy(() => clearInterval(timer));
  }
}
