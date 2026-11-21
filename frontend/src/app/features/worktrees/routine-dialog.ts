import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { MAX_TASK, taskError } from './new-agent-dialog';
import { MAX_TITLE } from './task-dialog';

/** Hoe lang de opdracht van een routine mag zijn: MAX_TASK min de ruimte die de backend overhoudt voor de grenzen. */
const MAX_ROUTINE_TASK = MAX_TASK - 2000;

/** Wat de gebruiker invulde. */
export interface RoutineChoice {
  title: string;
  task: string;
}

/** Wat de dialoog begint met: de routine om aan te passen. */
interface RoutineContext {
  initial: RoutineChoice;
}

/**
 * Past een routine aan: de titel en de opdracht voor Claude Code. De backend zet er zelf bij dat de
 * agent alleen voorstelt, en welke grenzen voor agents gelden.
 */
@Component({
  selector: 'app-routine-dialog',
  template: `
    <form class="dialog dialog--wide routine-dialog" (submit)="submit($event)">
      <h2 id="routine-title" class="dialog__title">Edit routine</h2>
      <p id="routine-message" class="dialog__message">
        The routine runs as an agent in its own worktree. It can only leave a branch for you to review in the merge queue; nothing is merged for you.
      </p>
      <label class="field">
        Title
        <input class="field__input" type="text" autocomplete="off" [value]="title()" [attr.maxlength]="maxTitle" (input)="title.set(value($event))" />
      </label>
      <label class="field">
        Task
        <textarea class="field__input" rows="8" [value]="task()" (input)="task.set(value($event))" (keydown.control.enter)="submit($event)"></textarea>
      </label>
      @if (taskProblem(); as problem) {
        <p class="dialog__hint dialog__error" role="alert">{{ problem }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSave()">Save</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoutineDialog {

  protected readonly context = inject<RoutineContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<RoutineChoice | null>>(DialogRef);

  protected readonly maxTitle = MAX_TITLE;

  protected readonly title = signal(this.context.initial.title);
  protected readonly task = signal(this.context.initial.task);

  protected readonly taskProblem = computed(() => (this.task().trim() === '' ? null : taskError(this.task())));
  protected readonly canSave = computed(
    () => this.title().trim() !== '' && this.task().trim() !== '' && this.taskProblem() === null && [...this.task()].length <= MAX_ROUTINE_TASK,
  );

  protected value(event: Event): string {

    return inputValue(event);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSave()) {
      this.ref.close({ title: this.title().trim(), task: this.task().trim() });
    }
  }
}

/**
 * Vraagt de nieuwe titel en opdracht van een routine.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askRoutine(dialog: Dialog, initial: RoutineChoice): Promise<RoutineChoice | null> {

  return (await openDialog<RoutineChoice | null, RoutineContext>(dialog, RoutineDialog, {
    data: { initial },
    role: 'dialog',
    ariaLabelledBy: 'routine-title',
    ariaDescribedBy: 'routine-message',
  })) ?? null;
}
