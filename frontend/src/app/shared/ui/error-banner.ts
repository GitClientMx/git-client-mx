import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, inject, input, output, viewChild } from '@angular/core';

import { ToastStore } from '../../core/state/toast-store';
import { heldToast } from './held-toast';

/**
 * De fout van de laatste actie: de melding, wat het backend erbij zegt en de knoppen die erbij horen, zoals
 * "Let Claude fix this" en "Stash and retry", als inhoud tussen de tags.
 *
 * Sinds canvas D51 staat de fout rechtsonder als melding (zie `heldToast`), zolang deze component er is: de knoppen rechtsonder
 * in de kaart, het kruisje rechtsboven. Sluiten verbergt hem; de statusbalk telt hem tot de fout weg is, en Dismiss daar doet
 * wat Close vroeger deed (`dismissed`). Zonder ToastViewport (een test van één pagina) staat hij hier, zoals voorheen.
 *
 * ```html
 * <app-error-banner [message]="message" [detail]="error.detail" (dismissed)="store.dismissActionError()">
 *   <app-ask-claude [error]="error" />
 * </app-error-banner>
 * ```
 */
@Component({
  selector: 'app-error-banner',
  imports: [NgTemplateOutlet],
  template: `
    <ng-template #actions><ng-content /></ng-template>
    @if (!toasts.hosted()) {
      <div class="banner" role="alert">
        <p>{{ message() }}</p>
        @if (detail()) {
          <p class="banner__detail mono selectable">{{ detail() }}</p>
        }
        <div class="button-row">
          <ng-container [ngTemplateOutlet]="actions" />
          @if (closable()) {
            <button type="button" class="button button--small" (click)="dismissed.emit()">Close</button>
          }
        </div>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ErrorBanner {

  protected readonly toasts = inject(ToastStore);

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
