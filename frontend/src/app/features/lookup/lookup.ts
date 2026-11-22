import { Injectable, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter, map } from 'rxjs';

import { LOOKUPS } from './lookups';

/**
 * Look up: welke pagina open is, en een weergave uit LOOKUPS openen. De tabbalk toont de open pagina
 * als tab naast Dossiers als het geen dossier is.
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

  /** Het eerste deel van het pad van de open pagina, zoals `dossiers` of `history`. */
  readonly page = computed(() => this.router.parseUrl(this.url()).root.children['primary']?.segments[0]?.path ?? '');
  /** De weergave uit LOOKUPS die open is, of null. */
  readonly entry = computed(() => LOOKUPS.find((lookup) => lookup.path === this.page()) ?? null);

  /** Opent een weergave uit LOOKUPS als pagina. */
  open(path: string): Promise<boolean> {

    return this.router.navigateByUrl(`/${path}`);
  }
}
