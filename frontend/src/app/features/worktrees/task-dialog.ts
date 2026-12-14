import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { AssistantStore } from '../../core/state/assistant-store';
import { sendGated } from '../../core/state/prompt-gate';
import { RepositoryStore } from '../../core/state/repository-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { Backend } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { sentGate } from '../assistant/sent-dialog';
import { MAX_ATTEMPTS, MAX_TASK, taskError } from './agent-rules';
import { ChangedText, InputText } from '../../shared/ui/field-events';

/** Hoe lang de titel van een taak mag zijn; zoals `MaxTaskTitle` in Go. */
export const MAX_TITLE = 80;

/** Wat de gebruiker invulde. */
export interface TaskChoice {
  title: string;
  task: string;
  attempts: number;
  /** Wanneer de scheduler de taak start: leeg (alleen op verzoek), `at:YYYY-MM-DDTHH:MM` of `window`. */
  startAt: string;
}

/** Wanneer een taak start, zoals de keuze in de dialoog. */
type When = 'manual' | 'at' | 'window';

const AT_PREFIX = 'at:';
const WINDOW = 'window';

/** Splitst `startAt` in de keuze en het tijdstip voor het invoerveld. */
function splitStartAt(startAt: string): { when: When; time: string } {

  if (startAt === WINDOW) {
    return { when: 'window', time: '' };
  }

  return startAt.startsWith(AT_PREFIX) ? { when: 'at', time: startAt.slice(AT_PREFIX.length) } : { when: 'manual', time: '' };
}

/** Wat de dialoog begint met: een bestaande taak om aan te passen, of niets voor een nieuwe. */
interface TaskContext {
  initial: TaskChoice | null;
}

/**
 * Zet een opdracht in de taakrij, of past er een aan: een titel (waar de naam van de worktree van
 * komt), de opdracht voor Claude Code en het aantal pogingen. Er start niets: dat doet Start in de rij.
 */
@Component({
  selector: 'app-task-dialog',
  imports: [CtrlEnter, InputText, ChangedText],
  template: `
    <form class="dialog dialog--wide task-dialog" (submit)="submit($event)">
      <h2 id="task-title" class="dialog__title">{{ context.initial ? 'Edit task' : 'Queue a task' }}</h2>
      <p id="task-message" class="dialog__message">
        The task waits in the queue until you start it. Starting makes the agent worktree and begins Claude Code with this task.
      </p>
      <label class="field">
        Title
        <input class="field__input" type="text" autocomplete="off" [value]="title()" [attr.maxlength]="maxTitle" (appInput)="title.set($event)" />
      </label>
      <label class="field">
        Task
        <textarea class="field__input" rows="6" [value]="task()" (appInput)="task.set($event)" (appCtrlEnter)="submit($event)"></textarea>
      </label>
      <div class="task-dialog__suggest">
        <button type="button" class="button button--small" [disabled]="!canSuggest()" [attr.aria-busy]="suggesting()" (click)="suggestTitle()">
          {{ suggesting() ? 'Thinking…' : 'Suggest a title from the task' }}
        </button>
        @if (writing(); as live) {
          <span class="dialog__hint" aria-live="polite">{{ live }}</span>
        }
        @if (suggestError(); as message) {
          <span class="dialog__hint dialog__error" role="alert">{{ message }}</span>
        }
      </div>
      @if (taskProblem(); as problem) {
        <p class="dialog__hint dialog__error" role="alert">{{ problem }}</p>
      }
      <label class="field">
        Attempts
        <select class="field__input" (appChange)="attempts.set(+$event)">
          @for (n of attemptChoices; track n) {
            <option [value]="n" [selected]="n === attempts()">{{ n === 1 ? '1 attempt' : n + ' attempts (best of ' + n + ')' }}</option>
          }
        </select>
      </label>
      <label class="field">
        When
        <select class="field__input" (appChange)="when.set($event === 'at' || $event === 'window' ? $event : 'manual')">
          <option value="manual" [selected]="when() === 'manual'">Now: only when I press Start</option>
          <option value="at" [selected]="when() === 'at'">At a time</option>
          <option value="window" [selected]="when() === 'window'">In the night window ({{ schedule.windowText() }})</option>
        </select>
      </label>
      @if (when() === 'at') {
        <label class="field">
          Start at
          <input class="field__input" type="datetime-local" [value]="time()" (appInput)="time.set($event)" />
        </label>
      }
      @if (when() !== 'manual') {
        <p class="dialog__hint">The app starts this task by itself while it runs, also from the tray, within the limit of scheduled agents. It only starts the agent: you merge the result.</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSave()">{{ context.initial ? 'Save' : 'Queue task' }}</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TaskDialog {

  protected readonly context = inject<TaskContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<TaskChoice | null>>(DialogRef);

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly assistant = inject(AssistantStore);
  protected readonly schedule = inject(ScheduleStore);

  protected readonly maxTitle = MAX_TITLE;
  protected readonly attemptChoices = Array.from({ length: MAX_ATTEMPTS }, (_unused, index) => index + 1);

  protected readonly title = signal(this.context.initial?.title ?? '');
  protected readonly task = signal(this.context.initial?.task ?? '');
  protected readonly attempts = signal(this.context.initial?.attempts ?? 1);
  private readonly initialWhen = splitStartAt(this.context.initial?.startAt ?? '');
  protected readonly when = signal<When>(this.initialWhen.when);
  protected readonly time = signal(this.initialWhen.time);
  private readonly startAt = computed(() => {
    switch (this.when()) {
      case 'at':
        return `${AT_PREFIX}${this.time()}`;
      case 'window':
        return WINDOW;
      default:
        return '';
    }
  });

  /** Een lege opdracht mag hier niet: er is dan niets om te starten. */
  protected readonly taskProblem = computed(() => (this.task().trim() === '' ? null : taskError(this.task())));
  protected readonly canSave = computed(
    () => this.title().trim() !== '' && this.task().trim() !== '' && this.taskProblem() === null && [...this.task()].length <= MAX_TASK
      && (this.when() !== 'at' || this.time() !== ''),
  );

  protected readonly suggesting = signal(false);
  protected readonly suggestError = signal<string | null>(null);
  /** Wat het model tot nu toe schreef, als het lokale model streamt. */
  protected readonly writing = computed(() => {
    const streamed = this.assistant.streamed();

    return this.suggesting() && streamed.name === 'task_label' ? streamed.text.trim() : '';
  });
  protected readonly canSuggest = computed(() => this.task().trim() !== '' && !this.suggesting() && this.repositories.isOpen());

  /** Laat een model een titel voor de taak voorstellen; de tekst van de taak gaat daarvoor naar dat model (met preview als de repository dat vraagt). */
  protected async suggestTitle(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const task = this.task().trim();

    if (root === undefined || task === '') {
      return;
    }

    this.suggesting.set(true);
    this.suggestError.set(null);
    this.assistant.clearStreamed();

    try {
      const label = await sendGated(this.backend, root, sentGate(this.dialog), {
        preview: () => this.backend.previewTaskLabel(root, task),
        send: (id, excluded) => this.backend.sendTaskLabel(root, id, excluded),
        direct: () => this.backend.suggestTaskLabel(root, task),
      });

      if (label !== null) {
        this.title.set(label.label);
      }
    } catch (error) {
      this.suggestError.set(describeCaught(error));
    } finally {
      this.suggesting.set(false);
    }
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSave()) {
      this.ref.close({ title: this.title().trim(), task: this.task().trim(), attempts: this.attempts(), startAt: this.startAt() });
    }
  }
}

/**
 * Vraagt een taak voor de rij.
 *
 * @returns de taak, of `null` bij annuleren.
 */
export async function askTask(dialog: Dialog, initial: TaskChoice | null = null): Promise<TaskChoice | null> {

  return (await openDialog<TaskChoice | null, TaskContext>(dialog, TaskDialog, {
    data: { initial },
    role: 'dialog',
    ariaLabelledBy: 'task-title',
    ariaDescribedBy: 'task-message',
  })) ?? null;
}
