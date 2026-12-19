import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { UndoStore, describeUndo } from '../../core/state/undo-store';
import { heldToast } from '../../shared/ui/held-toast';
import { Icon } from '../../shared/ui/icon';

/**
 * Het aanbod na een actie die terug kan, als melding rechtsonder (canvas D51): wat er gebeurde, met Undo. Wat het
 * terugdraaien deed, of waarom het niet meer kon, komt als gewone toast.
 */
@Component({
  selector: 'app-undo-offer',
  imports: [Icon],
  template: `
    <ng-template #actions>
      @if (undo.offer(); as offer) {
        <button type="button" class="button button--small" [disabled]="undo.busy()" [title]="effect(offer)" (click)="undo.undo(offer)">
          <app-icon name="undo" [size]="14" />
          Undo
        </button>
      }
    </ng-template>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UndoOffer {

  protected readonly undo = inject(UndoStore);
  protected readonly effect = describeUndo;
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');

  constructor() {

    // Het aanbod verloopt vanzelf (UndoStore); het kruisje vergeet het meteen, zonder het in de statusbalk te bewaren.
    heldToast(() => {
      const offer = this.undo.offer();

      return offer === null ? null : {
        kind: 'info',
        title: null,
        message: `${offer.title}.`,
        actions: this.actions(),
        forget: true,
        onDismiss: () => this.undo.dismissOffer(),
      };
    });
  }
}
