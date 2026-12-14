import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ScheduleStore } from '../../core/state/schedule-store';
import { inputChecked } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ChangedText, InputText } from '../../shared/ui/field-events';

/** De hoogste waarden die de backend toestaat; zoals `MaxScheduledAgentsLimit`, `MaxScheduleDailyCap` en `MaxNightStartsLimit` in Go. */
export const MAX_AGENTS = 8;
export const MAX_DAILY = 50;
export const MAX_NIGHT_STARTS = 10;

const HOURS = Array.from({ length: 24 }, (_unused, hour) => hour);

/**
 * De grenzen van de scheduler (docs/ONTWIKKELEN.md, 111): hoeveel geplande agents tegelijk draaien, hoeveel starts er per dag
 * zijn, en het nachtvenster met zijn plekken per nacht. De scheduler leest ze bij elke tik, dus een wijziging geldt meteen.
 */
@Component({
  selector: 'app-schedule-settings',
  imports: [ChangedText, InputText],
  template: `
    <div class="schedule">
      <label class="field">
        Agents at the same time
        <input class="field__input" type="number" min="1" [max]="maxAgentsLimit" [value]="agents()" (appInput)="agents.set(+$event)" />
      </label>
      <label class="field">
        Starts a day, all sources together
        <input class="field__input" type="number" min="1" [max]="maxDailyLimit" [value]="daily()" (appInput)="daily.set(+$event)" />
      </label>
      <label class="field">
        Night window starts at
        <select class="field__input" (appChange)="start.set(+$event)">
          @for (hour of hours; track hour) {
            <option [value]="hour" [selected]="hour === start()">{{ label(hour) }}</option>
          }
        </select>
      </label>
      <label class="field">
        Night window ends at
        <select class="field__input" (appChange)="end.set(+$event)">
          @for (hour of hours; track hour) {
            <option [value]="hour" [selected]="hour === end()">{{ label(hour) }}</option>
          }
        </select>
      </label>
      <label class="field">
        Tasks the night window starts per night
        <input class="field__input" type="number" min="1" [max]="maxNightLimit" [value]="perNight()" (appInput)="perNight.set(+$event)" />
      </label>
      <label class="schedule__toggle">
        <input type="checkbox" [checked]="publish()" (change)="onPublish($event)" />
        Let the publish routine run by itself
      </label>
      <p class="schedule__hint">
        Off by default. The publish routine pushes your main branch and tags to GitHub and Codeberg. With this on, it does that on its own schedule without asking you again.
      </p>
      @if (problem(); as text) {
        <p class="schedule__error" role="alert">{{ text }}</p>
      }
      <p class="schedule__hint">
        Routines, queued tasks with a time and the test round start by themselves while the app runs, also from the tray, and only up to these limits.
        The night window also holds the merge queue when it tests only at night. Pausing from the tray stops all of it.
        The test round uses the test command of the merge queue: with a command that runs on the home server (scripts/queue-remote.sh), pick a window in which that server is on.
      </p>
      <div>
        <button type="button" class="button" [disabled]="!changed() || problem() !== null" (click)="save()">Save</button>
      </div>
    </div>
  `,
  styles: `
    .schedule {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-width: 28rem;
    }

    .schedule__toggle {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .schedule__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .schedule__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ScheduleSettings {

  private readonly store = inject(ScheduleStore);
  private readonly dialog = inject(Dialog);

  protected readonly maxAgentsLimit = MAX_AGENTS;
  protected readonly maxDailyLimit = MAX_DAILY;
  protected readonly maxNightLimit = MAX_NIGHT_STARTS;
  protected readonly hours = HOURS;

  protected readonly agents = signal(2);
  protected readonly daily = signal(12);
  protected readonly start = signal(23);
  protected readonly end = signal(6);
  protected readonly perNight = signal(2);
  protected readonly publish = signal(false);

  /** Wat er nu bewaard is, om te zien of er iets veranderde. */
  protected readonly changed = computed(() => {
    const saved = this.store.limits();

    return saved === null || saved.maxAgents !== this.agents() || saved.dailyCap !== this.daily() || saved.window.start !== this.start()
      || saved.window.end !== this.end() || saved.nightStarts !== this.perNight() || saved.publishByItself !== this.publish();
  });

  /** Waarom de invoer niet kan, of `null`. */
  protected readonly problem = computed(() => {
    if (!inRange(this.agents(), MAX_AGENTS)) {
      return `Run 1 to ${MAX_AGENTS} agents at a time.`;
    }

    if (!inRange(this.daily(), MAX_DAILY)) {
      return `Allow 1 to ${MAX_DAILY} starts a day.`;
    }

    if (!inRange(this.perNight(), MAX_NIGHT_STARTS)) {
      return `Allow 1 to ${MAX_NIGHT_STARTS} starts a night.`;
    }

    return this.start() === this.end() ? 'The night window cannot start and end at the same hour.' : null;
  });

  constructor() {

    // De bewaarde waarden zijn het begin van het formulier, en komen terug na een geslaagde bewaarslag.
    effect(() => {
      const saved = this.store.limits();

      if (saved !== null) {
        untracked(() => {
          this.agents.set(saved.maxAgents);
          this.daily.set(saved.dailyCap);
          this.start.set(saved.window.start);
          this.end.set(saved.window.end);
          this.perNight.set(saved.nightStarts);
          this.publish.set(saved.publishByItself);
        });
      }
    });
    void this.store.loadLimits();
  }

  protected label(hour: number): string {

    return `${String(hour).padStart(2, '0')}:00`;
  }

  /** Aanzetten vraagt eerst een bevestiging: de routine pusht naar buiten zonder dat de gebruiker erbij is. */
  protected async onPublish(event: Event): Promise<void> {

    const on = inputChecked(event);

    if (on && !(await confirm(this.dialog, {
      title: 'Publish by itself',
      message: 'The publish routine pushes your main branch and tags to GitHub and Codeberg. With this on, the scheduler starts it on its own schedule, '
        + 'also while the window is hidden in the tray, and you are not asked again. It never forces a push and only touches main and tags.',
      confirm: 'Let it publish',
      danger: true,
    }))) {
      (event.target as HTMLInputElement).checked = false;

      return;
    }

    this.publish.set(on);
  }

  protected async save(): Promise<void> {

    await this.store.saveLimits({
      maxAgents: this.agents(),
      dailyCap: this.daily(),
      window: { start: this.start(), end: this.end() },
      nightStarts: this.perNight(),
      publishByItself: this.publish(),
    });
  }
}

function inRange(value: number, max: number): boolean {

  return Number.isInteger(value) && value >= 1 && value <= max;
}
