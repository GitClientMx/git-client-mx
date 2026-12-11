import { Injectable, signal } from '@angular/core';

import { readStored, writeStored } from '../../shared/storage';

const KEY = 'agent-ask-first';

/**
 * Of "Ask me questions first" aan staat. Eén keuze voor New agent en het startvak op Dossiers, voor elke repository: aan
 * zolang de gebruiker hem niet uitzette, en daarna zoals hij hem het laatst zette, ook na een herstart.
 */
@Injectable({ providedIn: 'root' })
export class AskFirstStore {

  private readonly state = signal(readStored(KEY) !== 'false');

  readonly enabled = this.state.asReadonly();

  set(enabled: boolean): void {

    this.state.set(enabled);
    writeStored(KEY, String(enabled));
  }
}
