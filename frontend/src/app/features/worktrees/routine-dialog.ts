import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { RoutineSchedule } from '../../core/wails/backend';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { MAX_TASK, taskError } from './agent-rules';
import { MAX_TITLE } from './task-dialog';
import { InputText } from '../../shared/ui/field-events';

/** Hoe lang de opdracht van een routine mag zijn: MAX_TASK min de ruimte die de backend overhoudt voor de grenzen. */
const MAX_ROUTINE_TASK = MAX_TASK - 2000;

/** Wat de gebruiker invulde. */
export interface RoutineChoice {
  title: string;
  task: string;
  schedule: RoutineSchedule;
}

/** De ritmes om uit te kiezen, met hun uitleg. */
export const SCHEDULES: { value: RoutineSchedule; label: string }[] = [
  { value: '', label: 'Only when I press Run now' },
  { value: 'daily', label: 'Every day (while the app is open)' },
  { value: 'after_merge', label: 'After every merge into the main branch (while the app is open)' },
];

/** Wat de dialoog begint met: de routine om aan te passen, of een lege om toe te voegen. */
interface RoutineContext {
  initial: RoutineChoice;
  adding: boolean;
  pushes: boolean;
}

/**
 * Voegt een routine toe of past er een aan: de titel, de opdracht voor Claude Code en het ritme. De backend zet er zelf bij dat de
 * agent alleen voorstelt (of, bij de publiceerroutine, wat hij mag pushen), en welke grenzen voor agents gelden.
 */
@Component({
  selector: 'app-routine-dialog',
  imports: [CtrlEnter, InputText],
  template: `
    <form class="dialog dialog--wide routine-dialog" (submit)="submit($event)">
      <h2 id="routine-title" class="dialog__title">{{ context.adding ? 'Add routine' : 'Edit routine' }}</h2>
      <p id="routine-message" class="dialog__message">
        The routine runs as an agent in its own worktree.
        @if (context.pushes) {
          It pushes the main branch and the tags to GitHub and Codeberg without asking you first.
        } @else {
          It can only leave a branch for you to review in the merge queue; nothing is merged for you.
        }
      </p>
      <label class="field">
        Title
        <input class="field__input" type="text" autocomplete="off" [value]="title()" [attr.maxlength]="maxTitle" (appInput)="title.set($event)" />
      </label>
      <label class="field">
        Task
        <textarea class="field__input" rows="8" [value]="task()" (appInput)="task.set($event)" (appCtrlEnter)="submit($event)"></textarea>
      </label>
      <label class="field">
        When
        <select class="field__input" (change)="kind.set(scheduleValue($event))">
          @for (option of schedules; track option.value) {
            <option [value]="option.value" [selected]="option.value === kind()">{{ option.label }}</option>
          }
        </select>
      </label>
      @if (kind() === 'daily') {
        <label class="field">
          At what time? (optional, empty means every 24 hours)
          <input class="field__input" type="time" [value]="time()" (appInput)="time.set($event)" />
        </label>
      }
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
  protected readonly schedules = SCHEDULES;

  protected readonly title = signal(this.context.initial.title);
  protected readonly task = signal(this.context.initial.task);
  /** Het soort ritme, zonder tijdstip: `daily@09:30` is hier `daily`. */
  protected readonly kind = signal<RoutineSchedule>(this.context.initial.schedule.startsWith('daily@') ? 'daily' : this.context.initial.schedule);
  protected readonly time = signal(this.context.initial.schedule.startsWith('daily@') ? this.context.initial.schedule.slice('daily@'.length) : '');
  protected readonly schedule = computed<RoutineSchedule>(() => (this.kind() === 'daily' && this.time() !== '' ? `daily@${this.time()}` : this.kind()));

  protected readonly taskProblem = computed(() => (this.task().trim() === '' ? null : taskError(this.task())));
  protected readonly canSave = computed(
    () => this.title().trim() !== '' && this.task().trim() !== '' && this.taskProblem() === null && [...this.task()].length <= MAX_ROUTINE_TASK,
  );

  protected scheduleValue(event: Event): RoutineSchedule {

    return inputValue(event) as RoutineSchedule;
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSave()) {
      this.ref.close({ title: this.title().trim(), task: this.task().trim(), schedule: this.schedule() });
    }
  }
}

/**
 * Vraagt de titel, de opdracht en het ritme van een routine.
 *
 * @param dialog de dialoogservice.
 * @param initial wat er al staat: de routine om aan te passen, of een lege.
 * @param adding of het een nieuwe routine is (dan staat er "Add routine" in de kop).
 * @param pushes of het de publiceerroutine is, die niet alleen voorstelt.
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askRoutine(dialog: Dialog, initial: RoutineChoice, adding = false, pushes = false): Promise<RoutineChoice | null> {

  return (await openDialog<RoutineChoice | null, RoutineContext>(dialog, RoutineDialog, {
    data: { initial, adding, pushes },
    role: 'dialog',
    ariaLabelledBy: 'routine-title',
    ariaDescribedBy: 'routine-message',
  })) ?? null;
}
