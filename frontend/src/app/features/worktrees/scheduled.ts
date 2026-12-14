import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { TaskActions } from './task-actions';
import { momentText, recordsOf, resultText, resultTone, sourceText } from './scheduled-text';

/**
 * Het overzicht van de scheduler (docs/ONTWIKKELEN.md, 111): wat er nu loopt, wat het eerst weer start en wat er sinds het
 * opstarten van de app gebeurde in deze repository. De scheduler zelf zit in de backend; dit bord laat alleen zien.
 */
@Component({
  selector: 'app-scheduled',
  template: `
    <section class="scheduled" aria-label="Scheduled">
      <h2 class="scheduled__title">Scheduled</h2>

      @if (schedule.value(); as overview) {
        <p class="scheduled__status" [class.scheduled__status--paused]="overview.paused">{{ status() }}</p>
        <p class="scheduled__next">{{ next() }}</p>
        @if (overview.blocked.length > 0) {
          <p class="scheduled__blocked" role="alert">
            <span class="selectable">{{ overview.blocked.join(', ') }} has a schedule, but does not start by itself until you allow publishing by itself.</span>
            <button type="button" class="scheduled__allow" (click)="taskActions.allowPublishByItself()">Allow it</button>
          </p>
        }

        @if (records().length > 0) {
          <ol class="scheduled__items">
            @for (record of records(); track record.at.getTime() + record.id) {
              <li class="run">
                <span class="run__result" [class]="'run__result run__result--' + tone(record.result)">{{ result(record.result) }}</span>
                <span class="run__title selectable">{{ record.title }}</span>
                <span class="run__meta">{{ source(record.source) }} · {{ when(record.at) }}</span>
                @if (record.detail) {
                  <span class="run__detail selectable">{{ record.detail }}</span>
                }
              </li>
            }
          </ol>
        } @else {
          <p class="scheduled__empty">Nothing ran on a schedule in this repository since the app started.</p>
        }
      }
    </section>
  `,
  styles: `
    .scheduled {
      padding: var(--space-3);
    }

    .scheduled__title {
      margin: 0 0 var(--space-2);
      font-size: var(--font-size-md);
    }

    .scheduled__status,
    .scheduled__next,
    .scheduled__empty {
      margin: 0 0 var(--space-1);
      color: var(--color-text-muted);
    }

    .scheduled__blocked {
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      margin: 0 0 var(--space-1);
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

    .scheduled__status--paused {
      color: var(--color-warning);
    }

    .scheduled__items {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: var(--space-3) 0 0;
      padding: 0;
      list-style: none;
    }

    .run {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: 0 var(--space-2);
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;
    }

    .run__result {
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .run__result--success {
      color: var(--color-success);
    }

    .run__result--danger {
      color: var(--color-danger);
    }

    .run__title {
      font-weight: 600;
    }

    .run__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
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
  protected readonly taskActions = inject(TaskActions);
  private readonly repositories = inject(RepositoryStore);

  protected readonly result = resultText;
  protected readonly tone = resultTone;
  protected readonly source = sourceText;

  /** De uitkomsten van deze repository. */
  protected readonly records = computed(() => recordsOf(this.schedule.value()?.history ?? [], this.repositories.repository()?.root));

  /** Wat de scheduler nu doet, in een zin. */
  protected readonly status = computed(() => {
    const overview = this.schedule.value();

    if (overview === null) {
      return '';
    }

    if (!overview.enabled) {
      return 'The scheduler only runs in the desktop app.';
    }

    if (overview.paused) {
      return 'Paused from the tray: nothing starts by itself until you resume.';
    }

    return `${overview.running} of ${overview.max} scheduled agents running.`;
  });

  /** Wat het eerst weer start. */
  protected readonly next = computed(() => {
    const overview = this.schedule.value();
    const at = overview === null ? null : momentText(overview.nextAt, new Date());

    return at === null ? 'Nothing is scheduled: give a routine a schedule, a queued task a time, or turn on the test round.' : `Next: ${overview?.nextTitle}, ${at}.`;
  });

  protected when(moment: Date): string {

    return momentText(moment, new Date()) ?? '';
  }
}
