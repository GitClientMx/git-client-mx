import { Router } from '@angular/router';

import { OperationOutcome } from '../../core/state/operation-store';

/** Waar conflicten opgelost worden: Changes toont ze, met de balk om door te gaan of af te breken. */
export const CONFLICTS_URL = '/changes';

/** Gaat naar Changes als een merge, rebase, cherry-pick, revert of stash op een conflict stopte; anders niets. */
export async function showConflicts(router: Router, outcome: OperationOutcome): Promise<void> {

  if (outcome === 'conflict') {
    await router.navigateByUrl(CONFLICTS_URL);
  }
}
