import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { PromptStore } from '../../core/state/prompt-store';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { labelOptions, normalizeLabel, promptFields, suggestionText } from './prompt-library-text';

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

/** Een naam en een opdracht die al ingevuld staan, bijvoorbeeld uit een issue. */
export interface NewAgentInitial {
  name: string;
  task: string;
  label?: string;
}

/** Wat de dialoog nodig heeft: de branch waar de worktrees vanaf beginnen, en eventueel wat al ingevuld staat. */
interface NewAgentContext {
  base: string;
  initial?: NewAgentInitial;
}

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
 * Een nieuwe agent: een naam, een opdracht waarmee Claude Code meteen begint, en hoeveel pogingen
 * (Best-of-N). Met meer dan één maakt de app de worktrees `<naam>-1` tot en met `-N`, met dezelfde
 * opdracht, en zet de cockpit ze als groep naast elkaar. Enter in de naam bevestigt; in de
 * opdracht is Enter een nieuwe regel en bevestigt Ctrl+Enter.
 */
@Component({
  selector: 'app-new-agent-dialog',
  template: `
    <form class="dialog dialog--wide new-agent" (submit)="submit($event)">
      <h2 id="new-agent-title" class="dialog__title">New agent</h2>

      <label class="field">
        Name
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          [value]="name()"
          [attr.aria-describedby]="nameError() === null ? null : 'new-agent-name-error'"
          [attr.aria-invalid]="nameError() !== null"
          (input)="name.set(value($event))"
        />
      </label>
      @if (nameError(); as error) {
        <p id="new-agent-name-error" class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="field">
        <span>Task <span class="field__optional">(optional)</span></span>
        <textarea
          class="field__input new-agent__task"
          rows="6"
          spellcheck="false"
          placeholder="What should Claude Code do? It starts with this as its first prompt."
          [value]="task()"
          [attr.aria-invalid]="taskError() !== null"
          (input)="task.set(value($event))"
          (keydown.control.enter)="submit($event)"
        ></textarea>
      </label>
      @if (taskError(); as error) {
        <p class="dialog__hint dialog__error">{{ error }}</p>
      }
      @if (fields().length > 0) {
        <p class="dialog__hint">Fill in before you create the agent: {{ fields().join(', ') }}</p>
      }

      <label class="field">
        <span>Kind of task <span class="field__optional">(optional)</span></span>
        <input
          class="field__input"
          list="new-agent-labels"
          placeholder="refactor, test, ui, migration, bugfix, docs, or your own"
          maxlength="30"
          autocomplete="off"
          spellcheck="false"
          [value]="label()"
          (input)="label.set(value($event))"
        />
      </label>
      <datalist id="new-agent-labels">
        @for (option of options(); track option) {
          <option [value]="option"></option>
        }
      </datalist>
      @if (suggestion(); as hint) {
        <p class="dialog__hint new-agent__suggestion">{{ hint }}</p>
      }

      <div class="new-agent__row">
        <fieldset class="choice">
          <legend class="dialog__hint">Attempts</legend>
          <div class="new-agent__attempts">
            @for (count of counts; track count) {
              <label class="choice__option">
                <input type="radio" name="new-agent-attempts" [checked]="attempts() === count" (change)="attempts.set(count)" />
                {{ count }}
              </label>
            }
          </div>
        </fieldset>

        <label class="field">
          <span class="dialog__hint">Start Claude Code</span>
          <select class="field__input" [value]="start()" (change)="start.set($any(value($event)))">
            <option value="terminal">In a terminal window</option>
            <option value="app">In the app</option>
            <option value="none">Do not start it</option>
          </select>
        </label>
      </div>

      <p class="dialog__hint">{{ summary() }}</p>

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ confirm() }}</button>
      </div>
    </form>
  `,
  styles: `
    .new-agent {
      &__task {
        min-height: 6lh;
        resize: vertical;
      }

      &__row {
        display: flex;
        flex-wrap: wrap;
        align-items: flex-end;
        gap: var(--space-4);
      }

      &__attempts {
        display: flex;
        gap: var(--space-3);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NewAgentDialog {

  protected readonly context = inject<NewAgentContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<NewAgentChoice | null>>(DialogRef);
  protected readonly value = inputValue;
  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);

  protected readonly name = signal(this.context.initial?.name ?? '');
  protected readonly task = signal(this.context.initial?.task ?? '');
  protected readonly attempts = signal(1);
  protected readonly start = signal<AgentStart>('terminal');
  protected readonly label = signal(this.context.initial?.label ?? '');

  private readonly prompts = inject(PromptStore);
  protected readonly options = computed(() => labelOptions(this.prompts.labels()));
  /** De suggestie voor het gekozen label, met de aantallen; leeg zolang er te weinig gegevens zijn. */
  protected readonly suggestion = computed(() => {
    const label = normalizeLabel(this.label());
    const found = this.prompts.suggestions().find((item) => item.label === label);

    return found === undefined ? null : suggestionText(found);
  });

  protected readonly nameError = computed(() => agentNameError(this.name().trim(), this.attempts()));
  protected readonly taskError = computed(() => taskError(this.task()));
  /** De `{plaats}`-velden die een sjabloon uit de promptbibliotheek nog heeft staan. */
  protected readonly fields = computed(() => promptFields(this.task()));
  protected readonly canSubmit = computed(() => this.name().trim() !== '' && this.nameError() === null && this.taskError() === null);
  protected readonly confirm = computed(() => (this.attempts() > 1 ? `Create ${this.attempts()} agents` : 'Create'));

  /** Wat er gebeurt, met de namen van de branches. */
  protected readonly summary = computed(() => {
    const name = this.name().trim() || '<name>';
    const count = this.attempts();
    const base = this.context.base;

    if (count === 1) {
      return `Creates the branch agent/${name} from ${base}, in .claude/worktrees/${name}.`;
    }

    const same = this.task().trim() === ''
      ? 'Without a task, you type it in each attempt yourself.'
      : 'Each one starts on the same task.';

    return `Creates agent/${name}-1 to agent/${name}-${count} from ${base}. ${same} The cockpit shows them side by side, so you can pick the best one.`;
  });

  protected submit(event: Event): void {

    event.preventDefault();

    if (!this.canSubmit()) {
      return;
    }

    this.ref.close({ name: this.name().trim(), task: this.task().trim(), attempts: this.attempts(), start: this.start(), label: normalizeLabel(this.label()) });
  }
}

/**
 * Vraagt naam, opdracht en aantal pogingen voor een nieuwe agent, vanaf `base`.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askNewAgent(dialog: Dialog, base: string, initial?: NewAgentInitial): Promise<NewAgentChoice | null> {

  return (await openDialog<NewAgentChoice | null, NewAgentContext>(dialog, NewAgentDialog, {
    data: { base, initial },
    ariaLabelledBy: 'new-agent-title',
  })) ?? null;
}
