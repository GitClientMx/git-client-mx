import { DestroyRef, Injectable, effect, inject, signal, untracked } from '@angular/core';

import { Backend } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/**
 * Het adres van de remote van de actieve repository, voor de statusbalk: dat van de upstream van de
 * huidige branch, anders origin. Het blijft bij wisselen van branch of een nieuwe remote kloppen,
 * want het wordt bij elke `repo:changed` opnieuw opgevraagd.
 */
@Injectable({ providedIn: 'root' })
export class RemoteUrlStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly request = new Latest();

  private readonly urlState = signal('');

  /** Het adres zonder wachtwoord of token; leeg zonder repository of zonder remote. */
  readonly url = this.urlState.asReadonly();

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root ?? null;

      untracked(() => {
        this.urlState.set('');
        void this.load(root);
      });
    });

    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.repositories.repository()?.root) {
        void this.load(root);
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  private async load(root: string | null): Promise<void> {

    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const url = await this.backend.remoteUrl(root);

      if (isCurrent()) {
        this.urlState.set(url);
      }
    } catch {
      // Zonder adres is de statusbalk alleen minder informatief; een fout is hier ruis.
      if (isCurrent()) {
        this.urlState.set('');
      }
    }
  }
}
