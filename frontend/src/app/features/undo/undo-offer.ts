import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { UNDO_OFFER_MS, UndoStore, describeUndo } from '../../core/state/undo-store';
import { heldToast } from '../../shared/ui/held-toast';
import { Icon } from '../../shared/ui/icon';

/**
 * Het aanbod na een actie die terug kan, als melding rechtsonder (canvas D51): wat er gebeurde, met Undo. Heeft de actie
 * zelf iets gemeld (`UndoStore.announce`), dan staat dat erin, zodat er één melding is. Wat het terugdraaien deed, of
 * waarom het niet meer kon, komt als gewone toast.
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

    // Het aanbod verloopt met de klok van de toast; het kruisje vergeet het meteen, zonder het in de statusbalk te bewaren.
    // Een volgende actie is een nieuwe melding met een eigen klok, ook als de vorige nog stond.
    heldToast(() => {
      const offer = this.undo.offer();
      const text = this.undo.offerText();

      return offer === null || text === null ? null : {
        kind: 'info',
        title: null,
        message: text,
        actions: this.actions(),
        key: offer.id,
        timeout: UNDO_OFFER_MS,
        forget: true,
        onDismiss: () => this.undo.dismissOffer(),
      };
    });
  }
}
