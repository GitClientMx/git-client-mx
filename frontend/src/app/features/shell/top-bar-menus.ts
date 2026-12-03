import { Injectable, Signal, effect, signal, untracked } from '@angular/core';

/**
 * Doet `work` bij elke volgende vraag aan een van de tellers van `TopBarMenus`; de stand van nu telt niet.
 * Alleen in een injectiecontext.
 */
export function whenAsked(count: Signal<number>, work: () => void): void {

  let seen = untracked(count);

  effect(() => {
    const current = count();

    if (current !== seen) {
      seen = current;
      untracked(work);
    }
  });
}

/**
 * Laat de pull-downs in de top bar opengaan van buiten de knop: met een sneltoets (Ctrl+B, Ctrl+O) of vanuit de command
 * palette. Elke vraag hoogt een teller op; het menu kijkt naar zijn teller en gaat open.
 */
@Injectable({ providedIn: 'root' })
export class TopBarMenus {

  private readonly branchState = signal(0);
  private readonly repositoryState = signal(0);

  /** Hoe vaak het branch-menu gevraagd is; alleen de verandering telt. */
  readonly branch = this.branchState.asReadonly();
  /** Hoe vaak het repository-menu gevraagd is. */
  readonly repository = this.repositoryState.asReadonly();

  openBranch(): void {

    this.branchState.update((count) => count + 1);
  }

  openRepository(): void {

    this.repositoryState.update((count) => count + 1);
  }
}
