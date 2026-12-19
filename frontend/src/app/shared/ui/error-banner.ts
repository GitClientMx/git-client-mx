import { ChangeDetectionStrategy, Component, TemplateRef, input, output, viewChild } from '@angular/core';

import { heldToast } from './held-toast';

/**
 * De fout van de laatste actie als melding rechtsonder (canvas D51, zie `heldToast`), zolang deze component er is: de melding,
 * wat het backend erbij zegt en de knoppen die erbij horen, zoals "Let Claude fix this" en "Stash and retry", als inhoud
 * tussen de tags. De knoppen staan rechtsonder in de kaart, het kruisje rechtsboven. Sluiten verbergt hem; de statusbalk telt
 * hem tot de fout weg is, en Dismiss daar doet wat Close vroeger deed (`dismissed`). Zelf tekent de component niets.
 *
 * ```html
 * <app-error-banner [message]="message" [detail]="error.detail" (dismissed)="store.dismissActionError()">
 *   <app-ask-claude [error]="error" />
 * </app-error-banner>
 * ```
 */
@Component({
  selector: 'app-error-banner',
  template: `<ng-template #actions><ng-content /></ng-template>`,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ErrorBanner {

  readonly message = input.required<string>();
  /** Wat het backend erbij zegt, bijvoorbeeld de uitvoer van git; leeg voor niets. */
  readonly detail = input('');
  /** Zonder kruisje, voor een fout die vanzelf weggaat. */
  readonly closable = input(true);
  readonly dismissed = output();

  // Niet required: de melding kan al gevraagd worden voor het eigen template er is; daarna komt hij vanzelf bij.
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');

  constructor() {

    heldToast(() => ({
      kind: 'error',
      title: this.message(),
      message: '',
      detail: this.detail(),
      closable: this.closable(),
      actions: this.actions(),
      onDismiss: () => this.dismissed.emit(),
    }));
  }
}
