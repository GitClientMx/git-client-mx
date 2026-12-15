import { Signal, computed, inject, linkedSignal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, ParamMap, Router, convertToParamMap } from '@angular/router';

import { onRepositorySwitch } from './on-repository-switch';
import { RepositoryStore } from './repository-store';

const NOTHING = convertToParamMap({});

/**
 * De query-parameters van een weergave die iets van één repository kiest: een bestand, een commit, een branch. Bij het
 * wisselen van repository vervalt die keuze: de URL wordt leeggemaakt, en tot dat gebeurd is zijn de parameters hier al
 * leeg, zodat de weergave niets van de vorige repository in de nieuwe opvraagt. Alleen in een injectiecontext.
 */
export function repositoryQueryParams(): Signal<ParamMap> {

  const route = inject(ActivatedRoute);
  const router = inject(Router);
  const repositories = inject(RepositoryStore);

  const params = toSignal(route.queryParamMap, { initialValue: route.snapshot.queryParamMap });
  const root = computed(() => repositories.repository()?.root ?? null);
  /** De parameters die er stonden toen de repository wisselde: die horen bij de vorige. */
  const stale = linkedSignal<string | null, ParamMap | null>({
    source: root,
    computation: (_root, previous) => (previous === undefined ? null : untracked(params)),
  });
  const current = computed(() => {
    // Altijd allebei lezen: `stale` moet de wissel zien, ook als de parameters toen leeg waren.
    const old = stale();
    const now = params();

    return now === old ? NOTHING : now;
  });

  untracked(current);

  onRepositorySwitch(root, (next) => {
    // Zonder repository gaat de app zelf naar het startscherm.
    if (next !== null) {
      void router.navigate([], { relativeTo: route, queryParams: {}, replaceUrl: true });
    }
  });

  return current;
}
