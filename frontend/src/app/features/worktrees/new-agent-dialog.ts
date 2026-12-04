import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { afterNextRender, ChangeDetectionStrategy, Component, computed, ElementRef, inject, Injector, signal, viewChild } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { PromptStore } from '../../core/state/prompt-store';
import { Backend } from '../../core/wails/backend';
import { DictateButton } from '../../shared/ui/dictate-button';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { labelOptions, normalizeLabel, promptFields, suggestionText } from './prompt-library-text';
import { InputText } from '../../shared/ui/field-events';

/** Het grootste aantal pogingen van één opdracht; zoals `MaxAttempts` in Go. */
export const MAX_ATTEMPTS = 3;

/** Hoe lang een opdracht mag zijn, in tekens; zoals `MaxAgentTask` in Go. */
export const MAX_TASK = 6000;

/** Waar Claude Code start: in een eigen terminalvenster, in het terminalpaneel van de app, of niet. */
export type AgentStart = 'terminal' | 'app' | 'none';

/** De keuze uit de dialoog. */
export interface NewAgentChoice {
  name: string;
  /** De opdracht, zonder witruimte eromheen; leeg als er geen is. */
  task: string;
  attempts: number;
  start: AgentStart;
  /** De soort taak (refactor, test, ...), klein geschreven; leeg als de gebruiker er geen koos. */
  label: string;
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
}

/** Een naam en een opdracht die al ingevuld staan, bijvoorbeeld uit een issue. */
export interface NewAgentInitial {
  name: string;
  task: string;
  label?: string;
  issue?: NewAgentIssue;
  failure?: NewAgentFailure;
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
  { value: 'app', title: 'In the app', line: 'In the terminal panel, next to the cockpit' },
  { value: 'terminal', title: 'In a terminal window', line: 'Its own window, outside the app' },
  { value: 'none', title: 'Do not start it', line: 'Only the branch and the worktree' },
];

/** Een geldige naam voor een worktree; zoals `worktreeName` in Go. */
const NAME = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;

/**
 * Wat er mis is met de naam, of `null` als hij kan. Met meer pogingen komt er "-1" achter, en
 * moet die naam ook passen.
 */
export function agentNameError(name: string, attempts: number): string | null {

  const full = attempts > 1 ? `${name}-${attempts}` : name;

  if (name === '' || NAME.test(full)) {
    return null;
  }

  return NAME.test(name)
    ? `With ${attempts} attempts the name gets "-${attempts}" at the end: keep it at most ${64 - 1 - String(attempts).length} characters.`
    : 'Use letters, digits, "-" and "_", starting with a letter or digit.';
}

/**
 * Wat er mis is met de opdracht, of `null` als hij kan; leeg mag. Eén woord niet: Claude Code leest
 * een eerste argument als "update" als een eigen commando (zie `validTask` in Go).
 */
export function taskError(task: string): string | null {

  const text = task.trim();

  if (text === '') {
    return null;
  }

  if ([...text].length > MAX_TASK) {
    return `Keep the task at most ${MAX_TASK} characters.`;
  }

  return /\s/.test(text) ? null : 'Describe the task in more than one word.';
}

/**
 * Een nieuwe agent (canvas D24): eerst de opdracht waarmee Claude Code meteen begint, dan de naam met `agent/` ervoor
 * (de branch die het wordt), de soort taak als chips, hoeveel pogingen (Best-of-N) en waar Claude Code start; standaard
 * in de app. Met meer dan één poging maakt de app de worktrees `<naam>-1` tot en met `-N`, met dezelfde opdracht, en zet
 * de cockpit ze als groep naast elkaar. Komt de agent uit een issue, dan staat die als kaartje bovenaan. Enter in de naam
 * bevestigt; in de opdracht is Enter een nieuwe regel en bevestigt Ctrl+Enter.
 */
@Component({
  selector: 'app-new-agent-dialog',
  imports: [CtrlEnter, DictateButton, Icon, InputText],
  template: `
    <form class="dialog new-agent" (submit)="submit($event)">
      <header class="new-agent__head">
        <span class="new-agent__tile" aria-hidden="true"><app-icon name="sparkles" [size]="16" /></span>
        <span class="new-agent__intro">
          <h2 id="new-agent-title" class="dialog__title">New agent</h2>
          <span class="new-agent__sub">Claude Code works on its own branch from {{ context.base }}; your working folder stays as it is.</span>
        </span>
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

        <div class="new-agent__part">
          <div class="new-agent__label-row">
            <label class="new-agent__caps" for="new-agent-task">Task <i>· its first prompt</i></label>
            <app-dictate-button [target]="taskField" />
          </div>
          <textarea
            #taskField
            id="new-agent-task"
            class="field__input new-agent__task"
            rows="6"
            spellcheck="false"
            cdkFocusInitial
            placeholder="What should Claude Code do? It starts with this as its first prompt."
            [value]="task()"
            [attr.aria-describedby]="taskError() !== null ? 'new-agent-task-error' : null"
            [attr.aria-invalid]="taskError() !== null"
            (appInput)="task.set($event)"
            (appCtrlEnter)="submit($event)"
          ></textarea>
          @if (taskError(); as error) {
            <p id="new-agent-task-error" class="dialog__hint dialog__error">{{ error }}</p>
          }
          @if (fields().length > 0) {
            <p class="dialog__hint">Fill in before you create the agent: {{ fields().join(', ') }}</p>
          }
          <p class="dialog__hint">Ctrl + Enter creates the agent.</p>
        </div>

        <div class="new-agent__part">
          <label class="new-agent__caps" for="new-agent-name">Name</label>
          <span class="new-agent__name" [class.new-agent__name--invalid]="nameError() !== null">
            <span class="new-agent__prefix mono" aria-hidden="true">agent/</span>
            <input
              id="new-agent-name"
              class="new-agent__name-input mono"
              autocomplete="off"
              spellcheck="false"
              [value]="name()"
              [attr.aria-describedby]="nameError() === null ? null : 'new-agent-name-error'"
              [attr.aria-invalid]="nameError() !== null"
              (appInput)="name.set($event)"
            />
          </span>
          @if (nameError(); as error) {
            <p id="new-agent-name-error" class="dialog__hint dialog__error">{{ error }}</p>
          }
        </div>

        <div class="new-agent__part">
          <span id="new-agent-kind" class="new-agent__caps">Kind of task <i>· optional, for the suggestions later</i></span>
          <div class="new-agent__chips" role="group" aria-labelledby="new-agent-kind">
            @for (option of options(); track option) {
              <button type="button" class="new-agent__chip" [attr.aria-pressed]="chosen() === option" (click)="toggle(option)">{{ option }}</button>
            }
            @if (own(); as custom) {
              <button type="button" class="new-agent__chip" aria-pressed="true" (click)="toggle(custom)">{{ custom }}</button>
            }
            @if (typing()) {
              <input
                #ownInput
                class="field__input new-agent__own"
                aria-label="Your own kind of task"
                placeholder="your own"
                maxlength="30"
                autocomplete="off"
                spellcheck="false"
                [value]="label()"
                (appInput)="label.set($event)"
                (keydown.enter)="finishOwn($event)"
                (blur)="typing.set(false)"
              />
            } @else {
              <button type="button" class="new-agent__chip new-agent__chip--add" (click)="startOwn()">+ your own</button>
            }
          </div>
          @if (suggestion(); as hint) {
            <p class="dialog__hint new-agent__suggestion">{{ hint }}</p>
          }
        </div>

        <div class="new-agent__row">
          <div class="new-agent__part">
            <span id="new-agent-attempts" class="new-agent__caps">Attempts</span>
            <span class="view-switch new-agent__attempts" role="radiogroup" aria-labelledby="new-agent-attempts">
              @for (count of counts; track count) {
                <button
                  type="button"
                  role="radio"
                  class="view-switch__option view-switch__option--text"
                  [attr.aria-checked]="attempts() === count"
                  (click)="attempts.set(count)"
                >{{ count }}</button>
              }
            </span>
            @if (attempts() > 1) {
              <p class="dialog__hint new-agent__best">Best of {{ attempts() }}: side by side in the cockpit, keep the best</p>
            }
          </div>

          <fieldset class="new-agent__part new-agent__starts">
            <legend class="new-agent__caps">Start Claude Code</legend>
            @for (option of starts; track option.value) {
              <label class="new-agent__start" [class.new-agent__start--on]="start() === option.value">
                <input type="radio" name="new-agent-start" [value]="option.value" [checked]="start() === option.value" (change)="start.set(option.value)" />
                <span class="new-agent__start-title">
                  {{ option.title }}
                  @if (option.value === 'app') {
                    <span class="new-agent__default">default</span>
                  }
                </span>
                <span class="new-agent__start-line">{{ option.line }}</span>
              </label>
            }
          </fieldset>
        </div>
      </div>

      <footer class="new-agent__foot">
        <p class="dialog__hint new-agent__summary">{{ summary() }}</p>
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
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
  protected readonly issue = this.context.initial?.issue ?? null;
  protected readonly failure = this.context.initial?.failure ?? null;

  protected readonly name = signal(this.context.initial?.name ?? '');
  protected readonly task = signal(this.context.initial?.task ?? '');
  protected readonly attempts = signal(1);
  protected readonly start = signal<AgentStart>('app');
  protected readonly label = signal(this.context.initial?.label ?? '');
  /** Het veldje achter "+ your own" staat open. */
  protected readonly typing = signal(false);

  private readonly backend = inject(Backend);
  private readonly injector = inject(Injector);
  private readonly ownInput = viewChild<ElementRef<HTMLInputElement>>('ownInput');
  private readonly prompts = inject(PromptStore);
  protected readonly options = computed(() => labelOptions(this.prompts.labels()));
  /** Het gekozen label zoals Go het bewaart; leeg als er geen is. */
  protected readonly chosen = computed(() => normalizeLabel(this.label()));
  /** Een eigen label dat (nog) niet bij de chips staat, als chip ernaast; niet zolang het veldje ervoor open is. */
  protected readonly own = computed(() => {
    const label = this.chosen();

    return label === '' || this.typing() || this.options().includes(label) ? null : label;
  });

  /** De suggestie voor het gekozen label, met de aantallen; leeg zolang er te weinig gegevens zijn. */
  protected readonly suggestion = computed(() => {
    const label = this.chosen();
    const found = this.prompts.suggestions().find((item) => item.label === label);

    return found === undefined ? null : suggestionText(found);
  });

  protected readonly nameError = computed(() => agentNameError(this.name().trim(), this.attempts()));
  protected readonly taskError = computed(() => taskError(this.task()));
  /** De `{plaats}`-velden die een sjabloon uit de promptbibliotheek nog heeft staan. */
  protected readonly fields = computed(() => promptFields(this.task()));
  protected readonly canSubmit = computed(() => this.name().trim() !== '' && this.nameError() === null && this.taskError() === null);
  protected readonly confirm = computed(() => (this.attempts() > 1 ? `Create ${this.attempts()} agents` : 'Create agent'));

  /** Wat er gebeurt, met de namen van de branches en de map. */
  protected readonly summary = computed(() => {
    const name = this.name().trim() || '<name>';
    const count = this.attempts();
    const base = this.context.base;

    if (count === 1) {
      return `Creates agent/${name} from ${base}, in .claude/worktrees/${name}.`;
    }

    const same = this.task().trim() === ''
      ? 'Without a task you type it in each one yourself.'
      : 'Each one starts on the same task.';

    return `Creates agent/${name}-1 to agent/${name}-${count} from ${base}. ${same}`;
  });

  /** "Open" of "Closed" op het kaartje van de issue. */
  protected stateText(state: string): string {

    return state === '' ? 'Issue' : state.charAt(0).toUpperCase() + state.slice(1);
  }

  /** Opent de issue of de job in de browser. Een adres dat niet opent is geen reden voor een foutbalk. */
  protected openPage(url: string): void {

    void this.backend.openUrl(url).catch(() => undefined);
  }

  /** Eén soort tegelijk: een klik op de gekozen chip zet hem uit. */
  protected toggle(option: string): void {

    this.typing.set(false);
    this.label.set(this.chosen() === option ? '' : option);
  }

  /** "+ your own": een leeg veldje in plaats van de knop, met de focus erin. */
  protected startOwn(): void {

    this.label.set('');
    this.typing.set(true);
    afterNextRender(() => this.ownInput()?.nativeElement.focus(), { injector: this.injector });
  }

  /** Enter in het eigen veldje sluit het (het label blijft staan); het formulier bevestigt dan nog niet. */
  protected finishOwn(event: Event): void {

    event.preventDefault();
    this.typing.set(false);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (!this.canSubmit()) {
      return;
    }

    this.ref.close({ name: this.name().trim(), task: this.task().trim(), attempts: this.attempts(), start: this.start(), label: this.chosen() });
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
