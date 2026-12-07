import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { UndoStore, describeBlocked, describeRedo, describeUndo } from '../../core/state/undo-store';
import { UndoItem } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';

/** Een actie op de tijdlijn: al ongedaan gemaakt (`undone`) of niet. */
interface Step {
  item: UndoItem;
  undone: boolean;
}

/**
 * De acties die de app kan terugdraaien of opnieuw doen, op volgorde, de nieuwste boven: wat ongedaan gemaakt is staat
 * boven de streep "Now", wat gedaan is eronder.
 */
@Component({
  selector: 'app-timeline-dialog',
  imports: [DatePipe, NgTemplateOutlet],
  template: `
    <div class="dialog timeline">
      <h2 id="timeline-title" class="dialog__title">Action timeline</h2>
      <p class="dialog__hint">The newest action is at the top. Actions above Now were undone; the ones below can be undone.</p>
      <ol class="timeline__list">
        @for (step of undone(); track step.item.id) {
          <ng-container *ngTemplateOutlet="row; context: { $implicit: step }" />
        }
        <li class="timeline__now">Now</li>
        @for (step of done(); track step.item.id) {
          <ng-container *ngTemplateOutlet="row; context: { $implicit: step }" />
        } @empty {
          <li class="dialog__hint">Nothing to undo yet.</li>
        }
      </ol>
      <ng-template #row let-step>
        <li class="timeline__step" [class.timeline__step--undone]="step.undone">
          <span class="timeline__text">
            <span>{{ step.item.title }}</span>
            <span class="dialog__hint">{{ step.item.at | date: 'd MMM, HH:mm' }} · {{ explain(step) }}</span>
          </span>
          <button type="button" class="button" [disabled]="step.item.blocked !== '' || undo.busy()" (click)="act(step)">
            {{ step.undone ? 'Redo' : 'Undo' }}
          </button>
        </li>
      </ng-template>
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .timeline__list {
      max-height: 50vh;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .timeline__step {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-1) 0 var(--space-1) var(--space-3);
      border-left: 2px solid var(--color-accent);

      &--undone {
        border-left: 2px dashed var(--color-border);
        color: var(--color-text-muted);
      }
    }

    .timeline__text {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-width: 0;
    }

    .timeline__now {
      padding: var(--space-1) 0;
      border-bottom: 1px solid var(--color-accent);
      color: var(--color-accent);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TimelineDialog {

  protected readonly undo = inject(UndoStore);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  /** De store geeft de laatst ongedaan gemaakte eerst; op de tijdlijn is dat de oudste van de ongedane. */
  protected readonly undone = computed<Step[]>(() => this.undo.redoItems().map((item) => ({ item, undone: true })).reverse());
  protected readonly done = computed<Step[]>(() => this.undo.items().map((item) => ({ item, undone: false })));

  protected explain(step: Step): string {

    if (step.item.blocked !== '') {
      return describeBlocked(step.item.blocked);
    }

    return step.undone ? describeRedo(step.item) : describeUndo(step.item);
  }

  protected act(step: Step): void {

    void (step.undone ? this.undo.redo(step.item) : this.undo.undo(step.item));
  }
}

/** Opent de tijdlijn. */
export async function openTimeline(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, TimelineDialog, { ariaLabelledBy: 'timeline-title' });
}
