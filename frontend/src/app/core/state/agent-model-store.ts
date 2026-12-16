import { Injectable, signal } from '@angular/core';

import { readStored, writeStored } from '../../shared/storage';

const KEY = 'agent-model';

/** Het model van Claude Code voor een nieuwe agent: een alias (`claude --model`), of leeg voor de standaard van Claude Code. */
export type AgentModel = '' | 'fable' | 'opus' | 'sonnet' | 'haiku';

/** Een model om uit te kiezen, met de naam die de gebruiker ziet. */
export interface AgentModelOption {
  value: AgentModel;
  title: string;
}

/**
 * De modellen in de keuzelijst; de eerste is de standaard. Aliassen en geen volledige namen: een alias wijst steeds naar het
 * nieuwste model van die familie. De backend (validModel) neemt alleen deze aan.
 */
export const AGENT_MODELS: readonly AgentModelOption[] = [
  { value: '', title: 'Default' },
  { value: 'fable', title: 'Fable' },
  { value: 'opus', title: 'Opus' },
  { value: 'sonnet', title: 'Sonnet' },
  { value: 'haiku', title: 'Haiku' },
];

/** `value` als het een model uit de lijst is, anders de standaard. */
export function agentModel(value: string | null): AgentModel {

  return AGENT_MODELS.find((option) => option.value === value)?.value ?? '';
}

/**
 * Welk model een nieuwe agent krijgt. Eén keuze voor New agent en het startvak op Dossiers, voor elke repository: de
 * standaard van Claude Code tot de gebruiker een ander kiest, en daarna zoals hij het laatst koos, ook na een herstart.
 */
@Injectable({ providedIn: 'root' })
export class AgentModelStore {

  private readonly state = signal(agentModel(readStored(KEY)));

  readonly model = this.state.asReadonly();

  set(model: string): void {

    const chosen = agentModel(model);

    this.state.set(chosen);
    writeStored(KEY, chosen === '' ? null : chosen);
  }
}
