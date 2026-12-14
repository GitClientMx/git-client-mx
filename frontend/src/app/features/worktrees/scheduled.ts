import { ChangeDetectionStrategy, Component, computed, inject, output } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { RoutineStore } from '../../core/state/routine-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { RoutineInfo, ScheduleForecast } from '../../core/wails/backend';
import { Icon, IconName } from '../../shared/ui/icon';
import { TaskActions } from './task-actions';
import { clockText, dayText, groupRuns, momentText, recordsOf, RunStatus, runStatus, sourceIcon, untilText } from './scheduled-text';

/** Een run op een regel: het uur, en wat ervan werd als tooltip en kleur. */
interface RunView {
  clock: string;
  status: RunStatus;
  label: string;
}

/** Eén item op één dag. */
interface GroupView {
  key: string;
  icon: IconName;
  title: string;
  runs: RunView[];
  /** Wat er van de nieuwste run van die dag werd. */
  status: RunStatus;
  /** Waarom de nieuwste run mislukte; leeg als hij niet mislukte. */
  detail: string;
}

/** Eén dag in de geschiedenis. */
interface DayView {
  key: string;
  label: string;
  groups: GroupView[];
}

/**
 * Het overzicht van de scheduler (docs/ONTWIKKELEN.md, 111): wat er nu loopt, wat er straks start en wat er in deze
 * repository gebeurde. De geschiedenis staat per dag en per item: wat vier keer draaide, staat er één keer met vier tijden,
 * en de kleur zegt hoe het afliep. De scheduler zelf zit in de backend; dit bord laat alleen zien.
 */
@Component({
  selector: 'app-scheduled',
  imports: [Icon],
  template: `
    <section class="scheduled" aria-label="Scheduled">
      <header class="scheduled__head">
        <h2 class="scheduled__title">Scheduled</h2>
        @if (schedule.value(); as overview) {
          <span class="scheduled__state" [class.scheduled__state--paused]="overview.paused || !overview.enabled" [attr.title]="stateHint()">{{ state() }}</span>
        }
      </header>

      @if (schedule.value(); as overview) {
        @if (overview.blocked.length > 0) {
          <p class="scheduled__blocked" role="alert">
            <span class="selectable">{{ overview.blocked.join(', ') }} has a schedule, but does not start by itself until you allow publishing by itself.</span>
            <button type="button" class="scheduled__allow" (click)="taskActions.allowPublishByItself()">Allow it</button>
          </p>
        }

        <div class="next" aria-label="Up next">
          @if (schedule.upcoming()[0]; as first) {
            <app-icon class="next__icon" name="play" [size]="16" />
            <div class="next__what">
              <p class="next__when">
                <span class="next__moment">{{ capitalized(when(first.at)) }}</span>
                <span class="next__until">&nbsp;· {{ until(first.at) }}</span>
              </p>
              <p class="next__title"><app-icon [name]="icon(first.source)" [size]="13" /> <span class="selectable">{{ first.title }}</span></p>
            </div>
            @if (routineOf(first); as routine) {
              <span class="next__actions">
                <button
                  type="button"
                  class="button button--small"
                  [disabled]="routines.busy() || !routine.canRun"
                  [attr.title]="routine.whyNot || null"
                  (click)="taskActions.runRoutine(routine)"
                >
                  Run now
                </button>
                <button type="button" class="button button--small" [disabled]="routines.busy()" (click)="taskActions.editRoutine(routine)">Edit schedule</button>
              </span>
            } @else if (first.source === 'tasks') {
              <button type="button" class="button button--small" (click)="open.emit('tasks')">Open task queue</button>
            }
          } @else {
            <p class="next__none">Nothing is scheduled: give a routine a schedule, a queued task a time, or turn on the test round.</p>
          }
        </div>

        @if (later().length > 0) {
          <p class="scheduled__later">
            Then:
            @for (forecast of later(); track forecast.source + forecast.id; let last = $last) {
              <span class="selectable">{{ forecast.title }}</span>, {{ when(forecast.at) }}{{ last ? '' : ' · ' }}
            }
          </p>
        }

        @for (day of days(); track day.key) {
          <h3 class="day">{{ day.label }}</h3>
          <ul class="runs">
            @for (group of day.groups; track group.key) {
              <li class="run">
                <app-icon class="run__icon" [name]="group.icon" [size]="13" />
                <span class="run__title selectable">{{ group.title }}</span>
                @if (group.runs.length > 1) {
                  <span class="run__count">{{ group.runs.length }} runs</span>
                }
                <span class="run__times">
                  @for (run of group.runs; track $index) {
                    <span [class]="'run__time run__time--' + run.status.tone" [attr.title]="run.label" [attr.aria-label]="run.label">{{ run.clock }}</span>
                  }
                </span>
                <span [class]="'run__status run__status--' + group.status.tone">{{ group.status.text }}</span>
                @if (group.detail) {
                  <span class="run__detail selectable">{{ group.detail }}</span>
                }
              </li>
            }
          </ul>
        } @empty {
          <p class="scheduled__empty">Nothing has run on a schedule in this repository yet.</p>
        }
      }
    </section>
  `,
  styles: `
    .scheduled {
      padding: var(--space-3);
    }

    .scheduled__head {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: var(--space-2);
      margin: 0 0 var(--space-2);
    }

    .scheduled__title {
      margin: 0;
      font-size: var(--font-size-md);
    }

    .scheduled__state,
    .scheduled__later,
    .scheduled__empty {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .scheduled__state--paused {
      color: var(--color-warning);
    }

    .scheduled__later,
    .scheduled__empty {
      margin: var(--space-1) 0 0;
    }

    .scheduled__blocked {
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      margin: 0 0 var(--space-2);
      color: var(--color-warning);
    }

    .scheduled__allow {
      padding: 0;
      border: 0;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font: inherit;

      &:hover {
        text-decoration: underline;
      }
    }

    .next {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;
      background: var(--color-bg);
    }

    .next__icon {
      flex: none;
      color: var(--color-text-muted);
    }

    .next__what {
      flex: 1;
      min-width: 0;
    }

    .next__when,
    .next__title,
    .next__none {
      margin: 0;
    }

    .next__moment {
      font-weight: 600;
    }

    .next__until,
    .next__title,
    .next__none {
      color: var(--color-text-muted);
    }

    .next__title {
      display: flex;
      align-items: center;
      gap: var(--space-1);
      font-size: var(--font-size-sm);
    }

    .next__actions {
      display: flex;
      flex: none;
      gap: var(--space-1);
    }

    .day {
      margin: var(--space-3) 0 var(--space-1);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: normal;
    }

    .runs {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .run {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1) var(--space-2);
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;
    }

    .run__icon {
      flex: none;
      color: var(--color-text-muted);
    }

    .run__title {
      flex: 1;
      min-width: 0;
      font-weight: 600;
    }

    .run__count {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .run__times {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-1);
    }

    .run__time {
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: 4px;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-variant-numeric: tabular-nums;
    }

    .run__time--success {
      border-color: var(--color-success);
    }

    .run__time--warning {
      border-color: var(--color-warning);
    }

    .run__time--danger {
      border-color: var(--color-danger);
      color: var(--color-danger);
    }

    .run__status {
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .run__status--success {
      color: var(--color-success);
    }

    .run__status--warning {
      color: var(--color-warning);
    }

    .run__status--danger {
      color: var(--color-danger);
    }

    .run__status--muted {
      color: var(--color-text-muted);
    }

    .run__detail {
      flex-basis: 100%;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Scheduled {

  protected readonly schedule = inject(ScheduleStore);
  protected readonly routines = inject(RoutineStore);
  protected readonly taskActions = inject(TaskActions);
  private readonly repositories = inject(RepositoryStore);

  /** Vraagt de pagina een ander bord te tonen, zoals de taakrij bij een geplande taak. */
  readonly open = output<'tasks'>();

  protected readonly icon = sourceIcon;

  private readonly root = computed(() => this.repositories.repository()?.root);

  /** Wat na de eerstvolgende komt, hoogstens twee: genoeg om te zien wat er vannacht gebeurt. */
  protected readonly later = computed(() => this.schedule.upcoming().slice(1, 3));

  /** Wat de scheduler nu doet, kort, rechts naast de titel. */
  protected readonly state = computed(() => {
    const overview = this.schedule.value();

    if (overview === null) {
      return '';
    }

    if (!overview.enabled) {
      return 'Only in the desktop app';
    }

    if (overview.paused) {
      return 'Paused from the tray';
    }

    return `${overview.running === 0 ? 'Idle' : `${overview.running} running`} · up to ${overview.max} at once`;
  });

  /** De uitleg bij de stand, als tooltip. */
  protected readonly stateHint = computed(() => {
    const overview = this.schedule.value();

    if (overview?.paused) {
      return 'Nothing starts by itself until you resume from the tray.';
    }

    return overview?.enabled === false ? 'The scheduler only runs in the desktop app.' : 'How many scheduled agents run now, and how many may run at the same time.';
  });

  /** De geschiedenis van deze repository per dag en per item. */
  protected readonly days = computed((): DayView[] => {
    const now = new Date();
    const routines = this.routines.list()?.routines ?? [];
    const routineOf = (source: string, id: string) => (source === 'routines' ? routines.find((routine) => routine.id === id) : undefined);

    return groupRuns(recordsOf(this.schedule.value()?.history ?? [], this.root())).map((day) => ({
      key: day.key,
      label: dayText(day.at, now),
      groups: day.groups.map((group) => {
        const routine = routineOf(group.source, group.id);
        const runs = group.runs.map((record) => {
          const status = runStatus(record, routine);
          const clock = clockText(record.at);

          return { clock, status, label: record.detail ? `${clock}: ${status.text}. ${record.detail}` : `${clock}: ${status.text}` };
        });

        return { key: group.key, icon: sourceIcon(group.source), title: group.title, runs, status: runs[runs.length - 1].status, detail: group.latest.detail };
      }),
    }));
  });

  /** De routine achter een geplande run, voor Run now en Edit schedule; `undefined` voor een taak of de testronde. */
  protected routineOf(forecast: ScheduleForecast): RoutineInfo | undefined {

    return forecast.source === 'routines' ? this.routines.list()?.routines.find((routine) => routine.id === forecast.id) : undefined;
  }

  protected when(moment: Date): string {

    return momentText(moment, new Date()) ?? '';
  }

  protected until(moment: Date): string {

    return untilText(moment, new Date());
  }

  /** De tekst met een hoofdletter, voor "Tomorrow 14:25" bovenaan een regel. */
  protected capitalized(text: string): string {

    return text.charAt(0).toUpperCase() + text.slice(1);
  }
}
