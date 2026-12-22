import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { AgentModelStore } from '../../core/state/agent-model-store';
import { AskFirstStore } from '../../core/state/ask-first-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AgentChoice, Backend } from '../../core/wails/backend';
import { DictateButton } from '../../shared/ui/dictate-button';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { agentFormState } from './agent-form-state';
import { MAX_ATTEMPTS } from './agent-rules';
import { canAskFirst, tooLongToAsk } from './ask-first';
import { TaskDraft } from './task-draft';
import { InputText } from '../../shared/ui/field-events';
import { WorktreeStore } from '../../core/state/worktree-store';
import { agentName } from '../dossiers/dossier-start-text';

/** Waar Claude Code start: in een eigen terminalvenster, in het terminalpaneel van de app, of niet. */
export type AgentStart = 'terminal' | 'app' | 'none';

/** De keuze uit de dialoog. */
export interface NewAgentChoice {
  name: string;
  /** De opdracht, zonder witruimte eromheen; leeg als er geen is. */
  task: string;
  attempts: number;
  start: AgentStart;
  /** "Ask me questions first": de agent vraagt en wacht voordat hij iets verandert. */
  askFirst: boolean;
  /** De agent: "claude" (Claude Code), "vibe", "gemini" of "codex". */
  cli: string;
  /** Het model van die agent; leeg is zijn standaard. */
  model: string;
  /** Per poging de agent en het model (121), als minstens één poging afwijkt van `cli` en `model`; anders weg. */
  agents?: AgentChoice[];
  /** Een testvangnet (119): de agent mag alleen tests veranderen. Alleen gezet als het zo is. */
  safetyNet?: boolean;
}

/** De issue waar een agent vandaan komt: staat als kaartje bovenaan de dialoog. */
export interface NewAgentIssue {
  number: number;
  /** De sleutel bij een tracker buiten de forge (`PROJ-45`); dan staat die op het kaartje in plaats van het nummer. */
  key?: string;
  title: string;
  url: string;
  /** "open" of "closed", zoals de forge het zegt. */
  state: string;
  /** De issue had onzichtbare tekens die een model wel leest; de opdracht toont ze als `⟦U+202E⟧` of `⟦tags: "…"⟧`. */
  hidden?: boolean;
}

/** Een naam en een opdracht die al ingevuld staan, bijvoorbeeld uit een issue. */
export interface NewAgentInitial {
  name: string;
  task: string;
  issue?: NewAgentIssue;
  failure?: NewAgentFailure;
  /** De agent legt een testvangnet aan (119): hij mag alleen tests veranderen. */
  safetyNet?: boolean;
}

/** De mislukte CI-job waar een agent vandaan komt: staat als kaartje bovenaan de dialoog. */
export interface NewAgentFailure {
  /** De naam van de job op de forge; kan leeg zijn. */
  job: string;
  /** De pagina van de job; leeg als de forge er geen geeft. */
  url: string;
  /** Onwaar als de forge de log niet gaf: dan staat die niet in de opdracht. */
  hasLog: boolean;
}

/** Wat de dialoog nodig heeft: de branch waar de worktrees vanaf beginnen, en eventueel wat al ingevuld staat. */
interface NewAgentContext {
  base: string;
  initial?: NewAgentInitial;
}

/** Een keuze voor waar Claude Code start, met één regel uitleg. */
interface StartOption {
  value: AgentStart;
  title: string;
  line: string;
}

/** De drie plekken waar Claude Code kan starten; de eerste is de standaard. */
const STARTS: readonly StartOption[] = [
  { value: 'app', title: 'In the app', line: 'Claude Code opens in the terminal panel, next to the cockpit.' },
  { value: 'terminal', title: 'Terminal window', line: 'Claude Code opens in its own window, outside the app.' },
  { value: 'none', title: "Don't start", line: 'Only the branch and the worktree; you start Claude Code later.' },
];

/**
 * Een nieuwe agent (canvas D24, opnieuw in D50): eerst de opdracht waarmee Claude Code meteen begint, dan de naam met `agent/` ervoor
 * (de branch die het wordt), hoeveel pogingen (Best-of-N), welk model en waar Claude Code start; standaard
 * in de app. Met meer dan één poging maakt de app de worktrees `<naam>-1` tot en met `-N`, met dezelfde opdracht, en zet
 * de cockpit ze als groep naast elkaar. Komt de agent uit een issue, dan staat die als kaartje bovenaan. Enter in de naam
 * bevestigt; in de opdracht is Enter een nieuwe regel en bevestigt Ctrl+Enter. Sinds D50: de hulpmiddelen (vragen eerst, uitwerken,
 * dicteren) staan op het vak van de opdracht, de rest op één kolom labels, de branch staat al ingevuld (task en de datum), en
 * de voet zegt wat er gemaakt wordt.
 */
@Component({
  selector: 'app-new-agent-dialog',
  imports: [CtrlEnter, DictateButton, Icon, InputText, TaskDraft],
  template: `
    <form class="dialog new-agent" (submit)="submit($event)">
      <header class="new-agent__head">
        <span class="new-agent__tile" aria-hidden="true"><app-icon name="sparkles" [size]="16" /></span>
        <span class="new-agent__intro">
          <h2 id="new-agent-title" class="dialog__title">New agent</h2>
          <span class="new-agent__sub">{{ agentLabel() }} works on its own branch from {{ context.base }}; your working folder stays as it is.</span>
        </span>
        <button type="button" class="quiet quiet--icon new-agent__close" aria-label="Close" title="Close" (click)="ref.close(null)">
          <app-icon name="close" [size]="14" />
        </button>
      </header>

      <div class="new-agent__body">
        @if (issue; as from) {
          <div class="new-agent__issue">
            <span class="new-agent__state" [class.new-agent__state--closed]="from.state === 'closed'">{{ stateText(from.state) }}</span>
            <span class="new-agent__issue-title" [title]="from.title"><b>{{ from.key ?? '#' + from.number }}</b> {{ from.title }}</span>
            @if (from.url !== '') {
              <button type="button" class="quiet new-agent__open" (click)="openPage(from.url)">Open issue ↗</button>
            }
          </div>
          @if (from.hidden) {
            <p class="new-agent__hidden" role="alert">
              This issue contains invisible characters that the agent would read but you would not see. They are shown in the task as
              <span class="mono">⟦…⟧</span>; read those parts before you start the agent.
            </p>
          }
        }

        @if (failure; as failed) {
          <div class="new-agent__issue">
            <span class="new-agent__state new-agent__state--failed">Failed</span>
            <span class="new-agent__issue-title" [title]="failed.job">
              <b>{{ failed.job || 'CI' }}</b> {{ failed.hasLog ? 'the end of its log is in the task' : 'the forge did not give the log' }}
            </span>
            @if (failed.url !== '') {
              <button type="button" class="quiet new-agent__open" (click)="openPage(failed.url)">Open job ↗</button>
            }
          </div>
        }

        @if (safetyNet) {
          <div class="new-agent__issue">
            <span class="new-agent__state">Safety net</span>
            <span class="new-agent__issue-title">
              Only tests, test configuration and build manifests may change. The app refuses other edits until you allow app code in its dossier.
            </span>
          </div>
        }

        <!-- Canvas D50: de opdracht met zijn hulpmiddelen op het vak zelf. -->
        <div class="new-agent__box">
          <textarea
            #taskField
            id="new-agent-task"
            class="new-agent__task"
            rows="5"
            spellcheck="false"
            cdkFocusInitial
            [attr.aria-label]="'Task: the first prompt of ' + agentLabel()"
            [placeholder]="'What should ' + agentLabel() + ' do? It starts with this as its first prompt.'"
            [value]="task()"
            [attr.aria-describedby]="taskError() !== null ? 'new-agent-task-error' : null"
            [attr.aria-invalid]="taskError() !== null"
            (appInput)="task.set($event)"
            (appCtrlEnter)="submit($event)"
          ></textarea>
          <div class="new-agent__tools">
            <label class="new-agent__ask" title="The agent reads the code, asks what is unclear and waits for your answer before it changes anything">
              <input type="checkbox" [checked]="askFirst.enabled() && askNote() === ''" [disabled]="askNote() !== ''" (change)="askFirst.set(!askFirst.enabled())" />
              Ask me questions first
              @if (askNote(); as note) {
                <span class="new-agent__note">{{ note }}</span>
              }
            </label>
            <span class="new-agent__space"></span>
            <app-task-draft [task]="task()" [root]="root" (drafted)="task.set($event)" />
            <app-dictate-button [target]="taskField" />
          </div>
        </div>
        @if (taskError(); as error) {
          <p id="new-agent-task-error" class="dialog__hint dialog__error">{{ error }}</p>
        }

        <div class="new-agent__rows">
          <label class="new-agent__label" for="new-agent-name">Branch</label>
          <span class="new-agent__name" [class.new-agent__name--invalid]="nameError() !== null">
            <span class="new-agent__prefix mono" aria-hidden="true">agent/</span>
            <input
              id="new-agent-name"
              class="new-agent__name-input mono"
              autocomplete="off"
              spellcheck="false"
              title="&quot;task&quot; and the date; type to choose your own"
              [value]="name()"
              [attr.aria-describedby]="nameError() === null ? null : 'new-agent-name-error'"
              [attr.aria-invalid]="nameError() !== null"
              (appInput)="ownName.set($event.trim() === '' ? null : $event)"
            />
          </span>
          @if (nameError(); as error) {
            <p id="new-agent-name-error" class="new-agent__under new-agent__under--error">{{ error }}</p>
          }

          <span id="new-agent-attempts" class="new-agent__label">Run</span>
          <span class="new-agent__line">
            <span class="view-switch new-agent__attempts" role="radiogroup" aria-labelledby="new-agent-attempts">
              @for (count of counts; track count) {
                <button type="button" role="radio" class="view-switch__option view-switch__option--text" [attr.aria-checked]="attempts() === count" (click)="attempts.set(count)">
                  {{ count }}
                </button>
              }
            </span>
            <span class="new-agent__muted">{{ attempts() > 1 ? 'Best of ' + attempts() + ': side by side in the cockpit, you keep the best' : 'attempt' }}</span>
          </span>

          <span id="new-agent-start" class="new-agent__label">Start in</span>
          <span class="view-switch new-agent__starts" role="radiogroup" aria-labelledby="new-agent-start">
            @for (option of starts; track option.value) {
              <button type="button" role="radio" class="view-switch__option view-switch__option--text" [attr.aria-checked]="start() === option.value" (click)="start.set(option.value)">
                {{ option.title }}
              </button>
            }
          </span>
          <p class="new-agent__under">{{ startLine() }}</p>

          <label class="new-agent__label" for="new-agent-cli">Agent</label>
          <span class="new-agent__line">
            <select id="new-agent-cli" class="new-agent__model" title="The program that works in the worktree" [value]="model.cli()" (change)="setCli($event)">
              @for (agent of model.agents(); track agent.id) {
                <option [value]="agent.id" [selected]="model.cli() === agent.id">{{ agent.name }}{{ agent.installed ? '' : ' (not installed)' }}</option>
              }
            </select>
            @if (!model.agent().installed) {
              <span class="new-agent__muted">not on the PATH: install it before it starts</span>
            }
          </span>

          <label class="new-agent__label" for="new-agent-model">Model</label>
          <span class="new-agent__line">
            <select
              id="new-agent-model"
              class="new-agent__model"
              title="The model the agent runs on; Default leaves the choice to the agent"
              [value]="model.model()"
              (change)="setModel($event)"
            >
              @for (option of model.models(); track option.value) {
                <option [value]="option.value" [selected]="model.model() === option.value">{{ option.title }}</option>
              }
            </select>
            @if (model.model() === '') {
              <span class="new-agent__muted">{{ agentLabel() }} chooses</span>
            }
          </span>

          @if (attempts() > 1) {
            @for (index of attemptIndexes(); track index) {
              <label class="new-agent__label" [for]="'new-agent-attempt-' + index">Attempt {{ index + 1 }}</label>
              <span class="new-agent__line">
                <select
                  class="new-agent__model"
                  [id]="'new-agent-attempt-' + index"
                  title="The agent of this attempt: compare agents on the same task"
                  (change)="setAttemptCli(index, $event)"
                >
                  <option value="" [selected]="override(index) === null">Same as above</option>
                  @for (agent of model.agents(); track agent.id) {
                    <option [value]="agent.id" [selected]="override(index)?.cli === agent.id">{{ agent.name }}{{ agent.installed ? '' : ' (not installed)' }}</option>
                  }
                </select>
                @if (override(index); as own) {
                  <select class="new-agent__model" [attr.aria-label]="'Model of attempt ' + (index + 1)" (change)="setAttemptModel(index, $event)">
                    @for (option of model.modelsOf(own.cli); track option.value) {
                      <option [value]="option.value" [selected]="own.model === option.value">{{ option.title }}</option>
                    }
                  </select>
                }
              </span>
            }
          }
        </div>
      </div>

      <footer class="new-agent__foot">
        <p class="new-agent__summary">
          <span>{{ summary() }}</span>
          <span class="new-agent__keys">Ctrl + Enter creates it</span>
        </p>
        <button type="button" class="quiet" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ confirm() }}</button>
      </footer>
    </form>
  `,
  styleUrl: './new-agent-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NewAgentDialog {

  protected readonly context = inject<NewAgentContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<NewAgentChoice | null>>(DialogRef);
  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);
  protected readonly starts = STARTS;
  protected readonly model = inject(AgentModelStore);
  /** De naam van de gekozen agent, in de teksten van de dialoog. */
  protected readonly agentLabel = computed(() => this.model.agent().name);
  protected readonly issue = this.context.initial?.issue ?? null;
  protected readonly failure = this.context.initial?.failure ?? null;
  protected readonly safetyNet = this.context.initial?.safetyNet ?? false;

  private readonly worktrees = inject(WorktreeStore);
  /** De naam die de gebruiker typte (of die uit een issue); `null` is de voorgestelde naam. */
  protected readonly ownName = signal<string | null>(this.context.initial?.name || null);
  protected readonly name = computed(() => this.ownName() ?? agentName(new Date(), this.worktrees.worktrees().map((worktree) => worktree.name)));
  protected readonly task = signal(this.context.initial?.task ?? '');
  protected readonly attempts = signal(1);
  /** Per poging een eigen agent en model (121); `null` is "Same as above". */
  private readonly overrides = signal<readonly (AgentChoice | null)[]>([]);
  protected readonly attemptIndexes = computed(() => Array.from({ length: this.attempts() }, (_, index) => index));
  protected readonly start = signal<AgentStart>('app');
  protected readonly askFirst = inject(AskFirstStore);
  protected readonly canAsk = computed(() => canAskFirst(this.task(), this.start()));
  /** Waarom "Ask me questions first" niet kan; leeg als het wel kan. Een lege opdracht telt niet: die komt nog. */
  protected readonly askNote = computed(() => (this.start() === 'none' ? `only when ${this.agentLabel()} starts` : this.tooLong() ? 'the task is too long for this' : ''));
  protected readonly startLine = computed(() => (STARTS.find((option) => option.value === this.start())?.line ?? '').replace('Claude Code', this.agentLabel()));
  protected readonly tooLong = computed(() => tooLongToAsk(this.task()));
  /** Aangevinkt én zinvol: een uitgeschakeld vinkje telt niet. */
  protected readonly asking = computed(() => this.askFirst.enabled() && this.canAsk());
  protected readonly root = inject(RepositoryStore).repository()?.root ?? '';

  private readonly backend = inject(Backend);
  private readonly form = agentFormState({ task: this.task, name: this.name, attempts: this.attempts });
  protected readonly nameError = this.form.nameError;
  protected readonly taskError = this.form.taskError;
  protected readonly canSubmit = this.form.complete;
  protected readonly confirm = computed(() => (this.attempts() > 1 ? `Create ${this.attempts()} agents` : 'Create agent'));

  /** Wat er gebeurt, met de echte namen van de branches. */
  protected readonly summary = computed(() => {
    const name = this.name().trim();
    const count = this.attempts();
    const base = this.context.base;

    if (this.nameError() !== null || name === '') {
      return 'Fix the branch name first.';
    }

    if (count === 1) {
      return `Creates agent/${name} from ${base}.`;
    }

    const same = this.task().trim() === '' ? ' Without a task you type it in each one yourself.' : '';

    return `Creates agent/${name}-1 to -${count} from ${base}.${same}`;
  });

  /** "Open" of "Closed" op het kaartje van de issue. */
  protected stateText(state: string): string {

    return state === '' ? 'Issue' : state.charAt(0).toUpperCase() + state.slice(1);
  }

  /** Opent de issue of de job in de browser. Een adres dat niet opent is geen reden voor een foutbalk. */
  protected openPage(url: string): void {

    void this.backend.openUrl(url).catch(() => undefined);
  }

  protected setCli(event: Event): void {

    this.model.setCli((event.target as HTMLSelectElement).value);
  }

  protected setModel(event: Event): void {

    this.model.set((event.target as HTMLSelectElement).value);
  }

  protected override(index: number): AgentChoice | null {

    return this.overrides()[index] ?? null;
  }

  protected setAttemptCli(index: number, event: Event): void {

    const cli = (event.target as HTMLSelectElement).value;

    this.setOverride(index, cli === '' ? null : { cli, model: '' });
  }

  protected setAttemptModel(index: number, event: Event): void {

    const own = this.override(index);

    if (own !== null) {
      this.setOverride(index, { cli: own.cli, model: (event.target as HTMLSelectElement).value });
    }
  }

  private setOverride(index: number, choice: AgentChoice | null): void {

    this.overrides.update((list) => {
      const next = [...list];

      next[index] = choice;

      return next;
    });
  }

  /** De agent van elke poging, als er minstens één afwijkt; anders `undefined`: dan geldt de keuze hierboven voor alle. */
  private attemptAgents(): AgentChoice[] | undefined {

    const count = this.attempts();
    const own = this.overrides().slice(0, count);

    if (count === 1 || own.every((choice) => choice === null || choice === undefined)) {
      return undefined;
    }

    const same = { cli: this.model.cli(), model: this.model.model() };

    return Array.from({ length: count }, (_, index) => own[index] ?? same);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (!this.canSubmit()) {
      return;
    }

    this.ref.close({
      name: this.name().trim(),
      task: this.task().trim(),
      attempts: this.attempts(),
      start: this.start(),
      askFirst: this.asking(),
      cli: this.model.cli(),
      model: this.model.model(),
      ...(this.attemptAgents() === undefined ? {} : { agents: this.attemptAgents() }),
      ...(this.safetyNet ? { safetyNet: true } : {}),
    });
  }
}

/**
 * Vraagt opdracht, naam en aantal pogingen voor een nieuwe agent, vanaf `base`.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askNewAgent(dialog: Dialog, base: string, initial?: NewAgentInitial): Promise<NewAgentChoice | null> {

  return (await openDialog<NewAgentChoice | null, NewAgentContext>(dialog, NewAgentDialog, {
    data: { base, initial },
    ariaLabelledBy: 'new-agent-title',
  })) ?? null;
}
