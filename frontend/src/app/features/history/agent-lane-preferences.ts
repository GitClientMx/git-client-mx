import { Injectable } from '@angular/core';
import { storedFlag, storedText } from '../../shared/storage';

const LANES_KEY = 'history-agent-lanes';
const ONLY_KEY = 'history-only-agents';
const CHAIN_KEY = 'history-agent-chain';

/**
 * De twee keuzes voor agent-lanes in Historie, onthouden per gebruiker op deze machine: de lanes en
 * hun labels tonen (standaard aan), en alleen de commits van agents tonen (standaard uit).
 */
@Injectable({ providedIn: 'root' })
export class AgentLanePreferences {

  readonly lanes = storedFlag(LANES_KEY, true);
  readonly only = storedFlag(ONLY_KEY, false);

  /** De wortel van de keten waarop gefilterd wordt; leeg: alle commits. */
  readonly chain = storedText(CHAIN_KEY);

  toggleLanes(): void {

    this.lanes.update((on) => !on);
  }

  setChain(root: string): void {

    this.chain.set(root);
  }

  toggleOnly(): void {

    this.only.update((on) => !on);
  }
}
