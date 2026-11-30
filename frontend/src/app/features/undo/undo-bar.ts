import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { UndoStore, describeUndo } from '../../core/state/undo-store';
import { Icon } from '../../shared/ui/icon';

/**
 * De balk onder de top bar na een actie die terug kan: wat er gebeurde, met Ongedaan maken. Wat het
 * terugdraaien deed, of waarom het niet meer kon, komt als toast.
 */
@Component({
  selector: 'app-undo-bar',
  imports: [Icon],
  template: `
    @if (undo.offer(); as offer) {
      <div class="undo" role="status">
        <p class="undo__text">{{ offer.title }}.</p>
        <div class="button-row">
          <button type="button" class="button button--small" [disabled]="undo.busy()" [title]="effect(offer)" (click)="undo.undo(offer)">
            <app-icon name="undo" [size]="14" />
            Undo
          </button>
          <button type="button" class="button button--small" (click)="undo.dismissOffer()">Close</button>
        </div>
      </div>
    }
  `,
  styles: `
    .undo {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-1) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      border-left: 4px solid var(--color-accent);
      background: var(--color-bg-subtle);
    }

    .undo__text {
      flex: 1;
      min-width: 0;
      overflow-wrap: anywhere;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UndoBar {

  protected readonly undo = inject(UndoStore);
  protected readonly effect = describeUndo;
}
