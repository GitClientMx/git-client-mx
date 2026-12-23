import { Signal, WritableSignal, computed, linkedSignal } from '@angular/core';

import { listKeys } from './keys';

/** Wat Enter en Escape doen in het zoekveld boven de lijst. */
export interface CursorKeys<T> {
  /** De regel onder de cursor, of `null` bij een lege lijst. */
  enter?: (current: T | null) => void;
  /** Zonder dit laat de lijst Escape door, bijvoorbeeld aan de dialoog eromheen. */
  escape?: () => void;
}

/**
 * De gekozen regel in een zoekveld met een lijst eronder (combobox): de pijltjes lopen rond, de muis kiest mee, de regel
 * blijft in beeld, en `aria-activedescendant` wijst hem aan. Gaat `resetOn` om (een nieuwe zoekopdracht), dan staat de
 * cursor weer bovenaan.
 *
 * ```ts
 * protected readonly cursor = new ListCursor(this.choices, (index) => `branch-option-${index}`, this.filter);
 * ```
 *
 * In de template: `[attr.aria-activedescendant]="cursor.activeId()"`, `[id]="cursor.optionId(index)"`,
 * `[class.is-active]="index === cursor.index()"` en `(mouseenter)="cursor.set(index)"`.
 */
export class ListCursor<T> {

  private readonly indexState: WritableSignal<number>;

  /** De plek van de cursor in de lijst. */
  readonly index: Signal<number>;
  /** De regel onder de cursor, of `null` bij een lege lijst. */
  readonly current = computed(() => this.items()[this.index()] ?? null);
  /** Het id voor `aria-activedescendant`; `null` bij een lege lijst. */
  readonly activeId = computed(() => (this.items().length > 0 ? this.optionId(this.index()) : null));

  constructor(private readonly items: Signal<readonly T[]>, readonly optionId: (index: number) => string, resetOn: () => unknown = () => undefined) {

    this.indexState = linkedSignal({ source: resetOn, computation: () => 0 });
    this.index = this.indexState.asReadonly();
  }

  /** Zet de cursor op een regel, zoals onder de muis. */
  set(index: number): void {

    this.indexState.set(index);
  }

  /** Terug naar bovenaan, zoals bij het openen van het paneel. */
  reset(): void {

    this.indexState.set(0);
  }

  /** Pijltjes, Enter en Escape; geeft of de toets voor de lijst was (dan is hij ook `preventDefault`). */
  keydown(event: KeyboardEvent, keys: CursorKeys<T> = {}): boolean {

    const { enter } = keys;

    return listKeys(event, {
      count: this.items().length,
      active: this.index(),
      move: (index) => this.moveTo(index),
      enter: enter === undefined ? undefined : () => enter(this.current()),
      escape: keys.escape,
    });
  }

  /** Zet de cursor op een regel en houdt die in beeld als de lijst langer is dan het paneel. */
  private moveTo(index: number): void {

    this.indexState.set(index);
    document.getElementById(this.optionId(index))?.scrollIntoView?.({ block: 'nearest' });
  }
}
