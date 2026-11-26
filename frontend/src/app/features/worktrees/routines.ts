import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { RoutineStore } from '../../core/state/routine-store';
import { describeError } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { routineStatus } from './routines-text';
import { WorktreeActions } from './worktree-actions';

/** Hoeveel open routine-branches de keuze toelaat. */
const LIMIT_CHOICES = [1, 2, 3, 4, 5, 6, 8, 10];

/**
 * De routines boven de lijst met worktrees (docs/nice/agents-slimmer.md, 80): opdrachten voor
 * achtergrond-agents die alleen een branch voorstellen. Per routine Run now, aanpassen en pauzeren.
 * Een routine heeft een ritme (alleen op verzoek, dagelijks, na een merge; de RoutinePlanner start hem dan, terwijl de app
 * open staat). Wat hij oplevert komt in de merge-wachtrij, waar jij mergt of afwijst. Eigen routines voeg je toe en schrap je hier.
 */
@Component({
  selector: 'app-routines',
  imports: [ErrorBanner, Icon],
  template: `
    @if (store.list(); as list) {
      <section class="routines" aria-label="Routines">
        <h2 class="routines__title">
          Routines
          <span class="routines__hint">{{ list.open }} of {{ list.maxOpen }} open routine branches; nothing is merged without you</span>
          <label class="routines__limit">
            Open branches at most
            <select class="field__input" [disabled]="store.busy()" (change)="setLimit($event)">
              @for (n of limitChoices(list.maxOpen); track n) {
                <option [value]="n" [selected]="n === list.maxOpen">{{ n }}</option>
              }
            </select>
          </label>
          <button type="button" class="button button--small" [disabled]="store.busy()" (click)="actions.addRoutine()">Add routine…</button>
        </h2>

        @if (store.error(); as error) {
          <app-error-banner [message]="describe(error)" [detail]="error.detail" (dismissed)="store.dismissError()" />
        }

        <ul class="routines__items">
          @for (routine of list.routines; track routine.id) {
            <li class="routine" [class.routine--paused]="routine.paused">
              <div class="routine__text">
                <span class="routine__title selectable">{{ routine.title }}</span>
                <span class="routine__status">{{ status(routine) }}</span>
                @if (routine.paused) {
                  <span class="routine__reason selectable">Paused: {{ routine.pausedReason }}</span>
                } @else if (!routine.canRun) {
                  <span class="routine__reason selectable">Cannot run now: {{ routine.whyNot }}</span>
                }
              </div>
              <div class="routine__actions">
                <button type="button" class="button button--small" [disabled]="store.busy() || !routine.canRun" (click)="actions.runRoutine(routine)">
                  <app-icon name="send" [size]="14" />
                  Run now
                </button>
                <button type="button" class="button button--small" [disabled]="store.busy()" (click)="actions.editRoutine(routine)">Edit…</button>
                @if (routine.paused) {
                  <button type="button" class="button button--small" [disabled]="store.busy()" (click)="store.resume(routine)">Resume</button>
                } @else {
                  <button type="button" class="button button--small" [disabled]="store.busy()" (click)="store.pause(routine)">Pause</button>
                }
                @if (!routine.builtin) {
                  <button type="button" class="button button--small" [disabled]="store.busy()" (click)="actions.removeRoutine(routine)">Remove</button>
                }
              </div>
            </li>
          }
        </ul>
      </section>
    }
  `,
  styles: `
    .routines {
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
    }

    .routines__title {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      margin: 0 0 var(--space-2);
      font-size: var(--font-size-md);
    }

    .routines__hint {
      flex: 1;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: normal;
    }

    .routines__limit {
      display: flex;
      align-items: center;
      gap: var(--space-1);
      font-size: var(--font-size-sm);
      font-weight: normal;
    }

    .routines__items {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .routine {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;

      &--paused {
        opacity: 0.8;
      }
    }

    .routine__text {
      display: flex;
      flex: 1;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      min-width: 0;
    }

    .routine__title {
      font-weight: 600;
    }

    .routine__status,
    .routine__reason {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .routine__reason {
      flex-basis: 100%;
    }

    .routine__actions {
      display: flex;
      gap: var(--space-1);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Routines {

  protected readonly store = inject(RoutineStore);
  protected readonly actions = inject(WorktreeActions);

  protected readonly describe = describeError;
  protected readonly status = routineStatus;

  /** De keuzes voor de grens, met de huidige waarde erbij als die er niet in staat. */
  protected limitChoices(current: number): number[] {

    return LIMIT_CHOICES.includes(current) ? LIMIT_CHOICES : [...LIMIT_CHOICES, current].sort((a, b) => a - b);
  }

  protected setLimit(event: Event): void {

    void this.store.setLimit(Number((event.target as HTMLSelectElement).value));
  }
}
