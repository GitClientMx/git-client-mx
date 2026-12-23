import { Injectable, inject } from '@angular/core';

import { Backend } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { RepositoryResource } from './repository-resource';

/**
 * Het adres van de remote van de actieve repository, voor de statusbalk: dat van de upstream van de
 * huidige branch, anders origin. Het blijft bij wisselen van branch of een nieuwe remote kloppen,
 * want het wordt bij elke `repository:changed` opnieuw opgevraagd.
 */
@Injectable({ providedIn: 'root' })
export class RemoteUrlStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  // Alleen een andere repository begint opnieuw; na een commit zou het adres anders even leeg knipperen. Zonder adres is de
  // statusbalk alleen minder informatief; een fout is hier ruis en wordt niet getoond.
  private readonly address = new RepositoryResource(this.repositories.root, (root) => this.backend.remoteUrl(root), '', {
    clearOnError: true,
    reloadOnChange: true,
  });

  /** Het adres zonder wachtwoord of token; leeg zonder repository of zonder remote. */
  readonly url = this.address.value;
}
