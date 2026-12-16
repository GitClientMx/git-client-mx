import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend } from '../wails/backend';
import { RepositoryActivityStore } from './repository-activity-store';
import { RepositoryStore } from './repository-store';

/**
 * Wie de gebruiker op de forge van de geopende repository is: de gebruiker van het token, voor "Assigned to me" bij de open
 * issues en "Awaiting my review" bij de open pull requests op Dossiers. Eén vraag voor beide lijsten. Alleen met een token valt
 * er iets te weten; zonder blijft de naam leeg, en tonen de lijsten alleen alles.
 */
@Injectable({ providedIn: 'root' })
export class ForgeUserStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly store = inject(RepositoryActivityStore);

  private readonly userState = signal('');
  /** De gebruikersnaam op de forge; leeg als die niet bekend is. */
  readonly user = this.userState.asReadonly();

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  /** Of de forge kan zeggen wie de gebruiker is: alleen met een token. */
  private readonly knowsUser = computed(() => this.store.activity().supported && this.store.activity().hasToken);
  /** De laatste poging om de gebruiker op te halen mislukte: de volgende verversing probeert het opnieuw. */
  private retry = false;

  constructor() {

    // Wie "me" is, weet de backend bij Across repositories. Het hangt aan de repository en aan het token, niet aan elke
    // verversing van de lijst: anders viel "Assigned to me" bij elke poll even weg.
    effect(() => {
      const root = this.root();
      const known = this.knowsUser();

      untracked(() => {
        this.userState.set('');
        this.retry = false;

        if (root !== null && known) {
          void this.load(root);
        }
      });
    });

    // Lukte het ophalen niet, dan opnieuw bij het volgende antwoord van de forge: één fout zet het filter niet voorgoed uit.
    // Aan het eind van een verversing, niet aan het antwoord zelf: dat kan precies hetzelfde zijn als het vorige.
    effect(() => {
      const refreshed = !this.store.loading();

      untracked(() => {
        const root = this.root();

        if (refreshed && this.retry && root !== null && this.knowsUser()) {
          void this.load(root);
        }
      });
    });
  }

  private async load(root: string): Promise<void> {

    this.retry = false;

    try {
      const answer = await this.backend.acrossRepository('', root, false);

      if (this.root() === root) {
        this.userState.set(answer.forge.user);
      }
    } catch {
      // Zonder gebruiker blijft alleen All over, tot een volgende poging slaagt.
      this.retry = this.root() === root;
    }
  }
}
