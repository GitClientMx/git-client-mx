import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { UndoStore, describeBlocked, describeUndo } from '../../core/state/undo-store';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';

/**
 * De balk onder de top bar na een actie die terug kan: wat er gebeurde, met Ongedaan maken. Ook
 * de melding na het terugdraaien, of waarom het niet meer kon.
 */
@Component({
  selector: 'app-undo-bar',
  imports: [Icon],
  template: `
    @if (errorMessage(); as message) {
      <div class="undo undo--error" role="alert">
        <p class="undo__text">{{ message }}</p>
        <button type="button" class="button button--small" (click)="undo.dismissError()">Sluiten</button>
      </div>
    } @else if (undo.offer(); as offer) {
      <div class="undo" role="status">
        <p class="undo__text">{{ offer.title }}.</p>
        <div class="button-row">
          <button type="button" class="button button--small" [disabled]="undo.busy()" [title]="effect(offer)" (click)="undo.undo(offer)">
            <app-icon name="undo" [size]="14" />
            Ongedaan maken
          </button>
          <button type="button" class="button button--small" (click)="undo.dismissOffer()">Sluiten</button>
        </div>
      </div>
    } @else if (undo.notice(); as notice) {
      <div class="undo" role="status">
        <p class="undo__text">{{ notice }}</p>
        <button type="button" class="button button--small" (click)="undo.dismissNotice()">Sluiten</button>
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

      &--error {
        border-left-color: var(--color-danger);
        color: var(--color-danger);
      }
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
  protected readonly errorMessage = computed(() => {
    const error = this.undo.error();

    if (error === null) {
      return null;
    }

    return error.code === 'undo_blocked' ? `${describeError(error)} ${describeBlocked(error.detail)}` : describeError(error);
  });
}
