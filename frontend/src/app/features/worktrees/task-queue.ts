import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { TaskQueueStore } from '../../core/state/task-queue-store';
import { QueuedTask } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { TaskActions } from './task-actions';

/** Hoeveel regels van een opdracht een kaart toont. */
const PREVIEW_LINES = 2;

/**
 * De taakrij boven de lijst met worktrees (ROADMAP 43): opdrachten die klaarstaan voor agents, de
 * eerstvolgende bovenaan. Per taak Start (maakt de worktrees en begint Claude Code), aanpassen,
 * verschuiven en schrappen. Boven de rij staat Start next voor de bovenste taak. Alleen zichtbaar als
 * er iets in de rij staat; een nieuwe taak zet de knop Queue task… in de werkbalk.
 */
@Component({
  selector: 'app-task-queue',
  imports: [ErrorBanner, Icon],
  template: `
    @if (store.tasks().length > 0 || store.error()) {
      <section class="tasks" aria-label="Task queue">
        <h2 class="tasks__title">
          Task queue
          <span class="tasks__hint">{{ plural(store.tasks().length, 'task') }} waiting; {{ hint() }}</span>
          @if (store.tasks()[0]; as next) {
            <button type="button" class="button button--small" [disabled]="store.busy()" (click)="taskActions.startQueued(next)">
              <app-icon name="send" [size]="14" />
              Start next
            </button>
          }
        </h2>

        @if (store.error(); as error) {
          <app-error-banner [message]="describe(error)" [detail]="error.detail" (dismissed)="store.dismissError()" />
        }

        <ol class="tasks__items">
          @for (task of store.tasks(); track task.id; let first = $first; let last = $last) {
            <li class="task">
              <div class="task__text">
                <span class="task__title selectable">{{ task.title }}</span>
                @if (task.attempts > 1) {
                  <span class="task__meta">{{ plural(task.attempts, 'attempt') }}</span>
                }
                @if (when(task); as text) {
                  <span class="task__meta">{{ text }}</span>
                }
                @if (task.error) {
                  <span class="task__meta task__error" role="alert">Could not start: {{ task.error }}</span>
                }
                <span class="task__preview selectable">{{ preview(task) }}</span>
              </div>
              <div class="task__actions">
                <button type="button" class="button button--small" [disabled]="store.busy()" (click)="taskActions.startQueued(task)">Start</button>
                <button type="button" class="button button--small" [disabled]="store.busy()" (click)="taskActions.editTask(task)">Edit…</button>
                <button type="button" class="button button--small" [disabled]="store.busy() || first" aria-label="Move up" (click)="store.move(task, -1)">↑</button>
                <button type="button" class="button button--small" [disabled]="store.busy() || last" aria-label="Move down" (click)="store.move(task, 1)">↓</button>
                <button type="button" class="button button--small" [disabled]="store.busy()" (click)="store.remove(task)">Remove</button>
              </div>
            </li>
          }
        </ol>
      </section>
    }
  `,
  styles: `
    .tasks {
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
    }

    .tasks__title {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      margin: 0 0 var(--space-2);
      font-size: var(--font-size-md);
    }

    .tasks__hint {
      flex: 1;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: normal;
    }

    .tasks__items {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .task {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;
    }

    .task__text {
      display: flex;
      flex: 1;
      flex-wrap: wrap;
      gap: 0 var(--space-2);
      min-width: 0;
    }

    .task__title {
      font-weight: 600;
    }

    .task__meta {
      color: var(--color-text-muted);
    }

    .task__error {
      color: var(--color-danger);
    }

    .task__preview {
      flex-basis: 100%;
      overflow: hidden;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .task__actions {
      display: flex;
      gap: var(--space-1);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TaskQueue {

  protected readonly store = inject(TaskQueueStore);
  protected readonly taskActions = inject(TaskActions);

  protected readonly plural = plural;
  protected readonly describe = describeError;

  /** Wat er vanzelf start: niets, tenzij een taak een tijdstip heeft. */
  protected hint(): string {

    return this.store.tasks().some((task) => task.startAt !== '' && task.error === '')
      ? 'a task with a time starts by itself while the app runs; the others wait until you press Start'
      : 'nothing starts until you press Start';
  }

  /** Wanneer de scheduler de taak start, voor in de rij; leeg als hij alleen op verzoek start. */
  protected when(task: QueuedTask): string {

    if (task.startAt === 'window') {
      return 'starts in the night window';
    }

    return task.startAt.startsWith('at:') ? `starts ${task.startAt.slice('at:'.length).replace('T', ' ')}` : '';
  }

  /** De eerste regels van de opdracht, op één regel. */
  protected preview(task: QueuedTask): string {

    return task.task.split('\n').filter((line) => line.trim() !== '').slice(0, PREVIEW_LINES).join(' · ');
  }
}
