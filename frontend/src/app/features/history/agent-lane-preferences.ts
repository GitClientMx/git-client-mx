import { Injectable, effect, signal } from '@angular/core';
import { readStored, writeStored } from '../../shared/storage';

const LANES_KEY = 'history-agent-lanes';
const ONLY_KEY = 'history-only-agents';
const CHAIN_KEY = 'history-agent-chain';

/**
 * De twee keuzes voor agent-lanes in Historie, onthouden per gebruiker op deze machine: de lanes en
 * hun labels tonen (standaard aan), en alleen de commits van agents tonen (standaard uit).
 */
@Injectable({ providedIn: 'root' })
export class AgentLanePreferences {

  readonly lanes = signal(readStored(LANES_KEY) !== 'false');
  readonly only = signal(readStored(ONLY_KEY) === 'true');

  /** De wortel van de keten waarop gefilterd wordt; leeg: alle commits. */
  readonly chain = signal(readStored(CHAIN_KEY) ?? '');

  constructor() {

    effect(() => writeStored(LANES_KEY, String(this.lanes())));
    effect(() => writeStored(ONLY_KEY, String(this.only())));
    effect(() => writeStored(CHAIN_KEY, this.chain()));
  }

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
