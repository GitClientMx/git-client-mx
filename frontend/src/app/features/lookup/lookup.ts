import { Injectable, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, UrlTree } from '@angular/router';
import { filter, map } from 'rxjs';

import { LOOKUP_INDEX, LOOKUP_OUTLET, LOOKUPS } from './lookups';

/** Het pad in de outlet van het zijpaneel, of null als het dicht is. */
export function lookupPath(tree: UrlTree): string | null {

  const group = tree.root.children[LOOKUP_OUTLET];

  return group === undefined ? null : group.segments.map((segment) => segment.path).join('/');
}

/**
 * Het zijpaneel Look up: een tweede router-outlet (`lookup`) boven het dossier waar je mee bezig was.
 * Het dossier blijft eronder staan zoals het was; sluiten brengt je er meteen terug. Open en dicht
 * houden de query van de pagina eronder (zoals `?worktree=` van een dossier).
 */
@Injectable({ providedIn: 'root' })
export class Lookup {

  private readonly router = inject(Router);
  private readonly url = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map(() => this.router.url),
    ),
    { initialValue: this.router.url },
  );

  /** Wat in het zijpaneel staat: een pad uit LOOKUPS, de lijst (LOOKUP_INDEX), of null als het dicht is. */
  readonly path = computed(() => lookupPath(this.router.parseUrl(this.url())));
  readonly isOpen = computed(() => this.path() !== null);
  /** Het eerste deel van het pad van de pagina onder het paneel, zoals `dossiers` of `changes`. */
  readonly page = computed(() => this.router.parseUrl(this.url()).root.children['primary']?.segments[0]?.path ?? '');
  /** De weergave in het zijpaneel, of null bij de lijst of als het dicht is. */
  readonly entry = computed(() => LOOKUPS.find((lookup) => lookup.path === this.path()) ?? null);

  /** Opent een weergave in het zijpaneel, of de lijst. */
  open(path: string = LOOKUP_INDEX): Promise<boolean> {

    return this.router.navigate([{ outlets: { [LOOKUP_OUTLET]: path } }], { queryParamsHandling: 'preserve' });
  }

  close(): Promise<boolean> {

    return this.router.navigate([{ outlets: { [LOOKUP_OUTLET]: null } }], { queryParamsHandling: 'preserve' });
  }

  /** Open met de lijst, of dicht als het open is. */
  toggle(): Promise<boolean> {

    return this.isOpen() ? this.close() : this.open();
  }

  /** Zet wat in het zijpaneel staat over naar een gewone pagina; het paneel gaat dan dicht. */
  async asPage(): Promise<void> {

    const entry = this.entry();

    if (entry !== null) {
      await this.router.navigateByUrl(`/${entry.path}`);
    }
  }
}
