import { Signal, untracked } from '@angular/core';

import { onRepositorySwitch } from './on-repository-switch';
import { Resource, ResourceOptions } from './resource';
import { whenRepositoryChanged } from './when-repository-changed';

/** Hoe een `RepositoryResource` zich gedraagt, naast wat een `Resource` kan. */
export interface RepositoryResourceOptions<T> extends ResourceOptions<T> {
  /** Ook opnieuw laden als de backend meldt dat er iets veranderde in de open repository (`repository:changed`). */
  reloadOnChange?: boolean;
  /** Loopt bij een andere repository, na het leegmaken en vóór het laden: om wat er verder van de vorige was op te ruimen. */
  onSwitch?: () => void;
}

/**
 * Een `Resource` die bij de open repository hoort: bij een andere repository begint hij leeg en laadt hij die van de nieuwe,
 * en is er bij het aanmaken al een open, dan laadt hij meteen. `reload` haalt opnieuw op voor de repository die nu open is.
 * Alleen in een injectiecontext te maken, zoals een veldinitialisatie van een store.
 *
 * ```ts
 * private readonly list = new RepositoryResource(this.repositories.root, (root) => this.backend.lessons(root), null);
 * readonly lessons = this.list.value;
 * ```
 */
export class RepositoryResource<T> extends Resource<T> {

  constructor(
    private readonly root: Signal<string | null>,
    private readonly fetch: (root: string) => Promise<T>,
    initial: T,
    options: RepositoryResourceOptions<T> = {},
  ) {

    super(initial, options);

    onRepositorySwitch(root, () => {
      this.reset();
      options.onSwitch?.();
      void this.reload();
    }, { whenOpen: () => void this.reload() });

    if (options.reloadOnChange === true) {
      whenRepositoryChanged(root, () => this.reload());
    }
  }

  /** Haalt de waarde opnieuw op voor de repository die nu open is; zonder open repository gebeurt er niets. */
  async reload(): Promise<void> {

    const root = untracked(this.root);

    if (root !== null) {
      await this.load(() => this.fetch(root));
    }
  }
}
