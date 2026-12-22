import { Injectable, effect, inject, untracked } from '@angular/core';

import { Backend } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';
import { whenRepositoryChanged } from './when-repository-changed';

/**
 * Het adres van de remote van de actieve repository, voor de statusbalk: dat van de upstream van de
 * huidige branch, anders origin. Het blijft bij wisselen van branch of een nieuwe remote kloppen,
 * want het wordt bij elke `repository:changed` opnieuw opgevraagd.
 */
@Injectable({ providedIn: 'root' })
export class RemoteUrlStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly address = new Resource('', { clearOnError: true });

  /** Het adres zonder wachtwoord of token; leeg zonder repository of zonder remote. */
  readonly url = this.address.value;

  constructor() {

    // Alleen een andere repository begint opnieuw; na een commit zou het adres anders even leeg knipperen.
    effect(() => {
      const root = this.repositories.root();

      untracked(() => {
        this.address.reset();
        void this.load(root);
      });
    });

    whenRepositoryChanged(() => this.repositories.root(), (changed) => this.load(changed));
  }

  private async load(root: string | null): Promise<void> {

    if (root !== null) {
      // Zonder adres is de statusbalk alleen minder informatief; een fout is hier ruis en wordt niet getoond.
      await this.address.load(() => this.backend.remoteUrl(root));
    }
  }
}
