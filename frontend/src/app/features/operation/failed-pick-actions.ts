import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { OperationStore } from '../../core/state/operation-store';

/**
 * De knoppen bij een revert waarvan de ondertekening mislukte: git laat de wijzigingen gestaged
 * staan en maakt geen commit, en er loopt geen bewerking die de balk bovenaan zou kunnen afbreken.
 * Alleen zichtbaar als de backend zeker weet dat die wijzigingen van de revert zijn (zie
 * OperationService.FailedPick); anders staan ze in Changes.
 */
@Component({
  selector: 'app-failed-pick-actions',
  template: `
    @if (operations.failedPick(); as pick) {
      <button
        type="button"
        class="button button--small button--primary"
        [disabled]="operations.busy()"
        [title]="'Throws the staged changes away and reverts &quot;' + pick.subject + '&quot; again, for when signing works now'"
        (click)="operations.retryFailedPick()"
      >
        Try again
      </button>
      <button
        type="button"
        class="button button--small"
        [disabled]="operations.busy()"
        title="Throws the staged changes of the failed revert away, after a snapshot"
        (click)="operations.discardFailedPick()"
      >
        Discard changes
      </button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FailedPickActions {

  protected readonly operations = inject(OperationStore);
}
