import { computed, inject, Injectable, Injector, signal } from '@angular/core';

import { AgentCLI, Backend } from '../wails/backend';
import { readStored, writeStored } from '../../shared/storage';
import { WorktreeStore } from './worktree-store';

const CLI_KEY = 'agent-cli';
const CLAUDE = 'claude';

/** Een model om uit te kiezen, met de naam die de gebruiker ziet; `value` leeg is de standaard van de agent. */
export interface AgentModelOption {
  value: string;
  title: string;
}

/** Claude Code, tot de backend de lijst gaf: zo werkt de keuze ook als die lijst er (nog) niet is. */
const CLAUDE_CODE: AgentCLI = { id: CLAUDE, name: 'Claude Code', models: ['fable', 'opus', 'sonnet', 'haiku'], installed: true };

/** Waar het model van een agent bewaard is; bij Claude Code de sleutel van voor de keuze van de agent. */
function modelKey(cli: string): string {

  return cli === CLAUDE ? 'agent-model' : `agent-model:${cli}`;
}

/** De naam van een model in de lijst: de aliassen van Claude Code met een hoofdletter, andere namen zoals ze zijn. */
function modelTitle(cli: string, model: string): string {

  return cli === CLAUDE ? model.charAt(0).toUpperCase() + model.slice(1) : model;
}

/**
 * Met welke agent (Claude Code, Mistral Vibe, …) en welk model een nieuwe agent start. Eén keuze voor New agent, het
 * startvak op Dossiers en de start uit een issue, voor elke repository: Claude Code op zijn standaard tot de gebruiker iets
 * anders kiest, en daarna zoals hij het laatst koos, per agent zijn eigen model, ook na een herstart. De backend
 * (validAgent) controleert agent en model nog eens.
 */
@Injectable({ providedIn: 'root' })
export class AgentModelStore {

  private readonly backend = inject(Backend);
  private readonly injector = inject(Injector);
  private readonly list = signal<readonly AgentCLI[]>([CLAUDE_CODE]);
  private readonly chosen = signal(readStored(CLI_KEY) ?? CLAUDE);
  private readonly stored = signal<Record<string, string>>({});

  /** De agents om uit te kiezen, Claude Code eerst. */
  readonly agents = this.list.asReadonly();

  /** De gekozen agent; een die (nog) niet in de lijst staat, telt als Claude Code. */
  readonly agent = computed(() => this.list().find((agent) => agent.id === this.chosen()) ?? this.list()[0]);

  /** Het id van de gekozen agent, voor `NewAgents.cli`. */
  readonly cli = computed(() => this.agent().id);

  /** De modellen van de gekozen agent; de eerste is zijn standaard. */
  readonly models = computed<readonly AgentModelOption[]>(() => [
    { value: '', title: 'Default' },
    ...this.agent().models.map((model) => ({ value: model, title: modelTitle(this.agent().id, model) })),
  ]);

  /** Het gekozen model van de gekozen agent: een uit zijn lijst, anders zijn standaard. */
  readonly model = computed(() => {

    const cli = this.cli();
    const model = this.stored()[cli] ?? readStored(modelKey(cli)) ?? '';

    return this.agent().models.includes(model) ? model : '';
  });

  constructor() {

    void this.load();
  }

  /** Kiest de agent; zijn model is wat er voor hem het laatst gekozen was. */
  setCli(cli: string): void {

    this.chosen.set(cli);
    writeStored(CLI_KEY, cli === CLAUDE ? null : cli);
  }

  /** Kiest het model van de gekozen agent; een model buiten zijn lijst is de standaard. */
  set(model: string): void {

    const cli = this.cli();
    const chosen = this.agent().models.includes(model) ? model : '';

    this.stored.update((stored) => ({ ...stored, [cli]: chosen }));
    writeStored(modelKey(cli), chosen === '' ? null : chosen);
  }

  /** De modellen van de agent `cli`, zoals `models` voor de gekozen agent: Default eerst. */
  modelsOf(cli: string): readonly AgentModelOption[] {

    const agent = this.list().find((one) => one.id === cli);

    return [{ value: '', title: 'Default' }, ...(agent?.models ?? []).map((model) => ({ value: model, title: modelTitle(cli, model) }))];
  }

  /** De naam van een agent (`cli` leeg is Claude Code), voor in een knop of een melding. */
  nameOf(cli: string): string {

    return this.list().find((agent) => agent.id === (cli || CLAUDE))?.name ?? CLAUDE_CODE.name;
  }

  /** De naam van de agent van de worktree op `path`; bij een onbekende worktree Claude Code. */
  nameAt(path: string): string {

    // Pas hier: de store van de worktrees is niet nodig om een agent te kiezen.
    const worktrees = this.injector.get(WorktreeStore).worktrees();

    return this.nameOf(worktrees.find((worktree) => worktree.path === path)?.cli ?? '');
  }

  /** Haalt de agents bij de backend; lukt het niet, dan blijft alleen Claude Code. */
  private async load(): Promise<void> {

    try {
      const agents = await this.backend.agentClis();

      if (agents.length > 0) {
        this.list.set(agents);
      }
    } catch {
      // Zonder lijst blijft Claude Code de enige keuze, zoals voor er andere agents waren.
    }
  }
}
