import { Injectable, effect, signal } from '@angular/core';

const LANES_KEY = 'history-agent-lanes';
const ONLY_KEY = 'history-only-agents';
const CHAIN_KEY = 'history-agent-chain';

/**
 * De twee keuzes voor agent-lanes in Historie, onthouden per gebruiker op deze machine: de lanes en
 * hun labels tonen (standaard aan), en alleen de commits van agents tonen (standaard uit).
 */
@Injectable({ providedIn: 'root' })
export class AgentLanePreferences {

  readonly lanes = signal(read(LANES_KEY) !== 'false');
  readonly only = signal(read(ONLY_KEY) === 'true');

  /** De wortel van de keten waarop gefilterd wordt; leeg: alle commits. */
  readonly chain = signal(read(CHAIN_KEY) ?? '');

  constructor() {

    effect(() => write(LANES_KEY, String(this.lanes())));
    effect(() => write(ONLY_KEY, String(this.only())));
    effect(() => write(CHAIN_KEY, this.chain()));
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

function read(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
