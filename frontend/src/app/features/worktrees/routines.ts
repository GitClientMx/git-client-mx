import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';

import { RoutineStore } from '../../core/state/routine-store';
import { describeError } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { removedText, routineRhythm, routineStand, routineStatus, standText, whyNotRemove } from './routines-text';
import { TaskActions } from './task-actions';

/** De grenzen van het aantal open routine-branches (zoals `MaxRoutineOpen` in de backend). */
const LIMIT_MIN = 1;
const LIMIT_MAX = 20;

/**
 * De routines boven de lijst met worktrees (docs/ONTWIKKELEN.md, 80; canvas D28): opdrachten voor
 * achtergrond-agents die alleen een branch voorstellen (behalve de publiceerroutine, die pusht). Elke routine is een witte kaart met een tegel, zijn ritme
 * als label, de laatste run en rechts zijn stand (idle, proposal waiting, running, paused). Run now, Edit, Pause en de
 * rode prullenbak staan op de kaart; de prullenbak is uit zolang zijn branch open staat. Een geschrapte ingebouwde
 * routine zet je onderaan terug.
 *
 * Een routine heeft een ritme (alleen op verzoek, dagelijks, na een merge; de RoutinePlanner start hem dan, terwijl de app
 * open staat). Wat hij oplevert komt in de merge-wachtrij, waar jij mergt of afwijst.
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
          <span class="routines__limit" role="group" aria-label="Open branches at most">
            Open branches at most
            <button type="button" class="routines__step" aria-label="One fewer" [disabled]="store.busy() || list.maxOpen <= limitMin" (click)="setLimit(list.maxOpen - 1)">−</button>
            <span class="routines__count">{{ list.maxOpen }}</span>
            <button type="button" class="routines__step" aria-label="One more" [disabled]="store.busy() || list.maxOpen >= limitMax" (click)="setLimit(list.maxOpen + 1)">+</button>
          </span>
          <button type="button" class="button button--primary button--small" [disabled]="store.busy()" (click)="taskActions.addRoutine()">+ Add routine</button>
        </h2>

        @if (store.error(); as error) {
          <app-error-banner [message]="describe(error)" [detail]="error.detail" (dismissed)="store.dismissError()" />
        }

        <ul class="routines__items">
          @for (routine of list.routines; track routine.id) {
            @let stand = standOf(routine);
            <li class="routine" [class.routine--paused]="routine.paused">
              <span class="routine__tile" aria-hidden="true"><app-icon name="sparkles" [size]="16" /></span>
              <div class="routine__text">
                <span class="routine__title selectable">{{ routine.title }}</span>
                <span class="routine__labels">
                  <span class="routine__rhythm">{{ rhythm(routine) }}</span>
                  <span class="routine__status">{{ status(routine) }}</span>
                </span>
                @if (routine.paused) {
                  <span class="routine__reason selectable">Paused: {{ routine.pausedReason }}</span>
                } @else if (!routine.canRun && stand === 'idle') {
                  <span class="routine__reason selectable">Cannot run now: {{ routine.whyNot }}</span>
                }
              </div>
              <div class="routine__stand" [class]="'routine__stand routine__stand--' + stand">
                <span class="routine__stand-text">{{ standName(stand) }}</span>
                @if (routine.openBranch !== '') {
                  <span class="routine__branch selectable">{{ routine.openBranch }}</span>
                }
              </div>
              <div class="routine__actions">
                @if (stand === 'proposal') {
                  <button type="button" class="button button--primary button--small" (click)="review.emit()">Review in the queue</button>
                } @else {
                  <button type="button" class="button button--small" [disabled]="store.busy() || !routine.canRun" (click)="taskActions.runRoutine(routine)">
                    <app-icon name="send" [size]="14" />
                    Run now
                  </button>
                }
                <button type="button" class="button button--small" [disabled]="store.busy()" (click)="taskActions.editRoutine(routine)">
                  <app-icon name="rename" [size]="14" />
                  Edit
                </button>
                @if (routine.paused) {
                  <button type="button" class="button button--small" [disabled]="store.busy()" (click)="store.resume(routine)">
                    <app-icon name="play" [size]="14" />
                    Resume
                  </button>
                } @else {
                  <button type="button" class="button button--small" [disabled]="store.busy()" (click)="store.pause(routine)">
                    <app-icon name="pause" [size]="14" />
                    Pause
                  </button>
                }
                <span class="routine__remove" [attr.title]="whyNotRemove(routine) || null">
                  <button
                    type="button"
                    class="button button--small routine__trash"
                    aria-label="Remove routine"
                    [disabled]="store.busy() || whyNotRemove(routine) !== ''"
                    (click)="taskActions.removeRoutine(routine)"
                  >
                    <app-icon name="trash" [size]="14" />
                  </button>
                </span>
              </div>
            </li>
          }
        </ul>

        @if (list.removed.length > 0) {
          <p class="routines__removed">
            <span>{{ removedText(list.removed.length) }}</span>
            @for (removed of list.removed; track removed.id) {
              <span aria-hidden="true">·</span>
              <button type="button" class="routines__restore" [disabled]="store.busy()" (click)="store.restore(removed)">
                {{ list.removed.length === 1 ? 'Add it back' : 'Add back "' + removed.title + '"' }}
              </button>
            }
          </p>
        }
      </section>
    }
  `,
  styles: `
    .routines {
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg-subtle);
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

    .routines__step {
      width: 22px;
      height: 22px;
      padding: 0;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg);
      color: inherit;
      cursor: pointer;

      &:disabled {
        cursor: default;
        opacity: 0.5;
      }
    }

    .routines__count {
      min-width: 1.5em;
      font-weight: 600;
      text-align: center;
    }

    .routines__items {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .routine {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: 10px;
      background: var(--color-bg);
    }

    .routine__tile {
      display: flex;
      flex: none;
      align-items: center;
      justify-content: center;
      width: 32px;
      height: 32px;
      border-radius: 8px;
      background: color-mix(in srgb, var(--color-accent) 14%, transparent);
    }

    .routine__text {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
    }

    .routine__title {
      font-weight: 600;
    }

    // Gepauzeerd: alleen de naam vervaagt, de knoppen blijven te raken.
    .routine--paused .routine__title,
    .routine--paused .routine__tile {
      opacity: 0.55;
    }

    .routine__labels {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0 var(--space-2);
    }

    .routine__rhythm {
      padding: 0 6px;
      border-radius: 5px;
      background: color-mix(in srgb, var(--color-accent) 12%, transparent);
      color: var(--color-accent);
      font-size: 11px;
      font-weight: 500;
    }

    .routine__status,
    .routine__reason {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .routine__stand {
      display: flex;
      flex: none;
      flex-direction: column;
      align-items: flex-end;
      min-width: 120px;
      font-size: var(--font-size-sm);

      &--proposal .routine__stand-text {
        color: var(--color-accent);
        font-weight: 600;
      }

      &--running .routine__stand-text {
        color: var(--color-success);
      }

      &--idle .routine__stand-text,
      &--paused .routine__stand-text {
        color: var(--color-text-muted);
      }
    }

    .routine__branch {
      max-width: 220px;
      overflow: hidden;
      color: var(--color-text-muted);
      font-family: var(--font-mono, monospace);
      font-size: 11px;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .routine__actions {
      display: flex;
      flex: none;
      gap: var(--space-1);
    }

    .routine__remove {
      display: inline-flex;
    }

    .routines__removed {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      margin: var(--space-2) 0 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .routines__restore {
      padding: 0;
      border: 0;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font: inherit;

      &:hover:not(:disabled) {
        text-decoration: underline;
      }

      &:disabled {
        cursor: default;
        opacity: 0.6;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Routines {

  protected readonly store = inject(RoutineStore);
  protected readonly taskActions = inject(TaskActions);

  /** De gebruiker wil het voorstel van een routine in de merge-wachtrij bekijken. */
  readonly review = output<void>();

  protected readonly describe = describeError;
  protected readonly status = routineStatus;
  protected readonly rhythm = routineRhythm;
  protected readonly standOf = routineStand;
  protected readonly standName = standText;
  protected readonly whyNotRemove = whyNotRemove;
  protected readonly removedText = removedText;
  protected readonly limitMin = LIMIT_MIN;
  protected readonly limitMax = LIMIT_MAX;

  protected setLimit(limit: number): void {

    void this.store.setLimit(limit);
  }
}
