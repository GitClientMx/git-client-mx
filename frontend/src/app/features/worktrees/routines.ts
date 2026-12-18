import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';

import { RoutineStore } from '../../core/state/routine-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { RoutineInfo } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { publishBlocked, removedText, routineRhythm, routineStand, routineStatus, standText, whyNotRemove } from './routines-text';
import { TaskActions } from './task-actions';

/** De grenzen van het aantal open routine-branches (zoals `MaxRoutineOpen` in de backend). */
const LIMIT_MIN = 1;
const LIMIT_MAX = 20;

/**
 * De routines boven de lijst met worktrees (docs/ONTWIKKELEN.md, 80; canvas D28): opdrachten voor
 * achtergrond-agents die alleen een branch voorstellen (behalve de publiceerroutine, die pusht). Elke routine is een witte kaart met een tegel, zijn ritme
 * als label, de laatste run en zijn stand (idle, proposal waiting, running, paused) met een stip. Rechts een schakelaar
 * Active (uit is gepauzeerd) en één groep met Run now, Edit en de prullenbak (canvas D46, B); de prullenbak is uit zolang
 * zijn branch open staat. Een geschrapte ingebouwde
 * routine zet je onderaan terug. Heeft de app voor een ingebouwde routine een nieuwere standaardtekst, dan biedt de kaart
 * die aan: bekijken en bewaren in de routinedialoog, of de eigen tekst houden.
 *
 * Een routine heeft een ritme (alleen op verzoek, dagelijks, na een merge; de scheduler van de backend start hem dan, ook
 * terwijl het venster in de tray verborgen is; de RoutinePlanner toont dat). Wat hij oplevert komt in de merge-wachtrij, waar jij mergt of afwijst.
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
                  <span class="routine__stand" [class]="'routine__stand routine__stand--' + stand">
                    <span class="routine__dot" aria-hidden="true"></span>
                    <span class="routine__stand-text">{{ standName(stand) }}</span>
                  </span>
                  @if (routine.openBranch !== '') {
                    <span class="routine__branch selectable">{{ routine.openBranch }}</span>
                  }
                </span>
                @if (routine.paused) {
                  <span class="routine__reason selectable">Paused: {{ routine.pausedReason }}</span>
                } @else if (!routine.canRun && stand === 'idle') {
                  <span class="routine__reason selectable">Cannot run now: {{ routine.whyNot }}</span>
                }
                @if (routine.newDefault !== '') {
                  <span class="routine__update">
                    <span class="selectable">The app has a newer standard text for this routine. Yours stays until you save the new one.</span>
                    <button type="button" class="routines__restore" [disabled]="store.busy()" (click)="taskActions.reviewNewDefault(routine)">Review the new text</button>
                    <button type="button" class="routines__restore" [disabled]="store.busy()" (click)="taskActions.keepOwnTask(routine)">Keep mine</button>
                  </span>
                }
                @if (blocked(routine)) {
                  <span class="routine__warning">
                    <span class="selectable">It has a schedule, but it does not start by itself until you allow publishing by itself.</span>
                    <button type="button" class="routines__restore" [disabled]="store.busy()" (click)="taskActions.allowPublishByItself()">Allow it</button>
                  </span>
                }
              </div>
              <div class="routine__actions">
                <label class="routine__active" [title]="activeTitle(routine)">
                  <span class="routine__active-text">{{ routine.paused ? 'Paused' : 'Active' }}</span>
                  <span class="switch">
                    <input
                      type="checkbox"
                      role="switch"
                      class="switch__input"
                      [attr.aria-label]="'Active: ' + routine.title"
                      [checked]="!routine.paused"
                      [disabled]="store.busy()"
                      (change)="toggle(routine, $event)"
                    />
                    <span class="switch__track" aria-hidden="true"></span>
                  </span>
                </label>
                <span class="routine__divider" aria-hidden="true"></span>
                <span class="routine__group" role="group" [attr.aria-label]="'Actions for ' + routine.title">
                  @if (stand === 'proposal') {
                    <button type="button" class="routine__segment routine__segment--accent" (click)="review.emit()">Review in the queue</button>
                  } @else {
                    <button type="button" class="routine__segment" [disabled]="store.busy() || !routine.canRun" (click)="taskActions.runRoutine(routine)">
                      <app-icon name="send" [size]="13" />
                      Run now
                    </button>
                  }
                  <button
                    type="button"
                    class="routine__segment routine__segment--icon"
                    aria-label="Edit routine"
                    title="Edit"
                    [disabled]="store.busy()"
                    (click)="taskActions.editRoutine(routine)"
                  >
                    <app-icon name="rename" [size]="13" />
                  </button>
                  <span class="routine__remove" [attr.title]="whyNotRemove(routine) || 'Remove this routine'">
                    <button
                      type="button"
                      class="routine__segment routine__segment--icon routine__trash"
                      aria-label="Remove routine"
                      [disabled]="store.busy() || whyNotRemove(routine) !== ''"
                      (click)="taskActions.removeRoutine(routine)"
                    >
                      <app-icon name="trash" [size]="13" />
                    </button>
                  </span>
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

    .routine__warning {
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      color: var(--color-warning);
      font-size: var(--font-size-sm);
    }

    // Een nieuwere standaardtekst is een aanbod, geen probleem: opgebouwd als de waarschuwing, maar gedempt.
    .routine__update {
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .routine__status,
    .routine__reason {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    // De stand op de regel onder de naam, met een stip (canvas D46, B).
    .routine__stand {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);

      &--proposal {
        color: var(--color-accent);
        font-weight: 600;
      }

      &--running {
        color: var(--color-success);
      }
    }

    .routine__stand-text {
      display: inline-block;

      &::first-letter {
        text-transform: uppercase;
      }
    }

    .routine__dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--color-text-muted);
      opacity: 0.6;

      .routine__stand--running & {
        background: var(--color-success);
        box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-success) 20%, transparent);
        opacity: 1;
      }

      .routine__stand--proposal & {
        background: var(--color-accent);
        opacity: 1;
      }

      .routine__stand--paused & {
        background: var(--color-warning);
        opacity: 1;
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
      align-items: center;
      gap: var(--space-3);
    }

    // Of de routine op zijn ritme mag starten: een schakelaar in plaats van Pause en Resume.
    .routine__active {
      display: inline-flex;
      align-items: center;
      justify-content: flex-end;
      gap: var(--space-2);
      min-width: 92px;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      cursor: pointer;
    }

    .routine__divider {
      width: 1px;
      height: 20px;
      background: var(--color-border);
    }

    // Run now, Edit en de prullenbak als één omrande groep.
    .routine__group {
      display: inline-flex;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg);
    }

    .routine__segment {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 6px;
      min-width: 104px;
      height: 28px;
      padding: 0 10px;
      border: 0;
      background: none;
      color: var(--color-text);
      font: inherit;
      font-size: var(--font-size-sm);
      font-weight: 500;
      cursor: pointer;

      &:hover:not(:disabled) {
        background: var(--color-bg-sunken);
      }

      &:focus-visible {
        outline: 2px solid var(--color-accent);
        outline-offset: -2px;
      }

      &:disabled {
        cursor: default;
        opacity: 0.5;
      }

      &--icon {
        width: 32px;
        min-width: 32px;
        padding: 0;
        color: var(--color-text-muted);
      }

      &--accent {
        color: var(--color-accent);
        font-weight: 600;
      }
    }

    .routine__group > * + * {
      border-left: 1px solid var(--color-border);
    }

    .routine__remove {
      display: inline-flex;
    }

    // De prullenbak wordt pas rood als je hem aanwijst; hij vraagt nog steeds eerst.
    .routine__trash:hover:not(:disabled) {
      color: var(--color-danger);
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
  private readonly schedule = inject(ScheduleStore);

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

  /** Heeft de routine een ritme dat de scheduler niet uitvoert zolang de gebruiker dat niet toestond. */
  protected blocked(routine: RoutineInfo): boolean {

    return publishBlocked(routine, this.schedule.limits()?.publishByItself ?? null);
  }

  protected activeTitle(routine: RoutineInfo): string {

    return routine.paused ? 'Paused: it does not start on its rhythm. Switch it on to resume it.' : 'Active: it starts on its rhythm. Switch it off to pause it.';
  }

  /** De schakelaar Active: uit pauzeert de routine, aan hervat hem. */
  protected async toggle(routine: RoutineInfo, event: Event): Promise<void> {

    const input = event.target as HTMLInputElement;
    const changed = await (routine.paused ? this.store.resume(routine) : this.store.pause(routine));

    // Mislukt: de routine bleef zoals hij was, en `[checked]` verandert dan niet, dus de klik moet hier terug.
    if (!changed) {
      input.checked = !routine.paused;
    }
  }

  protected setLimit(limit: number): void {

    void this.store.setLimit(limit);
  }
}
