import { Injectable, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { CanActivateFn, NavigationEnd, NavigationStart, RedirectCommand, Router } from '@angular/router';

import { RepositoryStore } from './repository-store';

/** Bij welke repository elke stap in de geschiedenis van de router hoort, op het nummer van de navigatie. */
@Injectable({ providedIn: 'root' })
class VisitedRepositories {

  private readonly repositories = inject(RepositoryStore);
  private readonly roots = new Map<number, string | null>();
  /** De stap waar de lopende navigatie naar teruggaat (of vooruit); `undefined` bij een gewone navigatie. */
  private restored: number | undefined;

  constructor() {

    inject(Router).events.pipe(takeUntilDestroyed()).subscribe((event) => {
      if (event instanceof NavigationStart) {
        this.restored = event.restoredState?.navigationId;
      } else if (event instanceof NavigationEnd) {
        this.roots.set(event.id, this.active());
      }
    });
  }

  /** Of de lopende navigatie teruggaat naar een stap van een andere repository dan de actieve. */
  returnsToOther(): boolean {

    const root = this.restored === undefined ? undefined : this.roots.get(this.restored);

    return root !== undefined && root !== this.active();
  }

  private active(): string | null {

    return this.repositories.repository()?.root ?? null;
  }
}

/**
 * Voor een weergave die iets van één repository in de URL zet (zie `repositoryQueryParams`): Terug en Vooruit naar een stap
 * van een andere repository openen haar zonder die keuze. Zet op de route ook `runGuardsAndResolvers: 'always'`, anders
 * wordt een stap binnen dezelfde weergave niet bekeken.
 */
export const sameRepository: CanActivateFn = (_route, state) => {

  const router = inject(Router);

  if (!inject(VisitedRepositories).returnsToOther() || !state.url.includes('?')) {
    return true;
  }

  return new RedirectCommand(router.parseUrl(state.url.split('?')[0]), { replaceUrl: true });
};
