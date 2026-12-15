import { DestroyRef, inject } from '@angular/core';

import { Backend, BackendEvent } from '../wails/backend';

/**
 * Doet `work` als de backend meldt dat er iets veranderde in de repository die `root` nu noemt; een melding van een
 * andere repository telt niet. Het abonnement stopt met de store. Alleen in een injectiecontext.
 */
export function whenRepositoryChanged(root: () => string | null | undefined, work: (root: string) => unknown): void {

  const stop = inject(Backend).on(BackendEvent.RepositoryChanged, (changed) => {
    if (changed === root()) {
      void work(changed);
    }
  });

  inject(DestroyRef).onDestroy(stop);
}
