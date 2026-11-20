import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { MAX_ATTEMPTS, MAX_TASK, taskError } from './new-agent-dialog';

/** Hoe lang de titel van een taak mag zijn; zoals `MaxTaskTitle` in Go. */
export const MAX_TITLE = 80;

/** Wat de gebruiker invulde. */
export interface TaskChoice {
  title: string;
  task: string;
  attempts: number;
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
  template: `
    <form class="dialog dialog--wide task-dialog" (submit)="submit($event)">
      <h2 id="task-title" class="dialog__title">{{ context.initial ? 'Edit task' : 'Queue a task' }}</h2>
      <p id="task-message" class="dialog__message">
        The task waits in the queue until you start it. Starting makes the agent worktree and begins Claude Code with this task.
      </p>
      <label class="field">
        Title
        <input class="field__input" type="text" autocomplete="off" [value]="title()" [attr.maxlength]="maxTitle" (input)="title.set(value($event))" />
      </label>
      <label class="field">
        Task
        <textarea class="field__input" rows="6" [value]="task()" (input)="task.set(value($event))" (keydown.control.enter)="submit($event)"></textarea>
      </label>
      @if (taskProblem(); as problem) {
        <p class="dialog__hint dialog__error" role="alert">{{ problem }}</p>
      }
      <label class="field">
        Attempts
        <select class="field__input" (change)="attempts.set(+value($event))">
          @for (n of attemptChoices; track n) {
            <option [value]="n" [selected]="n === attempts()">{{ n === 1 ? '1 attempt' : n + ' attempts (best of ' + n + ')' }}</option>
          }
        </select>
      </label>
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

  protected readonly maxTitle = MAX_TITLE;
  protected readonly attemptChoices = Array.from({ length: MAX_ATTEMPTS }, (_unused, index) => index + 1);

  protected readonly title = signal(this.context.initial?.title ?? '');
  protected readonly task = signal(this.context.initial?.task ?? '');
  protected readonly attempts = signal(this.context.initial?.attempts ?? 1);

  /** Een lege opdracht mag hier niet: er is dan niets om te starten. */
  protected readonly taskProblem = computed(() => (this.task().trim() === '' ? null : taskError(this.task())));
  protected readonly canSave = computed(
    () => this.title().trim() !== '' && this.task().trim() !== '' && this.taskProblem() === null && [...this.task()].length <= MAX_TASK,
  );

  protected value(event: Event): string {

    return inputValue(event);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSave()) {
      this.ref.close({ title: this.title().trim(), task: this.task().trim(), attempts: this.attempts() });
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
