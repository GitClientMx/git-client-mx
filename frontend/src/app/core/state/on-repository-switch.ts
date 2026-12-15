import { Signal, effect, untracked } from '@angular/core';

/** Wat `onRepositorySwitch` nog meer doet. */
export interface RepositorySwitchOptions {
  /** Loopt meteen als er bij het aanmaken al een repository open is, voor de eerste keer laden. */
  whenOpen?: () => void;
}

/**
 * Doet `handler` als de repository in de tab een andere wordt: wat van de vorige geladen is, hoort daar niet. De stand
 * bij het aanmaken telt niet als wissel; geef daarvoor `whenOpen` mee. Alleen in een injectiecontext.
 *
 * ```ts
 * onRepositorySwitch(this.root, () => this.reset(), { whenOpen: () => void this.load() });
 * ```
 */
export function onRepositorySwitch<T extends string | null | undefined>(
  root: Signal<T>,
  handler: (next: T) => void,
  options: RepositorySwitchOptions = {},
): void {

  let last = untracked(root);

  effect(() => {
    const next = root();

    if (next !== last) {
      last = next;
      untracked(() => handler(next));
    }
  });

  if (options.whenOpen !== undefined && last !== null && last !== undefined) {
    untracked(options.whenOpen);
  }
}
