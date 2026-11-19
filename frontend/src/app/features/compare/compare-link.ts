import { Router } from '@angular/router';

/**
 * Opent Compare met A en B in de URL; een lege kant kiest de gebruiker daar zelf. Met `direct` de
 * directe diff in plaats van die sinds de merge-base. Los van de weergave, zodat Historie, Branches
 * en de command palette hem kunnen openen zonder dat Compare in de eerste bundel komt (de route
 * laadt hem pas bij het eerste bezoek).
 */
export function openCompare(router: Router, a: string, b = '', direct = false): Promise<boolean> {

  return router.navigate(['/compare'], { queryParams: { a: a || null, b: b || null, diff: direct ? 'direct' : null } });
}

/**
 * Van twee commits uit een lijst met de nieuwste bovenaan: de oudste als A, de nieuwste als B. Zo
 * toont Compare wat er sinds de oudste bij kwam. Een commit die niet in de lijst staat, telt als
 * de oudste.
 */
export function olderFirst(hashes: readonly string[], first: string, second: string): { a: string; b: string } {

  const at = (hash: string): number => {
    const index = hashes.indexOf(hash);

    return index === -1 ? Number.MAX_SAFE_INTEGER : index;
  };

  return at(first) >= at(second) ? { a: first, b: second } : { a: second, b: first };
}
